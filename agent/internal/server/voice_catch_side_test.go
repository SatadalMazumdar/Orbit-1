// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/voice"
)

// sideEng is a speech model that reads side by side (a Whisper's voice.Engine.SideBySide): each reading takes its
// clip's delay, may wait on hold, or breaks (panics) on a clip of broke; it counts the readings at once.
type sideEng struct {
	*fakeVoiceEngine
	mu      sync.Mutex
	delay   map[int]time.Duration
	held    map[int]chan struct{} // the reading of such a clip waits for its channel to close
	broke   int
	now     int // readings at once
	most    int
	reads   int
	loads   int
	byClip  map[int]int // readings at once when each clip started
	started []int       // the clips in the order their readings started
}

func newSideEng(texts map[int]string) *sideEng {
	return &sideEng{fakeVoiceEngine: &fakeVoiceEngine{texts: texts}, delay: map[int]time.Duration{}, held: map[int]chan struct{}{},
		byClip: map[int]int{}}
}

func (e *sideEng) SideBySide() bool { return true }
func (e *sideEng) Close()           {}

func (e *sideEng) Transcribe(s []float32) (string, error) {
	id := 0
	for _, v := range s {
		if v != 0 {
			id = int(float64(v)*32768+0.5) / 328
			break
		}
	}
	e.mu.Lock()
	e.now++
	e.reads++
	e.most = max(e.most, e.now)
	e.byClip[id] = e.now
	e.started = append(e.started, id)
	d, hold := e.delay[id], e.held[id]
	e.mu.Unlock()
	defer func() { e.mu.Lock(); e.now--; e.mu.Unlock() }()
	if id == e.broke && id != 0 {
		panic("the model broke")
	}
	if hold != nil {
		<-hold
	}
	time.Sleep(d)
	t, err := e.fakeVoiceEngine.Transcribe(s)
	if t != "" {
		t = "w: " + t
	}
	return t, err
}

func (e *sideEng) stats() (most, reads, loads int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.most, e.reads, e.loads
}

// sideEnv is a recording environment whose meeting model ("whisper-large") is eng, and readers side by side at most;
// notes counts the notes Claude wrote.
func sideEnv(t *testing.T, eng *sideEng, readers int) (re *recEnv, notes *atomic.Int32) {
	re = newRecEnv(t)
	oldLoad, oldIn, oldPoll := heavyLoad, heavyInstalled, catchPoll
	t.Cleanup(func() { heavyLoad, heavyInstalled, catchPoll = oldLoad, oldIn, oldPoll })
	catchPoll = 5 * time.Millisecond
	heavyInstalled = func(string) bool { return true }
	heavyLoad = func(string) (heavyReader, error) {
		eng.mu.Lock()
		eng.loads++
		eng.mu.Unlock()
		return eng, nil
	}
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Readers = readers; return nil })
	notes = new(atomic.Int32)
	re.setSay(func(string) ([]claudecode.Line, claudecode.ResultInfo, error) {
		return answers(fmt.Sprintf("# Notes %d\nWith: Sam\n\nNotes.\n\n## Decisions\n\nNone.", notes.Add(1)))("")
	})
	return re, notes
}

// sideMeeting makes a recording an earlier Orbit left, with the places of clips first..first+n-1 to read (every 10 s,
// 2 s each, Me and Them in turn) and one live line.
func sideMeeting(t *testing.T, re *recEnv, name string, first, n int) string {
	var places []voice.Place
	var me, them []catchSeg
	for i := range n {
		at := float64(10 + 10*i)
		who := voice.Me
		if i%2 == 1 {
			who = voice.Them
		}
		places = append(places, voice.Place{Who: who, From: int(at * sec), To: int((at + 2) * sec)})
		if who == voice.Me {
			me = append(me, catchSeg{first + i, at, at + 2})
		} else {
			them = append(them, catchSeg{first + i, at, at + 2})
		}
	}
	mk := catchMark{Call: "Teams", Model: "whisper-large", Skipped: places}
	lines := []voice.Line{{Who: voice.Them, From: 0, To: 70 * sec, Text: "a live line"}, {Who: voice.Me, From: 140 * sec, To: 141 * sec, Text: "the end"}}
	return catchFolder(t, re, name, mk, float64(20+10*n), me, them, lines)
}

