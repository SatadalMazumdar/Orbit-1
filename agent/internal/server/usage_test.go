// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/usage"
	"orbit/internal/voice"
)

// usageClockT is the fake clock the counts are timed with.
type usageClockT struct {
	mu sync.Mutex
	t  time.Time
}

func (c *usageClockT) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *usageClockT) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// usageTest counts into a store of its own, on a fake clock, until the test ends.
func usageTest(t *testing.T) (*usage.Store, *usageClockT, string) {
	t.Helper()
	c := &usageClockT{t: time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)}
	p := filepath.Join(t.TempDir(), "usage.json")
	st := usage.Open(p, c.now, []string{"light", "heavy", "whisper-large"})
	oldClock := usageClock
	usageClock = c.now
	usageNow.Store(st)
	t.Cleanup(func() { usageNow.Store(nil); usageClock = oldClock })
	return st, c, p
}

// today is the day's counts.
func today(st *usage.Store) usage.Day { return st.Report(1, usage.ByTotal).Periods[0].Day }

func speechOf(t *testing.T, d usage.Day, model, use string) usage.Speech {
	t.Helper()
	sm := d.Speech[model]
	if sm == nil || sm.Uses[use] == nil {
		t.Fatalf("no %s %s in %+v", model, use, d.Speech)
	}
	return *sm.Uses[use]
}

// timedReader takes took on the fake clock for each reading; with words, it gives word times too.
type timedReader struct {
	c    *usageClockT
	took time.Duration
	gate chan struct{} // nil: reads at once; else waits for it
}

func (r *timedReader) Transcribe(s []float32) (string, error) {
	if r.gate != nil {
		<-r.gate
	}
	r.c.add(r.took)
	return "hello", nil
}

func (r *timedReader) Close() {}

type wordsReader struct{ timedReader }

func (r *wordsReader) TranscribeWords(s []float32) (string, []voice.WordAt, error) {
	r.c.add(r.took)
	return "hello", []voice.WordAt{{Text: "hello"}}, nil
}

func (r *wordsReader) TranscribeLang(s []float32, lang string) (string, error) {
	r.c.add(r.took)
	return "नमस्ते", nil
}

func TestUsageSpeechReadings(t *testing.T) {
	st, c, _ := usageTest(t)
	plain := &timedReader{c: c, took: 2 * time.Second}
	r := speechCounted(plain, config.SpeechLight, useCommands)
	if text, err := r.Transcribe(make([]float32, 3*voice.Rate)); text != "hello" || err != nil {
		t.Fatalf("%q %v", text, err)
	}
	// a model that reads only English reads a Hindi question in English: counted once
	if text, _ := r.TranscribeLang(make([]float32, voice.Rate), voice.LangHindiEnglish); text != "hello" {
		t.Fatalf("lang %q", text)
	}
	// no word times: as the model alone (voice.Session asks Engine for them), nothing read
	if _, _, err := r.TranscribeWords(make([]float32, voice.Rate)); !errors.Is(err, errNoWordTimes) {
		t.Fatalf("words: %v", err)
	}
	sp := speechOf(t, today(st), "light", useCommands)
	if sp.Readings != 2 || sp.SoundSec != 4 || sp.ComputeSec != 4 {
		t.Fatalf("light %+v", sp)
	}
	// a model with word times and languages: each counted
	w := speechCounted(&wordsReader{timedReader{c: c, took: time.Second}}, "whisper-large", useDictation)
	w.TranscribeWords(make([]float32, voice.Rate/2))
	w.TranscribeLang(make([]float32, voice.Rate/2), voice.LangHindiEnglish)
	if sp := speechOf(t, today(st), "whisper-large", useDictation); sp.Readings != 2 || sp.SoundSec != 1 || sp.ComputeSec != 2 {
		t.Fatalf("whisper %+v", sp)
	}
	// counted again for another use: not twice
	again := speechCounted(r, config.SpeechLight, useShortcut)
	if again.r != plain {
		t.Fatal("wrapped twice")
	}
	again.Transcribe(make([]float32, voice.Rate))
	if sp := speechOf(t, today(st), "light", useShortcut); sp.Readings != 1 {
		t.Fatalf("shortcut %+v", sp)
	}
	// not counting (tests, the demo): reads all the same
	usageNow.Store(nil)
	if text, err := r.Transcribe(make([]float32, voice.Rate)); text != "hello" || err != nil {
		t.Fatal("reading while not counting")
	}
}

