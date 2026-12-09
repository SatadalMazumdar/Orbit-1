// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// Reading what a recorded meeting's reader skipped, after it (PROTOCOL 49.9, config voice.meeting.catchOff unset, the
// default). A slow speech model falls behind the meeting, and what waits for it longer than voice's meetBehind is
// dropped (voice.Backlog). In a recorded meeting each dropped stretch's place (who, from, to on the meeting's clock;
// never its sound) is kept, and written into the recording's marker as it happens, so it survives a crash or a new
// Orbit. When the meeting ends, transcript.md is written as before, then a pass reads each place from the saved WAV
// files with the meeting's own speech model and puts its line into the transcript where it belongs in time, by the
// same rules as live (no words: no line; a Me line that is the PC's sound heard by the microphone is left out);
// transcript.md is written again and only then are the notes written (voice_notes.go). The stretches still waiting
// when the meeting ends are read the same way.
//
// The pass never hurries anything else: one stretch at a time with the instance already loaded (no second copy, so
// the reader's own thread count), each reading only when no command, Dictation or meeting reading waits for the
// processor (heavyGate.enterLast), and none at all while a meeting is on or Dictation is busy: a new meeting reads
// live first, sharing the same loaded model when it's the same one, and the pass goes on after it. Passes run one at
// a time, in the order meetings ended. Each has an upper bound (catchFor); then, or on Write notes now, or when it
// can't go on (the model is gone, a file can't be read), it ends and the notes are written from what was read. After
// a restart the sweep resumes a recording whose marker still lists places (voice_record.go).
//
// Read again from the sound does the same for a whole recording whose audio is still there (also one from before
// this was built): the WAV files are cut into stretches as live (voice.Cutter, the light model's detector), read with
// the meeting speech model as set now, and the new transcript replaces transcript.md only when it's complete; then
// the notes are written again (the old ones go to the vault's trash). Stopped before the end, nothing changes.
//
// A meeting that isn't recorded keeps nothing: no place, no file, nothing to read after.
//
//	POST /api/voice/meeting/again (local) {id}: read that recording again from its sound → 202
//	POST /api/voice/meeting/now   (local) {id}: stop reading, write the notes from what is read → 200

const (
	catchCardID   = "voice-catchup" // the quiet card with the progress and Write notes now
	catchStatusID = "catchup"
	catchDoneFor  = 10 * time.Second // the island's "54 skipped parts read" line
	catchKeepDone = 10 * time.Minute // … and Settings'
	catchChunk    = voice.Rate       // the WAV files are cut a second at a time
)

// The pass's timings (variables for tests).
var (
	// catchBase and catchPer make the upper bound: catchBase plus catchPer for each second of sound to read, at most
	// catchMost (catchMostAgain for Read again). See catchFor.
	catchBase      = 5 * time.Minute
	catchPer       = 3
	catchMost      = time.Hour
	catchMostAgain = 6 * time.Hour
	catchPoll      = 500 * time.Millisecond // how often a waiting pass looks whether the meeting or Dictation is done
)

// catchFor is how long the notes wait for a pass reading secs of sound: five minutes (loading the model, the commands
// that go first) and three times the sound. A reader that fell behind live is slower than speech, but not three times
// slower when it reads alone (it would have dropped most of the meeting, not a few stretches), so a pass that runs
// into the bound is one that waited for something else: a new meeting, a long dictation. An hour at most, so the
// notes card comes the same hour even then: a card that never comes is worse than notes with a gap. Read again has
// no notes waiting on it (the owner asked, and sees the progress): six hours at most.
func catchFor(secs int, again bool) time.Duration {
	most := catchMost
	if again {
		most = catchMostAgain
	}
	return min(catchBase+time.Duration(catchPer*secs)*time.Second, most)
}

// catchState is the passes' part of voiceState (meetState.catch).
type catchState struct {
	mu   sync.Mutex
	turn sync.Mutex  // one pass reads at a time
	jobs []*catchJob // waiting, reading, and those done in the last catchKeepDone
}

// catchJob is one pass.
type catchJob struct {
	dir    string
	again  bool // Read again from the sound
	resume bool // what an earlier Orbit left (its lines are read back from transcript.md)
	model  string
	from   int      // the meeting's clock when recording started (0 for Read again: its places are in the audio)
	gaps   [][2]int // the pauses on that clock
	places []voice.Place
	t      voice.Transcript // the lines so far: the skipped ones go in among them
	d      recDone          // for transcript.md and the notes
	had    bool             // Read again: there was a transcript.md (kept unless the new one is complete)
	// the model when the meeting lent its own (nil: opened when the pass starts)
	read  func(context.Context, []float32) (string, error)
	close func()

	ctx    context.Context
	cancel context.CancelFunc
	until  time.Time

	// progress (catchState.mu)
	cutting  bool // Read again: finding the speech in the files
	waiting  bool // a meeting or Dictation goes first
	done     int
	empty    int // read, but no line: no words, or said to Orbit
	echoes   int // read, but the PC's sound heard by the microphone
	missing  int // not in the files (before recording started, in a pause, past their end)
	stopped  bool
	ended    time.Time
	result   string
	complete bool
}