// transcripts are the recordings' transcript.md (wherever the notes moved them), by the live line's neighbours.
func (re *recEnv) transcripts(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, base := range []string{re.data, filepath.Join(re.srv.vaultDir(), recMeetings)} {
		list, _ := os.ReadDir(base)
		for _, e := range list {
			if b, err := os.ReadFile(filepath.Join(base, e.Name(), recTranscript)); err == nil {
				out = append(out, string(b))
			}
		}
	}
	return out
}

// Two passes at once, then a third: each starts at once (none waits for another), they read side by side up to the
// ceiling across them all, each finishes by itself with its lines in time order though later ones are read first,
// the model is loaded once for them all, the island and Settings show each one's progress and one line for them all,
// and each one's notes are written.
func TestCatchSideBySide(t *testing.T) {
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 36; i++ {
		texts[i] = fmt.Sprintf("clip %d", i)
		eng.delay[i] = time.Duration(13-i%12) * 3 * time.Millisecond // the later ones quicker: read out of order
	}
	hold := make(chan struct{})
	eng.held[6], eng.held[18] = hold, hold // the last of the first two meetings: they stay on till let go
	re, notes := sideEnv(t, eng, 3)
	sideMeeting(t, re, "2026-12-09 10-00 Teams call", 1, 6)
	sideMeeting(t, re, "2026-12-09 11-00 Teams call", 13, 6)
	re.v.recSweep() // both resumed, side by side
	meetWait(t, "both passes reading", func() bool {
		v := re.v.catchViews()
		return len(v) == 2 && v[0].Done >= 5 && v[1].Done >= 5
	})
	v := re.v.catchViews()
	st := re.v.catchStatus()
	if st == nil || st.Words != "Reading 2 meetings, 10 of 12" || st.Card != catchCardID ||
		v[0].Words != "Reading what was skipped, 5 of 6" || v[1].Words != "Reading what was skipped, 5 of 6" {
		t.Fatalf("status %+v, views %+v", st, v)
	}
	c1, ok1 := re.card(catchCardID)
	c2, ok2 := re.card(catchCardID + "-1")
	if !ok1 || !ok2 || !strings.HasPrefix(c2.Text, "2026-12-09 11-00 Teams call. ") || c2.Buttons[0].Label != "Write notes now" {
		t.Fatalf("cards %+v / %+v", c1, c2)
	}
	meetWait(t, "each card's progress", func() bool {
		c1, _ := re.card(catchCardID)
		c2, _ := re.card(catchCardID + "-1")
		return c1.Title == v[0].Words && c2.Title == v[1].Words && c1.Progress > 0.8
	})
	sideMeeting(t, re, "2026-12-09 12-00 Teams call", 25, 6) // a third, while the two are on: it reads at once
	re.v.recSweep()
	meetWait(t, "the third pass", func() bool { v := re.v.catchViews(); return len(v) == 3 && v[2].Ended })
	if v := re.v.catchViews(); v[0].Ended || v[1].Ended {
		t.Fatalf("the third ended the others: %+v", v)
	}
	close(hold)
	re.v.meet.notes.Wait()
	meetWait(t, "the notes", func() bool { return notes.Load() == 3 })
	most, reads, loads := eng.stats()
	if most != 3 || reads != 18 || loads != 1 {
		t.Fatalf("at most %d at once (want 3), %d readings, %d loads", most, reads, loads)
	}
	trs := re.transcripts(t)
	if len(trs) != 3 {
		t.Fatalf("%d transcripts", len(trs))
	}
	for _, tr := range trs {
		first := 1
		for _, f := range []int{13, 25} {
			if strings.Contains(tr, fmt.Sprintf("w: clip %d", f)) {
				first = f
			}
		}
		want := []string{"Them:** a live line"}
		for i := range 6 {
			want = append(want, fmt.Sprintf("w: clip %d\n", first+i))
		}
		inOrder(t, tr, want...)
	}
	for _, v := range re.v.catchViews() {
		if v.Result != "6 skipped parts read, 0 had no speech" {
			t.Fatalf("views %+v", v)
		}
	}
}

