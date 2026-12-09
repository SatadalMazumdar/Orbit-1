// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/usage"
	"orbit/internal/voice"
)

// againFolder is a recording whose sound Read again reads: clips first..first+4, Me and Them in turn, 13 s each, and
// an old transcript.md.
func againFolder(t *testing.T, re *recEnv, name string, first int) string {
	t.Helper()
	return catchFolder(t, re, name, catchMark{Call: "Teams"}, 80, []catchSeg{{first, 1, 14}, {first + 2, 31, 44}, {first + 4, 61, 74}},
		[]catchSeg{{first + 1, 16, 29}, {first + 3, 46, 59}}, []voice.Line{{Who: voice.Me, From: 0, To: sec, Text: "old words"}})
}

// clipWords are words no two clips share (the echo rule takes alike lines from Me and Them for one).
var clipWords = []string{"", "apples pears plums", "bridges roads tunnels", "candles lamps torches", "dolphins whales seals",
	"engines wheels gears", "forests meadows hills", "glaciers rivers lakes", "harbours docks piers", "islands reefs bays"}

// clipText is clip i's words: those of i's last digit.
func clipText(i int) string { return clipWords[i%10] }

// againEnv is sideEnv with Read again reading with eng too ("whisper-large" as the meeting model).
func againEnv(t *testing.T, eng *sideEng, readers int) *recEnv {
	re, _ := sideEnv(t, eng, readers)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Speech = "whisper-large"; return nil })
	return re
}

// releaseHeld lets every reading eng holds go before the test's cleanup waits for the passes (a failure would leave
// one held for ever).
func releaseHeld(t *testing.T, eng *sideEng) {
	t.Cleanup(func() {
		eng.mu.Lock()
		defer eng.mu.Unlock()
		for _, ch := range eng.held {
			select {
			case <-ch:
			default:
				close(ch)
			}
		}
	})
}

// started are the clips eng began reading, in order.
func (e *sideEng) startedNow() []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.started)
}

// jobsNow are the passes running, in the order they started.
func (re *recEnv) jobsNow() []*catchJob {
	c := &re.v.meet.catch
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.jobs)
}

// Several passes started together with one reader: each starts at once with its own card, but they read one after
// another, a pass after a meeting before the Read agains and the Read agains in the order they were pressed, each
// finished before the next begins; the ones waiting say what for, and show no time left. While a meeting is on none
// reads and none spends its allowance; they all finish though together they take far longer than one allowance.
func TestCatchTurns(t *testing.T) {
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 40; i++ {
		texts[i] = clipText(i)
		eng.delay[i] = 20 * time.Millisecond
	}
	hold := make(chan struct{})
	eng.held[1] = hold
	re := againEnv(t, eng, 1)
	releaseHeld(t, eng)
	re.setSay(answers("# Notes\nWith: Sam\n\nNotes.\n\n## Decisions\n\nNone."))
	oldAgain := catchMostAgain
	t.Cleanup(func() { catchMostAgain = oldAgain })
	catchMostAgain = 1500 * time.Millisecond // each one's own work is well under it; all of them waiting are far over
	t0 := time.Now()
	r1 := againFolder(t, re, "2026-12-01 10-00 Teams call", 1)
	r2 := againFolder(t, re, "2026-12-02 10-00 Teams call", 11)
	r3 := againFolder(t, re, "2026-12-03 10-00 Teams call", 21)
	for _, d := range []string{r1, r2, r3} {
		if err := re.v.catchAgain(d); err != nil {
			t.Fatal(err)
		}
	}
	meetWait(t, "the first one reading", func() bool { return len(eng.startedNow()) == 1 })
	first := "Reading again: waiting for ‘2026-12-01 10-00 Teams call’ to be read first"
	meetWait(t, "the others found their speech", func() bool { v := re.v.catchViews(); return v[1].Words == first && v[2].Words == first })
	v := re.v.catchViews()
	if len(v) != 3 || v[1].Words != first || v[2].Words != first || !v[1].Waiting || v[1].Left != 0 || v[0].Waiting {
		t.Fatalf("views %+v", v)
	}
	for _, id := range []string{catchCardID, catchCardID + "-1", catchCardID + "-2"} {
		if c, ok := re.card(id); !ok || c.Buttons[0].Label != "Stop" {
			t.Fatalf("card %s: %+v", id, c)
		}
	}

	// a meeting ends: its pass goes before the Read agains still to read
	sideMeeting(t, re, "2026-12-04 10-00 Teams call", 31, 3)
	re.v.recSweep()
	meetWait(t, "its pass waiting for its turn", func() bool {
		jobs := re.jobsNow()
		if len(jobs) != 4 {
			return false
		}
		c := &re.v.meet.catch
		c.mu.Lock()
		defer c.mu.Unlock()
		return jobs[3].on > 0
	})
	if j := re.jobsNow()[3]; j.allow != 0 || time.Until(j.until) < catchMost-time.Minute {
		t.Fatalf("after a meeting: allowance %v, until %v", j.allow, time.Until(j.until))
	}

	// a meeting is on: the reading under way ends, nothing more is read, and no pass's allowance goes down
	if err := re.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	close(hold)
	meetWait(t, "the reading under way", func() bool { return re.v.catchViews()[0].Done == 1 })
	spent := func() []time.Duration {
		var out []time.Duration
		c := &re.v.meet.catch
		for _, j := range re.jobsNow() {
			c.mu.Lock()
			out = append(out, j.used())
			c.mu.Unlock()
		}
		return out
	}
	meetWait(t, "the first one waiting too", func() bool { return re.v.catchViews()[0].Waiting })
	before := spent()
	time.Sleep(catchMostAgain + 100*time.Millisecond) // longer than a whole allowance
	if after := spent(); !slices.Equal(before, after) || len(eng.startedNow()) != 1 {
		t.Fatalf("during the meeting: spent %v, then %v; read %v", before, after, eng.startedNow())
	}
	for _, v := range re.v.catchViews() {
		if v.Ended || !strings.HasSuffix(v.Words, ": waiting for the meeting to end") {
			t.Fatalf("during the meeting: %+v", v)
		}
	}
	re.v.meetStop("")
	re.v.meet.notes.Wait()
	meetWait(t, "the notes", func() bool { return len(re.notesConvs()) == 4 })
	if took := time.Since(t0); took < catchMostAgain {
		t.Fatalf("took %v: it proves nothing", took)
	}
	want := []int{1, 31, 32, 33, 2, 3, 4, 5, 11, 12, 13, 14, 15, 21, 22, 23, 24, 25}
	if got := eng.startedNow(); !slices.Equal(got, want) {
		t.Fatalf("read in the order %v, want %v", got, want)
	}
	for _, v := range re.v.catchViews() {
		if v.Again && v.Result != "5 parts read, 0 had no speech" || !v.Again && v.Result != "3 skipped parts read, 0 had no speech" {
			t.Fatalf("views %+v", re.v.catchViews())
		}
	}
	for _, j := range re.jobsNow() {
		if j.spent <= 0 || j.again && j.spent >= catchMostAgain {
			t.Fatalf("%s spent %v", j.dir, j.spent)
		}
	}
}