// ---- the marker ---------------------------------------------------------------------------------------------------

// catchMark is a recording's marker (.orbit-meeting) with what the pass needs: numbers only, never sound or words.
type catchMark struct {
	Start   string        `json:"start"` // RFC 3339 (recMark reads it)
	Call    string        `json:"call"`
	Model   string        `json:"model,omitempty"` // the speech model reading the meeting
	From    int           `json:"from"`            // the meeting's clock when recording started, in 16 kHz samples
	Gaps    [][2]int      `json:"gaps,omitempty"`  // the pauses on that clock (left out of the audio)
	Skipped []voice.Place `json:"skipped,omitempty"`
}

// catchMarkOf reads dir's marker (false: there's none).
func catchMarkOf(dir string) (catchMark, bool) {
	var m catchMark
	b, err := os.ReadFile(filepath.Join(dir, recMarker))
	if err != nil {
		return m, false
	}
	_ = json.Unmarshal(b, &m)
	return m, true
}

// markWrite writes dir's marker: a hidden file put in place, its time kept at when recording started (at), which is
// what a meeting read back from its folder times its screenshots by (recLoad).
func markWrite(dir string, mk catchMark, at time.Time) error {
	b, err := json.Marshal(mk)
	if err != nil {
		return err
	}
	p := filepath.Join(dir, recMarker)
	tmp := p + ".new"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		if err = os.Rename(tmp, p); err != nil {
			os.Remove(tmp)
			err = os.WriteFile(p, b, 0o600)
		}
		if err != nil {
			return err
		}
	} else if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	if !at.IsZero() {
		_ = os.Chtimes(p, at, at)
	}
	return nil
}

// mark is m's marker now (m.mu held).
func (m *meetRec) mark() catchMark {
	return catchMark{Start: m.start.Format(time.RFC3339), Call: m.call, Model: m.model, From: m.from,
		Gaps: slices.Clone(m.gaps), Skipped: slices.Clone(m.skipped)}
}

// keepSkipped keeps the places the backlog dropped and writes them into the marker soon (off the caller's goroutine): only
// while recording, and only those after recording started.
func (m *meetRec) keepSkipped(places []voice.Place) {
	if m == nil || len(places) == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != recOn {
		return
	}
	n := len(m.skipped)
	for _, p := range places {
		if p.To > m.from {
			m.skipped = append(m.skipped, p)
		}
	}
	if len(m.skipped) > n {
		m.markLater()
	}
}

// markLater writes the marker again soon, once for any number of changes (m.mu held).
func (m *meetRec) markLater() {
	m.dirty = true
	if m.marking || m.dir == "" {
		return
	}
	m.marking = true
	go func() {
		for {
			m.mu.Lock()
			if !m.dirty || m.state != recOn {
				m.marking = false
				m.mu.Unlock()
				return
			}
			m.dirty = false
			if err := markWrite(m.dir, m.mark(), m.at); err != nil {
				logf("voice: couldn't write the recording's marker: %v", recErr(err))
			}
			m.mu.Unlock()
		}
	}()
}

// ---- the clock --------------------------------------------------------------------------------------------------

// recAudioPos is where the meeting's clock at is in a recording's audio files: since recording started (from), less
// the pauses (gaps) before it, as recAudio writes it.
func recAudioPos(at, from int, gaps [][2]int) int {
	p := at - from
	for _, g := range gaps {
		if at > g[0] {
			p -= min(at, g[1]) - g[0]
		}
	}
	return p
}

// recMeetPos is the other way: the meeting's clock at audio position p.
func recMeetPos(p, from int, gaps [][2]int) int {
	at := from + p
	for _, g := range gaps {
		if at >= g[0] {
			at += g[1] - g[0]
		}
	}
	return at
}