// The order inside a meeting stays exact: read side by side and out of order (the later ones quicker), the
// transcript, the echo rule and the counts are the same as read one at a time.
func TestCatchSideOrder(t *testing.T) {
	run := func(readers int) (string, string) {
		texts := map[int]string{1: "we start", 2: "we ship on friday", 3: "we ship on friday", 4: "", 5: "right", 6: "bye"}
		eng := newSideEng(texts)
		for i := 1; i <= 6; i++ {
			eng.delay[i] = time.Duration(7-i) * 10 * time.Millisecond
		}
		re, _ := sideEnv(t, eng, readers)
		mk := catchMark{Model: "whisper-large", Skipped: []voice.Place{
			{Who: voice.Me, From: 5 * sec, To: 7 * sec},
			{Who: voice.Them, From: 20 * sec, To: 22 * sec},
			{Who: voice.Me, From: 20*sec + sec/2, To: 22*sec + sec/2}, // its echo
			{Who: voice.Me, From: 30 * sec, To: 32 * sec},             // no words
			{Who: voice.Them, From: 40 * sec, To: 42 * sec},
			{Who: voice.Me, From: 50 * sec, To: 52 * sec},
			{Who: voice.Them, From: 80 * sec, To: 82 * sec}, // past the end of the files
		}}
		catchFolder(t, re, "2026-12-09 10-00 Meeting", mk, 60, []catchSeg{{1, 5, 7}, {3, 20.5, 22.5}, {4, 30, 32}, {6, 50, 52}},
			[]catchSeg{{2, 20, 22}, {5, 40, 42}}, []voice.Line{{Who: voice.Them, From: 0, To: 70 * sec, Text: "a live line"}})
		re.v.recSweep()
		re.v.meet.notes.Wait()
		most, _, _ := eng.stats()
		if readers > 1 && most < 2 {
			t.Fatalf("%d readers, but at most %d at once", readers, most)
		}
		trs := re.transcripts(t)
		return re.v.catchViews()[0].Result, trs[0]
	}
	res1, tr1 := run(1)
	res4, tr4 := run(4)
	if res1 != res4 || tr1 != tr4 || res1 != "6 skipped parts read, 1 had no speech, 1 were the PC’s sound, 1 weren’t recorded" {
		t.Fatalf("one at a time: %s\n%s\nside by side: %s\n%s", res1, tr1, res4, tr4)
	}
	inOrder(t, tr4, "w: we start", "Them:** w: we ship on friday", "Them:** w: right", "Me:** w: bye")
}

// Stop one pass (Write notes now): the others go on to their end. A reader that breaks ends its own pass (its notes
// come from what was read), never Orbit or the other passes.
func TestCatchSideStopAndBreak(t *testing.T) {
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 30; i++ {
		texts[i] = fmt.Sprintf("clip %d", i)
		eng.delay[i] = 5 * time.Millisecond
	}
	holdA, holdB := make(chan struct{}), make(chan struct{})
	eng.held[3], eng.held[13] = holdA, holdB
	eng.broke = 25
	re, notes := sideEnv(t, eng, 4)
	a := sideMeeting(t, re, "2026-12-09 10-00 Teams call", 1, 4)
	sideMeeting(t, re, "2026-12-09 11-00 Teams call", 11, 4)
	sideMeeting(t, re, "2026-12-09 12-00 Teams call", 21, 6)
	re.v.recSweep()
	meetWait(t, "the broken one to end", func() bool {
		for _, v := range re.v.catchViews() {
			if v.Ended && strings.Contains(v.Result, "stopped: couldn't read with the speech model: the model broke") {
				return true
			}
		}
		return false
	})
	if code, body := re.call("POST", "/api/voice/meeting/now", `{"id":"`+filepath.Base(a)+`"}`); code != 200 {
		t.Fatalf("Write notes now: %d %s", code, body)
	}
	close(holdA) // its reading under way ends (readings aren't cut short), and so does it
	meetWait(t, "the stopped one to end", func() bool { return re.v.catchViews()[0].Ended })
	if v := re.v.catchViews(); v[1].Ended {
		t.Fatalf("stopping one ended another: %+v", v)
	}
	close(holdB)
	re.v.meet.notes.Wait()
	meetWait(t, "the notes", func() bool { return notes.Load() == 3 })
	v := re.v.catchViews()
	if !strings.HasSuffix(v[0].Result, " left") || v[1].Result != "4 skipped parts read, 0 had no speech" {
		t.Fatalf("views %+v", v)
	}
}