// With more readers than the first pass can use (its stretches are all taken), the next one in turn gets the free one.
func TestCatchTurnsMore(t *testing.T) {
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 30; i++ {
		texts[i] = clipText(i)
	}
	hold := make(chan struct{})
	eng.held[1] = hold
	re := againEnv(t, eng, 2)
	releaseHeld(t, eng)
	re.setSay(answers("# Notes\nWith: Sam\n\nNotes.\n\n## Decisions\n\nNone."))
	r1 := againFolder(t, re, "2026-12-01 10-00 Teams call", 1)
	r2 := againFolder(t, re, "2026-12-02 10-00 Teams call", 11)
	for _, d := range []string{r1, r2} {
		if err := re.v.catchAgain(d); err != nil {
			t.Fatal(err)
		}
	}
	meetWait(t, "the second one reading", func() bool { return slices.Contains(eng.startedNow(), 11) })
	got := eng.startedNow()
	if i := slices.Index(got, 11); i != 5 || slices.Max(got[:5]) != 5 {
		t.Fatalf("the second one read before the first one's stretches were all taken: %v", got)
	}
	if v := re.v.catchViews(); v[0].Ended || v[0].Done != 4 {
		t.Fatalf("the first one: %+v", v)
	}
	close(hold)
	re.v.meet.notes.Wait()
	for _, v := range re.v.catchViews() {
		if v.Result != "5 parts read, 0 had no speech" {
			t.Fatalf("views %+v", re.v.catchViews())
		}
	}
}