// The chosen model's reading for a command came too late: counted, and its reading once it's done.
func TestUsageHeavyTooSlow(t *testing.T) {
	st, c, _ := usageTest(t)
	slow := &timedReader{c: c, took: 3 * time.Second, gate: make(chan struct{})}
	v := &voiceState{}
	h := heavyCommand{v: v, eng: slow, wait: 20 * time.Millisecond, model: "whisper-large"}
	if _, err := speechUse(h, useShortcut).Transcribe(make([]float32, voice.Rate)); !errors.Is(err, errHeavySlow) {
		t.Fatalf("err %v", err)
	}
	close(slow.gate)
	deadline := time.Now().Add(2 * time.Second)
	for {
		sp := today(st).Speech["whisper-large"]
		if sp != nil && sp.Uses[useShortcut] != nil && sp.Uses[useShortcut].Readings == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the reading wasn't counted: %+v", today(st).Speech)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if sp := speechOf(t, today(st), "whisper-large", useShortcut); sp.TooSlow != 1 || sp.ComputeSec != 3 {
		t.Fatalf("shortcut %+v", sp)
	}
	if sp := today(st).Speech["whisper-large"].Uses[useCommands]; sp != nil {
		t.Fatalf("counted as commands too: %+v", sp)
	}
	if speechUse(nil, useShortcut) != nil {
		t.Fatal("nil became a reader")
	}
}

func TestUsageModelLoads(t *testing.T) {
	st, c, _ := usageTest(t)
	e, err := usageLoad("whisper-large", func() (int, error) { c.add(4 * time.Second); return 7, nil })
	if e != 7 || err != nil {
		t.Fatal(e, err)
	}
	usageLoad("heavy", func() (int, error) { return 0, errors.New("no") }) // failed: not counted
	d := today(st)
	if m := d.Speech["whisper-large"]; m.Loads != 1 || m.LoadSec != 4 || d.Speech["heavy"] != nil {
		t.Fatalf("loads %+v", d.Speech)
	}
	// the chosen model loaded for the listener (heavyAcquire)
	oldLoad, oldInst := heavyLoad, heavyInstalled
	t.Cleanup(func() { heavyLoad, heavyInstalled = oldLoad, oldInst })
	heavyInstalled = func(string) bool { return true }
	heavyLoad = func(string) (heavyReader, error) { return usageHeavy{}, nil }
	v := &voiceState{}
	if eng, why := v.heavyAcquire("heavy"); eng == nil {
		t.Fatal(why)
	}
	if m := today(st).Speech["heavy"]; m == nil || m.Loads != 1 {
		t.Fatalf("heavy %+v", today(st).Speech)
	}
}

type usageHeavy struct{}

func (usageHeavy) Transcribe([]float32) (string, error) { return "", nil }
func (usageHeavy) Close()                               {}