// recPlaceAudio reads place p from the recording in dir: (nil, nil) when it isn't in the files (before recording
// started, inside a pause, past their end, or the file is gone).
func recPlaceAudio(dir string, p voice.Place, from int, gaps [][2]int) ([]float32, error) {
	a, b := max(p.From, from), p.To
	if b <= a {
		return nil, nil
	}
	pa, pb := recAudioPos(a, from, gaps), recAudioPos(b, from, gaps)
	if pb <= pa {
		return nil, nil
	}
	name := recMeFile
	if p.Who == voice.Them {
		name = recThemFile
	}
	f, err := recOpenWav(dir, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return wavRead(f, pa, pb)
}

// recOpenWav opens a recording's audio file: its name, else the hidden one a crash left (the sweep names it).
func recOpenWav(dir, name string) (*os.File, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		f, err = os.Open(filepath.Join(dir, "."+name+".part"))
	}
	return f, err
}

// wavLen is how many samples one of Orbit's WAV files holds, by its size (after a crash its header can be behind).
func wavLen(f *os.File) (int, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return max(0, int(st.Size()-wavHeader)/2), nil
}

// wavRead reads samples a..b of one of Orbit's WAV files (16 kHz mono PCM16), cut at its end (nil: none there).
func wavRead(f *os.File, a, b int) ([]float32, error) {
	n, err := wavLen(f)
	if err != nil {
		return nil, err
	}
	b = min(b, n)
	if b <= a {
		return nil, nil
	}
	buf := make([]byte, 2*(b-a))
	if _, err := f.ReadAt(buf, int64(wavHeader+2*a)); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	out := make([]float32, b-a)
	for i := range out {
		out[i] = float32(int16(binary.LittleEndian.Uint16(buf[2*i:]))) / 32768
	}
	return out, nil
}

// ---- starting a pass ----------------------------------------------------------------------------------------------

// catchAfter starts the pass for a meeting that just ended (recFinish, m.mu not held): the places the backlog dropped
// and the stretches still waiting, read with the meeting's model, which it keeps loaded; then transcript.md again and
// the notes. False (nothing started): nothing to read, or the switch is off. It returns how many places it reads.
func (v *voiceState) catchAfter(r *meetRun, d recDone, skipped []voice.Place) (int, bool) {
	r.mu.Lock()
	keep := r.wait.Keep
	places := append(slices.Clone(skipped), r.wait.Rest()...)
	t := r.t.Clone()
	r.mu.Unlock()
	if !keep {
		return 0, false
	}
	if len(places) == 0 {
		return 0, true
	}
	slices.SortStableFunc(places, func(a, b voice.Place) int { return cmp.Compare(a.From, b.From) })
	if mk, ok := catchMarkOf(d.dir); ok { // all of them, the ones still waiting too, for a restart
		mk.Skipped = slices.DeleteFunc(slices.Clone(places), func(p voice.Place) bool { return p.To <= d.from })
		if err := markWrite(d.dir, mk, d.at); err != nil {
			logf("voice: couldn't write the recording's marker: %v", recErr(err))
		}
	}
	j := &catchJob{dir: d.dir, model: r.model, from: d.from, gaps: d.gaps, places: places, t: t, d: d}
	j.t.All = true
	if r.heavy != nil { // the meeting's own instance, one more user: never loaded again
		if eng, rel, why := v.speechOpen(r.model); eng != nil {
			j.read, j.close = v.catchReader(eng), rel
		} else {
			logf("voice: %s", why)
		}
	} else if eng, err := v.acquire(); err == nil {
		j.read, j.close = v.catchReader(eng), v.release
	}
	v.catchStart(j, catchSecs(places))
	return len(places), true
}

// keepLast: the meeting stopped while s was being read (work). With what's skipped kept, a reading that finished
// goes in and a stretch that wasn't read goes back in the backlog, for the pass.
func (r *meetRun) keepLast(s voice.Stretch, text string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case !r.wait.Keep:
	case err == nil:
		r.t.Add(s.Who, s.From, s.To, text)
	default:
		r.wait.Back(s)
	}
}

// catchSecs is how many seconds of sound places hold.
func catchSecs(places []voice.Place) int {
	n := 0
	for _, p := range places {
		n += max(0, p.To-p.From)
	}
	return n / voice.Rate
}

// catchReader reads with eng when nothing else waits for the processor.
func (v *voiceState) catchReader(eng voice.Transcriber) func(context.Context, []float32) (string, error) {
	return func(ctx context.Context, s []float32) (string, error) {
		if err := v.heavy.gate.enterLast(ctx); err != nil {
			return "", err
		}
		defer v.heavy.gate.leave()
		return speechCtx(ctx, eng).Transcribe(s)
	}
}