// Read again's bound is its reading time (catchMostAgain): no wall clock, nothing by its sound. A reader slower than
// three times the sound still finishes.
func TestCatchAgainSlow(t *testing.T) {
	texts := map[int]string{1: "one", 2: "two", 3: "three"}
	eng := newSideEng(texts)
	for i := 1; i <= 3; i++ {
		eng.delay[i] = 200 * time.Millisecond // 4 times its 50 ms of sound
	}
	re := againEnv(t, eng, 1)
	re.setSay(answers("# Slow\nWith: Sam\n\nSlow.\n\n## Decisions\n\nNone."))
	dir := catchFolder(t, re, "2026-12-01 10-00 Teams call", catchMark{Call: "Teams"}, 10,
		[]catchSeg{{1, 1, 1.05}, {3, 5, 5.05}}, []catchSeg{{2, 3, 3.05}}, []voice.Line{{Who: voice.Me, From: 0, To: sec, Text: "old words"}})
	// places this short aren't found by cutting: an earlier Read again found them (and read none)
	places := []voice.Place{{Who: voice.Me, From: sec, To: sec + sec/20}, {Who: voice.Them, From: 3 * sec, To: 3*sec + sec/20},
		{Who: voice.Me, From: 5 * sec, To: 5*sec + sec/20}}
	k, err := catchKeepStart(dir, "whisper-large", places)
	if err != nil {
		t.Fatal(err)
	}
	k.close()
	if err := re.v.catchAgain(dir); err != nil {
		t.Fatal(err)
	}
	j := re.jobsNow()[0]
	if j.allow != catchMostAgain || !j.until.IsZero() {
		t.Fatalf("allowance %v, until %v", j.allow, j.until)
	}
	re.v.meet.notes.Wait()
	if v := re.v.catchViews(); v[0].Result != "3 parts read, 0 had no speech" {
		t.Fatalf("views %+v", v)
	}
	_, tr := re.moved(t)
	inOrder(t, tr, "Me:** w: one", "Them:** w: two", "Me:** w: three")

}

// Read again stopped at k of n keeps what it read; pressed again with the same model it reads only the other n − k,
// says it goes on, and its transcript and result are those of a run that never stopped; each reading is counted once.
// The kept part is gone once it completes. A changed model starts over. The sweep deletes it with the sound.
func TestCatchAgainKeeps(t *testing.T) {
	st, _, _ := usageTest(t)
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 40; i++ {
		texts[i] = clipText(i)
	}
	re := againEnv(t, eng, 1)
	releaseHeld(t, eng)
	re.setSay(answers("# Kept\nWith: Sam\n\nKept.\n\n## Decisions\n\nNone."))

	// a run that never stops
	whole := againFolder(t, re, "2026-12-01 10-00 Teams call", 1)
	if err := re.v.catchAgain(whole); err != nil {
		t.Fatal(err)
	}
	re.v.meet.notes.Wait()
	wantRes := re.v.catchViews()[0].Result
	wantTr := re.transcripts(t)[0]
	if _, err := os.Stat(filepath.Join(re.data, "2026-12-01 10-00 Teams call", catchKeptFile)); err == nil {
		t.Fatal("the kept part stayed after a complete pass")
	}
	if wantRes != "5 parts read, 0 had no speech" || !strings.Contains(wantTr, "w: engines wheels gears") {
		t.Fatalf("%s\n%s", wantRes, wantTr)
	}
	reads0 := 5

	// the same sound, stopped while its third stretch is read
	hold := make(chan struct{})
	eng.held[13] = hold
	dir := againFolder(t, re, "2026-12-02 10-00 Teams call", 11)
	old, _ := os.ReadFile(filepath.Join(dir, recTranscript))
	if err := re.v.catchAgain(dir); err != nil {
		t.Fatal(err)
	}
	meetWait(t, "the third stretch", func() bool { return slices.Contains(eng.startedNow(), 13) })
	re.v.catchStop(dir)
	close(hold) // the reading under way ends after the stop: it's kept all the same
	re.v.meet.notes.Wait()
	if now, _ := os.ReadFile(filepath.Join(dir, recTranscript)); string(now) != string(old) {
		t.Fatalf("stopped, but the transcript changed:\n%s", now)
	}
	if _, read, ok := catchKeepLoad(dir, "whisper-large"); !ok || len(read) != 3 {
		t.Fatalf("kept %v %v", read, ok)
	}

	// pressed again: it goes on from there
	hold = make(chan struct{})
	eng.held[15] = hold
	if err := re.v.catchAgain(dir); err != nil {
		t.Fatal(err)
	}
	meetWait(t, "the last stretch", func() bool { return slices.Contains(eng.startedNow(), 15) })
	cardID := re.v.catchJobOf(dir).card
	c, _ := re.card(cardID)
	if v := re.v.catchViews(); v[len(v)-1].Kept != 3 || !strings.HasPrefix(c.Text, "Continuing: 3 of 5 already read. ") {
		t.Fatalf("views %+v, card %+v", v, c)
	}
	close(hold)
	re.v.meet.notes.Wait()
	got := eng.startedNow()
	if n := len(got) - reads0; n != 5 || got[len(got)-2] != 14 || got[len(got)-1] != 15 {
		t.Fatalf("read %v: %d for the stopped one and the one that went on, want 3 + 2", got, n)
	}
	same := 0
	for _, s := range re.transcripts(t) {
		if s == wantTr {
			same++
		}
	}
	v := re.v.catchViews()
	if v[len(v)-1].Result != wantRes || same != 2 {
		t.Fatalf("went on: %s, %d transcripts like the whole run's: %q", v[len(v)-1].Result, same, re.transcripts(t))
	}
	for _, base := range []string{re.data, filepath.Join(re.srv.vaultDir(), recMeetings)} {
		list, _ := os.ReadDir(base)
		for _, e := range list {
			if _, err := os.Stat(filepath.Join(base, e.Name(), catchKeptFile)); err == nil {
				t.Fatalf("a kept part stayed in %s", e.Name())
			}
		}
	}
	if sp := speechOf(t, today(st), "whisper-large", usage.UseAgain); sp.Readings != 10 {
		t.Fatalf("%d readings counted, want 10 (5 + 3 + 2)", sp.Readings)
	}

	// another model: it starts over
	hold = make(chan struct{})
	eng.held[23] = hold
	other := againFolder(t, re, "2026-12-03 10-00 Teams call", 21)
	if err := re.v.catchAgain(other); err != nil {
		t.Fatal(err)
	}
	meetWait(t, "the third stretch", func() bool { return slices.Contains(eng.startedNow(), 23) })
	re.v.catchStop(other)
	close(hold)
	re.v.meet.notes.Wait()
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Speech = "whisper-turbo"; return nil })
	n0 := len(eng.startedNow())
	if err := re.v.catchAgain(other); err != nil {
		t.Fatal(err)
	}
	re.v.meet.notes.Wait()
	if n := len(eng.startedNow()) - n0; n != 5 || re.v.catchViews()[len(re.v.catchViews())-1].Kept != 0 {
		t.Fatalf("another model read %d, kept %+v", n, re.v.catchViews())
	}

	// the sweep: with the sound, the kept part goes
	hold = make(chan struct{})
	eng.held[33] = hold
	swept := againFolder(t, re, "2026-12-04 10-00 Teams call", 31)
	if err := re.v.catchAgain(swept); err != nil {
		t.Fatal(err)
	}
	meetWait(t, "the third stretch", func() bool { return slices.Contains(eng.startedNow(), 33) })
	re.v.catchStop(swept)
	close(hold)
	re.v.meet.notes.Wait()
	kept := filepath.Join(swept, catchKeptFile)
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("nothing kept")
	}
	recSweepIn(re.data, "", 1, time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local))
	if _, err := os.Stat(kept); err == nil || recHasSound(swept) {
		t.Fatal("the sweep left the kept part")
	}
	// and one whose sound went some other way
	os.WriteFile(kept, []byte("{}\n"), 0o600)
	recSweepIn(re.data, "", -1, time.Now())
	if _, err := os.Stat(kept); err == nil {
		t.Fatal("a kept part without its sound stayed")
	}
}