func TestUsageMeetingEnd(t *testing.T) {
	st, c, _ := usageTest(t)
	start := c.now()
	c.add(54 * time.Minute)
	r := &meetRun{start: start, call: "Zoom", model: "whisper-large", rec: &meetRec{state: recEnded, from: 60 * voice.Rate, skip: 30 * voice.Rate}}
	r.hold.paused = 2 * time.Minute
	r.wait.Dropped, r.wait.DropN = 4, 40*voice.Rate
	meetCount(r, 9)
	d := today(st)
	if m := d.Meetings; m.Count != 1 || m.ByItself != 1 || m.ListenedSec != 52*60 || m.PausedSec != 120 || m.Recorded != 1 ||
		m.RecordedSec != 54*60-90 {
		t.Fatalf("meetings %+v", m)
	}
	if sp := speechOf(t, d, "whisper-large", useMeeting); sp.Behind != 4 || sp.BehindSec != 40 || sp.LeftForAfter != 9 || sp.NeverRead != 0 {
		t.Fatalf("speech %+v", sp)
	}
	// by hand, not recorded, nothing kept: what it skipped and what still waited are never read
	r2 := &meetRun{start: c.now(), model: config.SpeechLight}
	c.add(10 * time.Minute)
	r2.wait.Push(voice.Stretch{Samples: make([]float32, voice.Rate)})
	r2.wait.Dropped = 1
	meetCount(r2, -1)
	d = today(st)
	if m := d.Meetings; m.Count != 2 || m.ByHand != 1 || m.Recorded != 1 || m.ListenedSec != 62*60 {
		t.Fatalf("meetings %+v", m)
	}
	if sp := speechOf(t, d, "light", useMeeting); sp.NeverRead != 2 {
		t.Fatalf("light %+v", sp)
	}
	// a meeting's pause is added up when it's resumed
	r3 := &meetRun{start: c.now()}
	r3.holdSet(true, 0)
	time.Sleep(10 * time.Millisecond)
	r3.holdSet(false, 0)
	if r3.hold.paused < 10*time.Millisecond {
		t.Fatalf("paused %v", r3.hold.paused)
	}
}

func TestUsageCatchUpPass(t *testing.T) {
	st, c, _ := usageTest(t)
	j := &catchJob{model: "whisper-large", missing: 1}
	ctx := catchCtx(j)
	speechCtx(ctx, &timedReader{c: c, took: 5 * time.Second}).Transcribe(make([]float32, 10*voice.Rate))
	catchCount(j, 6, 2)
	again := &catchJob{again: true}
	speechCtx(catchCtx(again), &timedReader{c: c, took: time.Second}).Transcribe(make([]float32, voice.Rate))
	catchCount(again, 50, 0) // Read again: its readings, not stretches left
	d := today(st)
	if sp := speechOf(t, d, "whisper-large", usage.UseAfter); sp.Readings != 1 || sp.SoundSec != 10 || sp.ComputeSec != 5 ||
		sp.ReadAfter != 6 || sp.NeverRead != 3 {
		t.Fatalf("after %+v", sp)
	}
	if sp := speechOf(t, d, "light", usage.UseAgain); sp.Readings != 1 || sp.ReadAfter != 0 {
		t.Fatalf("again %+v", sp)
	}
	// a context that isn't a pass's: the reader as it is
	plain := &timedReader{c: c}
	if speechCtx(context.Background(), plain) != voice.Transcriber(plain) {
		t.Fatal("wrapped without a pass")
	}
}

func TestUsageDictation(t *testing.T) {
	st, _, _ := usageTest(t)
	r := &dictRun{n: 12 * voice.Rate}
	dictCount(r, true)
	dictCount(&dictRun{n: voice.Rate}, false) // cancelled
	typedCount("héllo wörld")
	if d := today(st).Dictation; d.Count != 1 || d.SpokenSec != 12 || d.Chars != 11 {
		t.Fatalf("dictation %+v", d)
	}
}

// usageConv is a conversation that answers as told.
type usageConv struct {
	c    *usageClockT
	took time.Duration
	res  claudecode.ResultInfo
	err  error
}

func (f *usageConv) Ask(ctx context.Context, q string, on func(claudecode.Line)) (claudecode.ResultInfo, error) {
	f.c.add(f.took)
	if ctx.Err() != nil {
		return claudecode.ResultInfo{}, ctx.Err()
	}
	return f.res, f.err
}
func (f *usageConv) Alive() bool       { return true }
func (f *usageConv) Close()            {}
func (f *usageConv) SessionID() string { return "" }