// While a meeting is on, a pass waits, whatever its model (a reading beside a live one slowed it from 16 s to 36 s);
// once the meeting ends, it reads.
func TestCatchSideLive(t *testing.T) {
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 4; i++ {
		texts[i] = fmt.Sprintf("clip %d", i)
		eng.delay[i] = 30 * time.Millisecond // long enough for the two readers' readings to meet
	}
	re, notes := sideEnv(t, eng, 2)
	if err := re.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	sideMeeting(t, re, "2026-12-09 10-00 Teams call", 1, 4)
	re.v.recSweep()
	meetWait(t, "the pass to wait", func() bool { v := re.v.catchViews(); return len(v) == 1 && v[0].Waiting })
	time.Sleep(50 * time.Millisecond)
	if _, reads, _ := eng.stats(); reads != 0 || re.v.catchStatus().Words != "Reading what was skipped: waiting for the meeting to end" {
		t.Fatalf("%d read during the meeting; %+v", reads, re.v.catchStatus())
	}
	re.v.meetStop("")
	meetWait(t, "the notes", func() bool { return notes.Load() == 1 })
	if most, reads, _ := eng.stats(); most != 2 || reads != 4 {
		t.Fatalf("after the meeting: %d at once, %d readings", most, reads)
	}
}

// The gate: background readings run at most slots at once; a live reading never waits for them, and one waiting (or
// running) is served before any background one starts; nothing starts while a meeting or Dictation is on; a model that
// reads alone has one at a time.
func TestCatchSideGate(t *testing.T) {
	var g heavyGate
	ctx := context.Background()
	var live atomic.Bool
	on := func() bool { return live.Load() }
	slots := func() int { return 3 }
	var now, most atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := g.enterBack(ctx, "w", false, on, slots); err != nil {
				t.Error(err)
				return
			}
			n := now.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			time.Sleep(5 * time.Millisecond)
			now.Add(-1)
			g.leaveBack("w")
		}()
	}
	wg.Wait()
	if most.Load() != 3 {
		t.Fatalf("%d at once, want 3", most.Load())
	}

	// two running: a live reading goes in at once; while it runs, and while a command waits, none starts
	for range 2 {
		g.enterBack(ctx, "w", false, on, slots)
	}
	t0 := time.Now()
	if err := g.enter(ctx, false); err != nil || time.Since(t0) > 50*time.Millisecond {
		t.Fatal("the live reading waited for the background")
	}
	order := make(chan string, 2)
	go func() { g.enter(ctx, true); order <- "command"; g.leave() }()
	meetWait(t, "the command waiting", func() bool { g.mu.Lock(); defer g.mu.Unlock(); return g.urgent == 1 })
	go func() { g.enterBack(ctx, "w", false, on, slots); order <- "background"; g.leaveBack("w") }()
	time.Sleep(20 * time.Millisecond)
	g.leave()
	if a, b := <-order, <-order; a != "command" || b != "background" {
		t.Fatalf("order %s, %s", a, b)
	}
	g.leaveBack("w")
	g.leaveBack("w")

	// a meeting or Dictation on: none; a model that reads alone: one at a time
	live.Store(true)
	cctx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	if g.enterBack(cctx, "w", false, on, slots) == nil {
		t.Fatal("a background reading while live")
	}
	cancel()
	live.Store(false)
	g.enterBack(ctx, "light", true, on, slots)
	cctx, cancel = context.WithTimeout(ctx, 30*time.Millisecond)
	if g.enterBack(cctx, "light", true, on, slots) == nil {
		t.Fatal("a model that reads alone read twice at once")
	}
	cancel()
	g.leaveBack("light")
	if g.back != 0 || len(g.per) != 0 {
		t.Fatalf("left: %d, %v", g.back, g.per)
	}
}