// catchOpen loads model id for a pass that has none (after a restart, Read again): the light model, or the one by
// id shared with whatever uses it already.
func (v *voiceState) catchOpen(id string) (func(context.Context, []float32) (string, error), func(), error) {
	if id == "" || id == config.SpeechLight {
		eng, err := v.acquire()
		if err != nil {
			return nil, nil, errors.New("couldn't load the speech model: " + err.Error())
		}
		return v.catchReader(eng), v.release, nil
	}
	eng, rel, why := v.speechOpen(id)
	if eng == nil {
		return nil, nil, errors.New(why)
	}
	return v.catchReader(eng), rel, nil
}

// catchStart queues j (secs: the sound it reads, for its bound) and runs it when it's its turn; the notes follow.
func (v *voiceState) catchStart(j *catchJob, secs int) {
	j.ctx, j.cancel = context.WithTimeout(catchCtx(j), catchFor(secs, j.again))
	j.until, _ = j.ctx.Deadline()
	c := &v.meet.catch
	c.mu.Lock()
	c.jobs = append(slices.DeleteFunc(c.jobs, func(o *catchJob) bool { return o.dir == j.dir }), j)
	c.mu.Unlock()
	v.catchShow()
	v.meet.notes.Add(1)
	go func() {
		defer v.meet.notes.Done()
		c.turn.Lock()
		if j.again {
			logf("voice: reading a meeting again from its sound …")
		} else {
			logf("voice: reading %d skipped stretches of the meeting …", len(j.places))
		}
		v.catchRun(j)
		c.turn.Unlock()
		v.catchEnd(j)
	}()
}

// catchBusy reports whether dir has a pass waiting or reading.
func (v *voiceState) catchBusy(dir string) bool {
	return v.catchJobOf(dir) != nil
}

// catchJobOf is dir's pass while it waits or reads (nil: none).
func (v *voiceState) catchJobOf(dir string) *catchJob {
	c := &v.meet.catch
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, j := range c.jobs {
		if j.dir == dir && j.ended.IsZero() {
			return j
		}
	}
	return nil
}

// catchStop ends dir's pass now (Write notes now): the notes are written from what was read. False: none runs.
func (v *voiceState) catchStop(dir string) bool {
	j := v.catchJobOf(dir)
	if j == nil {
		return false
	}
	v.meet.catch.mu.Lock()
	j.stopped = true
	v.meet.catch.mu.Unlock()
	j.cancel()
	return true
}

// ---- reading ------------------------------------------------------------------------------------------------

// catchRun reads j's places (for Read again, first finds them in the files).
func (v *voiceState) catchRun(j *catchJob) {
	defer j.cancel()
	if j.close != nil {
		defer j.close()
	}
	t0 := time.Now()
	err := v.catchRead(j)
	c := &v.meet.catch
	c.mu.Lock()
	j.complete = err == nil && j.ctx.Err() == nil && j.done == len(j.places)
	read, timedOut := j.done-j.missing, !j.stopped && errors.Is(j.ctx.Err(), context.DeadlineExceeded)
	res := fmt.Sprintf("%d skipped parts read, %d had no speech", read, j.empty)
	if j.again {
		res = fmt.Sprintf("%d parts read, %d had no speech", read, j.empty)
	}
	if j.echoes > 0 {
		res += fmt.Sprintf(", %d were the PC’s sound", j.echoes)
	}
	if j.missing > 0 {
		res += fmt.Sprintf(", %d weren’t recorded", j.missing)
	}
	left := len(j.places) - j.done
	switch {
	case err != nil:
		res += "; stopped: " + err.Error()
	case timedOut:
		res += fmt.Sprintf("; %d left after %s", left, catchLen(time.Since(t0)))
	case j.stopped && left > 0:
		res += fmt.Sprintf("; %d left", left)
	}
	j.result = res
	c.mu.Unlock()
	catchCount(j, read, left)
	how := time.Since(t0).Round(time.Second)
	switch {
	case err != nil:
		logf("voice: %d read, %d without speech, %d not in the recording, then stopped: %v", read, j.empty, j.missing, err)
	case timedOut:
		logf("voice: %d read, %d without speech, %d not in the recording; %d left: the notes waited %s", read, j.empty, j.missing, left, how)
	case j.stopped:
		logf("voice: %d read, %d without speech, %d not in the recording; %d left: Write notes now", read, j.empty, j.missing, left)
	default:
		logf("voice: %d read, %d without speech, in %s", read, j.empty, catchLen(how))
	}
}

// catchLen is a duration as the log says it: "3m10s".
func catchLen(d time.Duration) string { return d.Round(time.Second).String() }