func TestUsageClaudeCalls(t *testing.T) {
	st, c, _ := usageTest(t)
	spend := claudecode.Spend{Known: true, Models: map[string]claudecode.ModelSpend{
		"claude-opus-4-5-20251101":  {In: 5, Out: 300, CacheRead: 1000, CacheWrite: 200, CostUSD: 0.03},
		"claude-haiku-4-5-20251001": {In: 40, Out: 4, CostUSD: 0.0001},
	}}
	ok := &usageConv{c: c, took: 4 * time.Second, res: claudecode.ResultInfo{Text: "4", Spend: spend}}
	if res, err := (claudeCount{ok, claudeUse(&claudeRun{voice: true})}).Ask(context.Background(), "what's 2+2", nil); err != nil || res.Text != "4" {
		t.Fatal(res, err)
	}
	limit := &usageConv{c: c, took: time.Second, res: claudecode.ResultInfo{IsError: true, Text: "Claude AI usage limit reached|1765300000"}}
	claudeCount{limit, quickUse("clean-prompt.txt")}.Ask(context.Background(), "tidy", nil)
	late := &usageConv{c: c, took: 90 * time.Second, err: errors.New("Claude didn't answer in time")}
	claudeCount{late, quickUse("fallback-prompt.txt")}.Ask(context.Background(), "x", nil)
	broke := &usageConv{c: c, err: errors.New("Claude Code stopped: exit status 1")}
	claudeCount{broke, claudeUse(&claudeRun{meeting: true})}.Ask(context.Background(), "x", nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	claudeCount{ok, claudeUse(&claudeRun{})}.Ask(ctx, "x", nil) // "Orbit, stop": cancelled, not failed
	dctx, dcancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer dcancel()
	claudeCount{ok, useNotes}.Ask(dctx, "x", nil) // its bound passed
	claudeCount{ok, claudeUse(&claudeRun{quiet: true})}.Ask(context.Background(), "x", nil)

	d := today(st)
	ask := d.Claude[usage.ClaudeAsk]["claude-opus-4-5-20251101"]
	if ask == nil || ask.Calls != 1 || ask.WaitSec != 4 || ask.Reported != 1 || ask.TokensOut != 300 || ask.CacheRead != 1000 || ask.CostUSD != 0.03 {
		t.Fatalf("ask %+v", d.Claude[usage.ClaudeAsk])
	}
	if h := d.Claude[usage.ClaudeAsk]["claude-haiku-4-5-20251001"]; h == nil || h.Calls != 0 || h.TokensIn != 40 {
		t.Fatalf("haiku %+v", h)
	}
	for _, w := range []struct{ use, kind string }{{usage.ClaudeCleanup, usage.FailLimit}, {usage.ClaudeFallback, usage.FailTimeout},
		{usage.ClaudeMeeting, usage.FailOther}, {usage.ClaudeNotes, usage.FailTimeout}} {
		if e := d.Claude[w.use][usage.ModelUnknown]; e == nil || e.Calls != 1 || e.Failures[w.kind] != 1 {
			t.Errorf("%s: %+v", w.use, e)
		}
	}
	if e := d.Claude[usage.ClaudeChat][usage.ModelUnknown]; e == nil || e.Cancelled != 1 || len(e.Failures) != 0 {
		t.Errorf("chat %+v", e)
	}
	if e := d.Claude[usage.ClaudeFallbackAnswer]["claude-opus-4-5-20251101"]; e == nil || e.Calls != 1 {
		t.Errorf("fallback answer %+v", d.Claude[usage.ClaudeFallbackAnswer])
	}
	if e := d.Claude[usage.ClaudeFallback][usage.ModelUnknown]; e.WaitSec != 90 {
		t.Errorf("fallback %+v", e)
	}
}

func TestUsageAPI(t *testing.T) {
	st, _, _ := usageTest(t)
	st.Read("whisper-large", useMeeting, time.Minute, 2*time.Minute)
	e := newEnv(t, nil)
	w := e.req("GET", "/api/usage?days=7&by=day", local, testKey, "")
	var rep usage.Report
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rep) != nil || rep.By != usage.ByDay || len(rep.Periods) != 1 ||
		rep.Derived.Speech["whisper-large"].ComputePerSound != 2 {
		t.Fatalf("local: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/usage", local, testKey, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"by":"total"`) {
		t.Fatalf("defaults: %d %s", w.Code, w.Body)
	}
	for _, q := range []string{"days=0", "days=401", "days=x", "by=month"} {
		if w := e.req("GET", "/api/usage?"+q, local, testKey, ""); w.Code != 400 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
	// the owner's session only, on this PC
	if w := e.req("GET", "/api/usage", local, "", ""); w.Code != 401 {
		t.Errorf("no session: %d", w.Code)
	}
	if w := e.req("GET", "/api/usage", tsPeer, testKey, ""); w.Code != 403 {
		t.Errorf("a paired device: %d", w.Code)
	}
	// Orbit's MCP: the token of its connection
	if w := e.xreq("GET", "/api/x/v1/usage", "", ""); w.Code != 401 {
		t.Errorf("no token: %d", w.Code)
	}
	tok := connectAgent(t, e)
	if w := e.xreq("GET", "/api/x/v1/usage?days=30&by=week", tok, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"by":"week"`) {
		t.Fatalf("MCP: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("GET", "/api/x/v1/usage", tok, "", "Origin", "https://evil.example"); w.Code != 403 {
		t.Errorf("from a web page: %d", w.Code)
	}
}

// An agent machine (PROTOCOL 46) never gets the counts: they stay on this PC.
func TestUsageNotForAgentMachines(t *testing.T) {
	usageTest(t)
	e, _ := raEnv(t)
	tok, _ := raPaired(t, e, true, true)
	if w := e.req("GET", "/api/x/v1/usage", raRemote, tok, ""); w.Code != 403 {
		t.Fatalf("agent machine: %d %s", w.Code, w.Body)
	}
}

// Words said, typed or answered never reach the file: run them through every counting point and look.
func TestUsageFileHasNoWords(t *testing.T) {
	st, c, p := usageTest(t)
	secret := "Priyanka quarterly roadmap"
	r := speechCounted(&timedReader{c: c, took: time.Second}, secret, secret)
	r.Transcribe(make([]float32, voice.Rate))
	usageNow.Load().TooSlow(secret, secret)
	usageLoad(secret, func() (int, error) { return 0, nil })
	meetCount(&meetRun{start: c.now(), call: secret, model: secret}, 3)
	catchCount(&catchJob{model: secret, dir: secret}, 1, 1)
	speechCtx(catchCtx(&catchJob{model: secret}), &timedReader{c: c}).Transcribe(nil)
	typedCount(secret)
	dictCount(&dictRun{said: secret, n: voice.Rate}, true)
	conv := &usageConv{c: c, res: claudecode.ResultInfo{IsError: true, Text: secret,
		Spend: claudecode.Spend{Known: true, Models: map[string]claudecode.ModelSpend{secret: {Out: 1}}}}}
	claudeCount{conv, secret}.Ask(context.Background(), secret, nil)
	claudeCount{conv, claudeUse(&claudeRun{q: secret, voice: true})}.Ask(context.Background(), secret, nil)
	st.Save()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range strings.Fields(strings.ToLower(secret)) {
		if strings.Contains(strings.ToLower(string(b)), w) {
			t.Fatalf("%q in %s", w, b)
		}
	}
	if !strings.Contains(string(b), `"other"`) || !strings.Contains(string(b), `"chars":26`) {
		t.Fatalf("counted %s", b)
	}
}

// The counting points as the voice code runs them: the listener's commands with the chosen model (one reading too
// slow), Ask Claude, a meeting read by that model, its end.
func TestUsageAtTheCountingPoints(t *testing.T) {
	st, _, _ := usageTest(t)
	usageClock = time.Now // the voice code runs on the real clock
	me := newMeetEnv(t, map[int]string{1: "Orbit, volume up", 2: "Orbit, ask Claude what's two plus to"})
	me.heavy.own = &fakeVoiceEngine{texts: map[int]string{1: "Orbit, volume down.", 2: "Orbit, ask Claude: what's two plus two?"}}
	me.set(func() { me.heavyThere = true })
	me.cfg.Update(func(c *config.Config) error { c.Voice.Model = config.SpeechHeavy; return nil })
	if h, _ := me.v.heavyAcquire("heavy"); h == nil {
		t.Fatal("not loaded")
	}
	defer me.v.heavyRelease()
	var pcm []byte
	for _, u := range []struct {
		id   int
		secs float64
	}{{0, 1}, {1, 1}, {0, 1}, {2, 2.5}, {0, 2}} {
		pcm = append(pcm, fakePCM(u.id, u.secs)...)
	}
	me.micFeed(t, pcm, func() bool { return len(me.v.status().Recent) >= 2 && !me.v.claudeBusy() })
	heavyWait = func(string) time.Duration { return 30 * time.Millisecond }
	me.set(func() { me.heavy.delay = 400 * time.Millisecond })
	me.micFeed(t, append(fakePCM(1, 1), fakePCM(0, 1)...), func() bool { return len(me.v.status().Recent) >= 3 })
	meetWait(t, "the slow reading's end", func() bool {
		sp := today(st).Speech["heavy"]
		return sp != nil && sp.Uses[useCommands] != nil && sp.Uses[useCommands].Readings >= 3
	})
	me.set(func() { me.heavy.delay = 0; me.sound = playPaced(pcm48(1, 1.2)) })
	me.v.meetStart()
	meetWait(t, "the PC's sound read", func() bool { return len(me.lines()) > 0 })
	me.v.meetStop("")

	d := today(st)
	h := d.Speech["heavy"]
	if h == nil || h.Loads != 1 || h.Uses[useCommands].TooSlow != 1 || h.Uses[useCommands].SoundSec <= 0 || h.Uses[useMeeting].Readings < 1 {
		t.Fatalf("heavy %+v %+v", h, h.Uses)
	}
	if l := d.Speech["light"]; l == nil || l.Loads != 1 || l.Uses[useCommands].Readings < 3 {
		t.Fatalf("light %+v", l)
	}
	if m := d.Meetings; m.Count != 1 || m.ByHand != 1 || m.ListenedSec <= 0 {
		t.Fatalf("meetings %+v", m)
	}
	if c := d.Claude[usage.ClaudeAsk][usage.ModelUnknown]; c == nil || c.Calls != 1 || c.Reported != 0 || len(c.Failures) != 0 {
		t.Fatalf("claude %+v", d.Claude[usage.ClaudeAsk][usage.ModelUnknown])
	}
}

// A dictation as Dictation runs it: counted with its sound, and the characters typed.
func TestUsageDictationCountingPoint(t *testing.T) {
	st, _, _ := usageTest(t)
	usageClock = time.Now
	r := newDictRig(t)
	r.key(dictHold, platform.DictDown)
	r.opened()
	r.speak(0, 0.3)
	r.speak(1, 1.5)
	r.speak(0, 0.2)
	r.after(2 * time.Second)
	r.key(dictHold, platform.DictUp)
	r.done()
	if got := r.text(); got != "Hello world. " {
		t.Fatalf("typed %q", got)
	}
	d := today(st)
	if n := d.Dictation; n.Count != 1 || n.SpokenSec < 1.9 || n.Chars != len("Hello world. ") {
		t.Fatalf("dictation %+v", n)
	}
	if l := d.Speech["light"]; l == nil || l.Uses[useDictation] == nil || l.Uses[useDictation].Readings < 1 {
		t.Fatalf("light %+v", d.Speech)
	}
}