// Orbit stopped during a Read again (the pass gone from memory, the last line cut short): the next Read again goes on
// from what was kept.
func TestCatchAgainRestart(t *testing.T) {
	texts := map[int]string{}
	eng := newSideEng(texts)
	for i := 1; i <= 5; i++ {
		texts[i] = clipText(i)
	}
	re := againEnv(t, eng, 1)
	re.setSay(answers("# Restarted\nWith: Sam\n\nGone on.\n\n## Decisions\n\nNone."))
	dir := againFolder(t, re, "2026-12-01 10-00 Teams call", 1)
	j := &catchJob{dir: dir, ctx: context.Background()}
	if err := re.v.catchCutIn(j, re.eng); err != nil || len(j.places) != 5 {
		t.Fatalf("%v, %d places", err, len(j.places))
	}
	k, err := catchKeepStart(dir, "whisper-large", j.places)
	if err != nil {
		t.Fatal(err)
	}
	k.add(0, "w: apples pears plums", false)
	k.add(1, "w: bridges roads tunnels", false)
	k.close()
	f, _ := os.OpenFile(filepath.Join(dir, catchKeptFile), os.O_WRONLY|os.O_APPEND, 0)
	f.WriteString(`{"i":2,"te`) // Orbit stopped while writing
	f.Close()
	if err := re.v.catchAgain(dir); err != nil {
		t.Fatal(err)
	}
	re.notesSaved(t)
	if got := eng.startedNow(); !slices.Equal(got, []int{3, 4, 5}) {
		t.Fatalf("read %v", got)
	}
	_, tr := re.moved(t)
	inOrder(t, tr, "Me:** w: apples pears plums", "Them:** w: bridges roads tunnels", "Me:** w: candles lamps torches", "Them:** w: dolphins whales seals", "Me:** w: engines wheels gears")
	if v := re.v.catchViews(); v[0].Result != "5 parts read, 0 had no speech" || v[0].Kept != 2 {
		t.Fatalf("views %+v", v)
	}
}