// Claude writes at most notesAtOnce notes at once; the others wait their turn, in the order they came.
func TestCatchClaudeTurns(t *testing.T) {
	var c claudeTurns
	var now, most atomic.Int32
	var mu sync.Mutex
	var order []int
	c.take() // one is on: the rest queue behind it in the order they come
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.take()
			mu.Lock()
			order = append(order, i)
			mu.Unlock()
			<-release
			n := now.Add(1)
			for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
			}
			time.Sleep(10 * time.Millisecond)
			now.Add(-1)
			c.give()
		}()
		meetWait(t, "it has its turn or a place in the queue", func() bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.on+len(c.queue) == i+2
		})
	}
	close(release)
	c.give()
	wg.Wait()
	if most.Load() != int32(notesAtOnce) {
		t.Fatalf("%d at once, want %d", most.Load(), notesAtOnce)
	}
	if c.on != 0 || len(c.queue) != 0 {
		t.Fatal("turns left")
	}

	// one at a time: they go in the order they came
	old := notesAtOnce
	t.Cleanup(func() { notesAtOnce = old })
	notesAtOnce = 1
	order = nil
	c.take()
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.take()
			order = append(order, i) // one at a time: no lock needed
			c.give()
		}()
		meetWait(t, "in the queue", func() bool { c.mu.Lock(); defer c.mu.Unlock(); return len(c.queue) == i+1 })
	}
	c.give()
	wg.Wait()
	if fmt.Sprint(order) != "[0 1 2 3 4 5]" {
		t.Fatalf("out of order: %v", order)
	}
}

// Notes of several meetings are written at the same time, at most notesAtOnce: three meetings' notes at once, a
// fourth after.
func TestCatchNotesAtOnce(t *testing.T) {
	eng := newSideEng(map[int]string{1: "one", 2: "two", 3: "three", 4: "four"})
	re, _ := sideEnv(t, eng, 4)
	var now, most atomic.Int32
	var n atomic.Int32
	re.setSay(func(string) ([]claudecode.Line, claudecode.ResultInfo, error) {
		c := now.Add(1)
		for m := most.Load(); c > m && !most.CompareAndSwap(m, c); m = most.Load() {
		}
		time.Sleep(60 * time.Millisecond)
		now.Add(-1)
		return answers(fmt.Sprintf("# Notes %d\nWith: Sam\n\nNotes.\n\n## Decisions\n\nNone.", n.Add(1)))("")
	})
	for i := 1; i <= 4; i++ {
		sideMeeting(t, re, fmt.Sprintf("2026-12-09 1%d-00 Teams call", i), i, 1)
	}
	re.v.recSweep()
	meetWait(t, "the notes", func() bool { return n.Load() == 4 })
	if most.Load() != 3 {
		t.Fatalf("%d notes at once", most.Load())
	}
}

// The time left: from the pass's own reading time in this run (not the time it waited, nor what an earlier Read again
// read), and only while it reads; the words for it, and for what a pass waits for.
func TestCatchLeft(t *testing.T) {
	var c catchState
	j := &catchJob{places: make([]voice.Place, 100), done: 10, spent: time.Minute}
	if l := j.left(); l != 0 {
		t.Fatalf("left %v while it doesn't read", l)
	}
	if w := c.words(j, catchLiveNow{}); w != "Reading what was skipped: waiting its turn" {
		t.Fatal(w)
	}
	if w := c.words(j, catchLiveNow{meet: true}); w != "Reading what was skipped: waiting for the meeting to end" {
		t.Fatal(w)
	}
	if w := c.words(j, catchLiveNow{dict: true}); w != "Reading what was skipped: waiting for the dictation to end" {
		t.Fatal(w)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	before := &catchJob{dir: "/x/2026-12-09 10-00 Teams call", ctx: ctx, seq: 1}
	j.ctx, j.seq, j.again = ctx, 2, true
	c.jobs = []*catchJob{before, j}
	if w := c.words(j, catchLiveNow{}); w != "Reading again: waiting for ‘2026-12-09 10-00 Teams call’ to be read first" {
		t.Fatal(w)
	}
	j.reading = 1
	if l := j.left(); l < 8*time.Minute || l > 10*time.Minute {
		t.Fatalf("left %v", l)
	}
	if w := c.words(j, catchLiveNow{}); w != "Reading again, 10 of 100, about 9 min left" {
		t.Fatal(w)
	}
	j.kept, j.done, j.spent = 8, 12, time.Minute // 4 read in this run: 15 s each, 88 to go
	if l := j.left(); l != 22*time.Minute {
		t.Fatalf("left %v", l)
	}
	j.kept, j.done, j.spent = 0, 2, time.Hour
	if w := c.words(j, catchLiveNow{}); w != "Reading again, 2 of 100" { // too few read to tell
		t.Fatal(w)
	}
	for d, want := range map[time.Duration]string{0: "", 40 * time.Second: ", under a minute left", 90 * time.Second: ", about 2 min left"} {
		if got := catchLeftWords(d); got != want {
			t.Fatalf("%v: %q", d, got)
		}
	}
}