// catchRead reads the places in order into j.t; nil when it ran to the end or was stopped (Write notes now, its
// bound), else why it couldn't go on.
func (v *voiceState) catchRead(j *catchJob) error {
	if err := v.catchWait(j); err != nil {
		return nil
	}
	if j.read == nil {
		read, rel, err := v.catchOpen(j.model)
		if err != nil {
			return err
		}
		j.read, j.close = read, rel
		defer func() { rel(); j.close = nil }()
	}
	if j.again {
		if err := v.catchCut(j); err != nil {
			return err
		}
	}
	c := &v.meet.catch
	for i, p := range j.places {
		if v.catchWait(j) != nil {
			return nil
		}
		samples, err := recPlaceAudio(j.dir, p, j.from, j.gaps)
		if err != nil {
			return errors.New("couldn't read the recording: " + recErr(err).Error())
		}
		var added bool
		echoes := j.t.Echoes
		gone := samples == nil
		if !gone {
			text, err := j.read(j.ctx, samples)
			if j.ctx.Err() != nil {
				return nil
			}
			if err != nil {
				return errors.New("couldn't read with the speech model: " + err.Error())
			}
			if !(j.resume && catchHas(&j.t, p, text)) {
				added = j.t.Add(p.Who, p.From, p.To, text)
			}
		}
		c.mu.Lock()
		j.done = i + 1
		switch {
		case gone:
			j.missing++
		case added:
		case j.t.Echoes > echoes:
			j.echoes++
		default:
			j.empty++
		}
		c.mu.Unlock()
		v.catchShow()
	}
	return nil
}

// catchHas: after a restart, the line p would give may be in transcript.md already (written just before the marker
// was): the same words from the same source within two seconds.
func catchHas(t *voice.Transcript, p voice.Place, text string) bool {
	text = strings.Join(strings.Fields(text), " ")
	return slices.ContainsFunc(t.Lines(), func(l voice.Line) bool {
		return l.Who == p.Who && l.Text == text && max(l.From-p.From, p.From-l.From) <= 2*voice.Rate
	})
}

// catchWait waits while a meeting is on or Dictation is busy (they go first); an error when j ends meanwhile.
func (v *voiceState) catchWait(j *catchJob) error {
	for first := true; ; first = false {
		if j.ctx.Err() != nil {
			return j.ctx.Err()
		}
		busy := v.meetOn() || v.dictBusy()
		v.meet.catch.mu.Lock()
		changed := j.waiting != busy
		j.waiting = busy
		v.meet.catch.mu.Unlock()
		if changed && (busy || !first) {
			v.catchShow()
		}
		if !busy {
			return nil
		}
		select {
		case <-j.ctx.Done():
		case <-time.After(catchPoll):
		}
	}
}

// dictBusy: Dictation is listening, or has texts waiting to be read.
func (v *voiceState) dictBusy() bool {
	v.dict.mu.Lock()
	defer v.dict.mu.Unlock()
	return v.dict.run != nil && !v.dict.run.ended.Load() || len(v.dict.q) > 0
}

// enterLast is enter for a pass after a meeting: its turn comes only when nothing else waits.
func (g *heavyGate) enterLast(ctx context.Context) error {
	g.mu.Lock()
	for g.busy || g.urgent > 0 || g.waiting > 0 {
		if g.free == nil {
			g.free = make(chan struct{})
		}
		free := g.free
		g.mu.Unlock()
		select {
		case <-free:
			g.mu.Lock()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	g.busy = true
	g.mu.Unlock()
	return nil
}

// ---- the end: transcript.md, the marker, the notes -----------------------------------------------------------

// catchEnd writes what the pass read and then the notes.
func (v *voiceState) catchEnd(j *catchJob) {
	c := &v.meet.catch
	c.mu.Lock()
	j.ended = time.Now()
	res, complete := j.result, j.complete
	c.mu.Unlock()
	v.s.HideCard(catchCardID)
	v.catchShow()
	d := j.d
	switch {
	case !j.again:
		d.lines = nil
		for _, l := range j.t.Lines() {
			if l.To > d.from {
				d.lines = append(d.lines, l)
			}
		}
	case complete || !j.had:
		d.lines = j.t.Lines()
	default: // Read again stopped or failed: everything stays as it was
		v.notesShowLine("The transcript is as it was", res)
		v.catchMarkDone(j)
		return
	}
	if err := v.recWriteTranscript(&d); err != nil {
		logf("voice: couldn't save the transcript: %v", recErr(err))
	}
	v.catchMarkDone(j)
	title := "Read what was skipped"
	if j.again {
		title = "Read again from the sound"
	}
	v.notesShowLine(title, res)
	switch {
	case j.again && recNotesPath(d.dir) != "":
		if d.spoken() < notesMinSpeech || !v.claudeOn() {
			return // the old notes stay: there would be none instead
		}
		if err := v.notesDrop(d.dir); err != nil {
			logf("voice: couldn't put the meeting's old notes away, so they stay: %v", recErr(err))
			return
		}
		v.notesRun(d)
	case j.resume && recNotesPath(d.dir) != "":
	default:
		v.recNotes(d)
	}
}

// catchMarkDone takes the places out of the marker: read, or given up on (the notes are written from what there is).
func (v *voiceState) catchMarkDone(j *catchJob) {
	mk, ok := catchMarkOf(j.dir)
	if !ok || len(mk.Skipped) == 0 {
		return
	}
	mk.Skipped = nil
	at := j.d.at
	if st, err := os.Stat(filepath.Join(j.dir, recMarker)); err == nil {
		at = st.ModTime()
	}
	if err := markWrite(j.dir, mk, at); err != nil {
		logf("voice: couldn't write the recording's marker: %v", recErr(err))
	}
}

// notesDrop puts the old notes of the recording in dir away before new ones are written: the row beside it (or
// notes.md in it) to the vault's trash, or deleted outside the vault.
func (v *voiceState) notesDrop(dir string) error {
	p := recNotesPath(dir)
	if p == "" {
		return nil
	}
	if vt, rel := v.recInVault(p); vt != nil {
		return vt.Delete(rel)
	}
	return os.Remove(p)
}

// notesShowLine shows what the pass did on the notes' card, a moment (the notes' own card follows).
func (v *voiceState) notesShowLine(title, line string) {
	v.s.ShowCard(platform.IslandCard{ID: notesCardID, Kind: "info", Icon: "check", Title: title, Text: line,
		Until: time.Now().Add(catchDoneFor)}, nil)
}

// ---- Read again from the sound --------------------------------------------------------------------------------

// catchAgain reads the recording in dir again from its sound (one with audio, not being recorded, no pass running).
func (v *voiceState) catchAgain(dir string) error {
	switch {
	case v.catchBusy(dir):
		return errors.New("It is being read already")
	case dir == v.recCur():
		return errors.New("It is being recorded")
	}
	mk, ok := catchMarkOf(dir)
	if !ok {
		return errors.New("not a recording of Orbit's")
	}
	secs := 0
	for _, name := range []string{recMeFile, recThemFile} {
		if f, err := recOpenWav(dir, name); err == nil {
			n, _ := wavLen(f)
			f.Close()
			secs = max(secs, n/voice.Rate)
		}
	}
	if secs == 0 {
		return errors.New("Its sound isn't there any more")
	}
	j := &catchJob{dir: dir, again: true, model: v.s.cfg.Get().Voice.MeetSpeech(), t: voice.Transcript{All: true}}
	j.d, j.had = v.catchDone(dir, mk)
	v.catchStart(j, secs)
	return nil
}

// catchDone is the recording in dir for transcript.md and the notes, from its folder (recLoad), with the audio's
// clock (Read again's lines are on it); had: it has a transcript.
func (v *voiceState) catchDone(dir string, mk catchMark) (recDone, bool) {
	d, err := v.recLoad(dir)
	_, terr := os.Stat(filepath.Join(dir, recTranscript))
	if err != nil {
		d = recDone{dir: dir, call: mk.Call}
		d.start, _ = time.Parse(time.RFC3339, mk.Start)
		d.start = d.start.Local()
		d.at = d.start
		if st, err := os.Stat(filepath.Join(dir, recMarker)); err == nil {
			d.at = st.ModTime()
		}
		if d.start.IsZero() {
			d.start = d.at
		}
		if _, rel := v.recInVault(dir); rel != "" {
			d.note = rel
		}
	}
	d.lines, d.from, d.gaps = nil, 0, nil
	return d, terr == nil
}

// catchCut finds the speech in the recording's two files as a meeting does live (voice.Cutter with the light model's
// detector), as places on the audio's clock, in order.
func (v *voiceState) catchCut(j *catchJob) error {
	v.meet.catch.mu.Lock()
	j.cutting = true
	v.meet.catch.mu.Unlock()
	v.catchShow()
	defer func() {
		v.meet.catch.mu.Lock()
		j.cutting = false
		v.meet.catch.mu.Unlock()
	}()
	eng, err := v.acquire()
	if err != nil {
		return errors.New("couldn't load the speech model: " + err.Error())
	}
	defer v.release()
	var places []voice.Place
	for _, src := range []struct{ who, name string }{{voice.Me, recMeFile}, {voice.Them, recThemFile}} {
		f, err := recOpenWav(j.dir, src.name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return errors.New("couldn't read the recording: " + recErr(err).Error())
		}
		vad, err := eng.Detector()
		if err != nil {
			f.Close()
			return err
		}
		cut := &voice.Cutter{VAD: vad, Who: src.who, Out: func(s voice.Stretch) {
			places = append(places, voice.Place{Who: s.Who, From: s.From, To: s.To})
		}}
		n, _ := wavLen(f)
		for at := 0; at < n && err == nil; at += catchChunk {
			if v.catchWait(j) != nil {
				break
			}
			var s []float32
			if s, err = wavRead(f, at, at+catchChunk); err == nil {
				cut.Feed(s, false)
			}
		}
		if err == nil {
			cut.Feed(make([]float32, catchChunk), false) // the quiet that ends a stretch still going on at the end
		}
		vad.Close()
		f.Close()
		if err != nil {
			return errors.New("couldn't read the recording: " + recErr(err).Error())
		}
		if j.ctx.Err() != nil {
			return nil
		}
	}
	slices.SortStableFunc(places, func(a, b voice.Place) int { return cmp.Compare(a.From, b.From) })
	v.meet.catch.mu.Lock()
	j.places = places
	v.meet.catch.mu.Unlock()
	return nil
}

// ---- after a restart --------------------------------------------------------------------------------------------

// catchResume resumes the passes an earlier Orbit left: Orbit's recordings (not the one being recorded) whose marker
// still lists places. With a transcript.md the places are read into it; without one (Orbit stopped during the
// meeting, so its live lines are gone) the whole recording is read again. Then the notes, unless it has some.
func (v *voiceState) catchResume() {
	cur := v.recCur()
	for _, base := range v.recBases() {
		list, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range list {
			dir := filepath.Join(base, e.Name())
			if !e.IsDir() || dir == cur || v.catchBusy(dir) {
				continue
			}
			mk, ok := catchMarkOf(dir)
			if !ok || len(mk.Skipped) == 0 {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, recTranscript)); err != nil {
				logf("voice: a recording an earlier Orbit left has no transcript: reading it again from its sound")
				if err := v.catchAgain(dir); err != nil {
					logf("voice: couldn't read it again: %v", err)
				}
				continue
			}
			v.catchResumeOne(dir, mk)
		}
	}
}

// catchResumeOne resumes the pass of the recording in dir: transcript.md's lines put back on the meeting's clock.
func (v *voiceState) catchResumeOne(dir string, mk catchMark) {
	d, err := v.recLoad(dir)
	if err != nil {
		logf("voice: couldn't resume reading a meeting: %v", err)
		return
	}
	d.from, d.gaps = mk.From, mk.Gaps
	j := &catchJob{dir: dir, resume: true, model: mk.Model, from: mk.From, gaps: mk.Gaps,
		places: slices.Clone(mk.Skipped), t: voice.Transcript{All: true}}
	for _, l := range d.lines {
		j.t.Add(l.Who, recMeetPos(l.From, mk.From, mk.Gaps), recMeetPos(l.To, mk.From, mk.Gaps), l.Text)
	}
	for i := range d.shots {
		d.shots[i].at += mk.From // since recording started: on the meeting's clock
	}
	d.lines = nil
	j.d = d
	slices.SortStableFunc(j.places, func(a, b voice.Place) int { return cmp.Compare(a.From, b.From) })
	v.catchStart(j, catchSecs(j.places))
}

// ---- on the island and in Settings -------------------------------------------------------------------------------

// catchWords say how the pass goes: "Reading what was skipped, 12 of 56".
func (j *catchJob) catchWords() string {
	what := "Reading what was skipped"
	if j.again {
		what = "Reading the meeting again"
	}
	switch {
	case j.waiting:
		return what + ": after this one"
	case j.cutting:
		return what + ": finding the speech"
	}
	return fmt.Sprintf("%s, %d of %d", what, j.done, len(j.places))
}

// catchNow is the pass the island shows: the one reading, else the first waiting (nil: none).
func (v *voiceState) catchNow() (*catchJob, string) {
	c := &v.meet.catch
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, j := range c.jobs {
		if j.ended.IsZero() {
			return j, j.catchWords()
		}
	}
	return nil, ""
}

// catchStatus is the pass's sign in the status pill (island_status.go; nil: none runs).
func (v *voiceState) catchStatus() *platform.IslandStatus {
	j, words := v.catchNow()
	if j == nil {
		return nil
	}
	return &platform.IslandStatus{ID: catchStatusID, Icon: "list_checks", Accent: "live", Words: words, Card: catchCardID}
}

// catchShow brings the island up to date: the quiet card (Write notes now, or Stop for Read again) and the status pill.
func (v *voiceState) catchShow() {
	j, words := v.catchNow()
	if j == nil {
		v.s.HideCard(catchCardID)
		v.s.pushIslandStatus()
		return
	}
	text, label := "The notes are written when it’s done.", "Write notes now"
	if j.again {
		text, label = "The transcript is replaced when it’s done.", "Stop"
	}
	dir := j.dir
	v.s.ShowCard(platform.IslandCard{ID: catchCardID, Kind: "info", Icon: "list_checks", Title: words, Text: text,
		Accent: "live", Quiet: true, Until: j.until, Buttons: []platform.IslandButton{{ID: "now", Label: label, Primary: true}}},
		func(b string) {
			if b == "now" && !v.s.opt.Demo {
				v.catchStop(dir)
			}
		})
	v.s.pushIslandStatus()
}

// catchView is a pass for Settings (GET /api/voice/meeting/notes' reading).
type catchView struct {
	ID      string `json:"id"` // the recording's folder name (now; the notes may rename it after)
	Again   bool   `json:"again"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Waiting bool   `json:"waiting"`          // a meeting or Dictation goes first
	Words   string `json:"words"`            // "Reading what was skipped, 12 of 56"
	Ended   bool   `json:"ended"`            // done: Result says what happened
	Result  string `json:"result,omitempty"` // "54 skipped parts read, 2 had no speech"
}

// catchViews are the passes waiting or reading, and those done in the last catchKeepDone.
func (v *voiceState) catchViews() []catchView {
	c := &v.meet.catch
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jobs = slices.DeleteFunc(c.jobs, func(j *catchJob) bool { return !j.ended.IsZero() && time.Since(j.ended) > catchKeepDone })
	out := []catchView{}
	for _, j := range c.jobs {
		out = append(out, catchView{ID: filepath.Base(j.dir), Again: j.again, Done: j.done, Total: len(j.places), Waiting: j.waiting,
			Words: j.catchWords(), Ended: !j.ended.IsZero(), Result: j.result})
	}
	return out
}

// soundView is a recording whose sound is still there, for Read again from the sound.
type soundView struct {
	ID    string    `json:"id"`
	Start time.Time `json:"start"`
	Call  string    `json:"call,omitempty"`
	Notes bool      `json:"notes"` // it has notes (they are written again)
}

// soundList are Orbit's recordings with their audio, newest first (at most notesListMax); not the one being recorded.
func (v *voiceState) soundList() []soundView {
	cur := v.recCur()
	out := []soundView{}
	for _, base := range v.recBases() {
		list, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range list {
			dir := filepath.Join(base, e.Name())
			if !e.IsDir() || dir == cur || !recHasSound(dir) {
				continue
			}
			mark, ok := recMarkOf(dir)
			if !ok {
				continue
			}
			s := soundView{ID: e.Name(), Start: mark.Start, Call: mark.Call, Notes: recNotesPath(dir) != ""}
			if mark.Start.IsZero() {
				if st, err := os.Stat(filepath.Join(dir, recMarker)); err == nil {
					s.Start = st.ModTime()
				}
			}
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b soundView) int { return b.Start.Compare(a.Start) })
	return out[:min(len(out), notesListMax)]
}

// recHasSound: the recording in dir still has an audio file.
func recHasSound(dir string) bool {
	for _, name := range []string{recMeFile, recThemFile} {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && st.Size() > wavHeader {
			return true
		}
	}
	return false
}

// recDirOf is Orbit's recording named id among the folders of recordings ("" = none such): never a path from outside.
func (v *voiceState) recDirOf(id string) string {
	if id == "" || id != filepath.Base(id) || id == "." || id == ".." || strings.ContainsAny(id, `/\:`) {
		return ""
	}
	for _, base := range v.recBases() {
		dir := filepath.Join(base, id)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			if _, ok := recMarkOf(dir); ok {
				return dir
			}
		}
	}
	return ""
}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("POST /api/voice/meeting/again", s.localOnly(s.voiceMeetingAgain))
		s.mux.Handle("POST /api/voice/meeting/now", s.localOnly(s.voiceMeetingNow))
	})
}

func (s *Server) voiceMeetingAgain(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	v := s.voice()
	dir := v.recDirOf(in.ID)
	switch {
	case dir == "" || !recHasSound(dir):
		writeErr(w, http.StatusNotFound, "That recording isn't there, or its sound was deleted")
		return
	case !meetSupported():
		writeErr(w, http.StatusBadRequest, "Reading a recording needs Windows or a Mac")
		return
	}
	if err := v.catchAgain(dir); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"ok": true})
}

func (s *Server) voiceMeetingNow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	v := s.voice()
	dir := v.recDirOf(in.ID)
	if dir == "" || !v.catchStop(dir) {
		writeErr(w, http.StatusNotFound, "Nothing is being read for that meeting")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
