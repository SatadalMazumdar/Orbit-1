// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/speak"
	"orbit/internal/voice"
)

// An answer is read aloud as clean sentences; the card stays and "Listening…" (the follow-up window) only starts
// once the voice is done, then the usual stay applies.
func TestVoiceClaudeSpeak(t *testing.T) {
	ce := newClaudeEnv(t)
	claudeFollowFor, answerMin, answerMax = 300*time.Millisecond, 400*time.Millisecond, 400*time.Millisecond
	ce.speech.hold = true
	ce.say = answers("See [the forecast](https://example.com/paris) for **Paris**. It's at https://weather.example.com/today too. Done.")
	ce.v.claudeAsk("what's the weather")
	claudeWait(t, "the answer", func() bool { c, _ := ce.card(claudeCardID); return c.Text != "" && !c.Tail })
	if got := ce.speech.spoken(); !slices.Equal(got, []string{"See the forecast for Paris.", "It's at a link too.", "Done."}) {
		t.Fatalf("read %q", got)
	}
	time.Sleep(claudeFollowFor + answerMax + 100*time.Millisecond)
	c, ok := ce.card(claudeCardID)
	if !ok || c.Note != "" || c.Accent != "" || ce.v.claudeFollowing() || !ce.v.talkPlaying() {
		t.Fatalf("while read: card %+v (%v), following %v", c, ok, ce.v.claudeFollowing())
	}
	ce.speech.done()
	claudeWait(t, "the window", func() bool { c, _ := ce.card(claudeCardID); return c.Note == "Listening…" })
	if !ce.v.claudeFollowing() || ce.v.talkPlaying() {
		t.Fatal("not following after the voice")
	}
	claudeWait(t, "the card to go", func() bool { _, ok := ce.card(claudeCardID); return !ok })

	// nothing read: the window opens with the answer, as before
	ce.speech.hold = false
	ce.askSync("again")
	if c, _ := ce.card(claudeCardID); c.Note != "Listening…" {
		t.Fatalf("not listening at once: %+v", c)
	}
}

// The voice stops when the answer is stopped ("Orbit, stop", Close), replaced by a new question or fails; nothing is
// read while reading aloud is off or Orbit is paused.
func TestVoiceClaudeSpeakStops(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.speech.hold = true
	ce.say = answers("One. Two. Three.")
	ask := func(q string) {
		t.Helper()
		ce.speech.done()
		n := len(ce.speech.spoken())
		ce.v.claudeAsk(q)
		claudeWait(t, "the voice", func() bool { return len(ce.speech.spoken()) > n && ce.v.talkPlaying() })
	}
	ask("first")
	stops := ce.speech.stopped()
	ce.v.said(voiceStopSaid(ce))
	if ce.speech.stopped() <= stops || ce.v.talkPlaying() {
		t.Fatal("Orbit, stop didn't stop the voice")
	}
	time.Sleep(50 * time.Millisecond)
	if _, ok := ce.card(claudeCardID); ok {
		t.Fatal("the card came back after the voice stopped")
	}

	ask("second")
	claudeWait(t, "the card", func() bool { c, _ := ce.card(claudeCardID); return !c.Tail && c.Text != "" })
	stops = ce.speech.stopped()
	ce.srv.cardClicked(claudeCardID, "close")
	if ce.speech.stopped() <= stops {
		t.Fatal("Close didn't stop the voice")
	}

	ask("third")
	stops = ce.speech.stopped()
	ce.v.claudeAsk("fourth")
	if ce.speech.stopped() <= stops {
		t.Fatal("a new question didn't stop the voice")
	}
	claudeWait(t, "its answer", func() bool { c, _ := ce.card(claudeCardID); return !c.Tail && c.Text == "One. Two. Three." })

	ce.setSay(func(string) ([]claudecode.Line, claudecode.ResultInfo, error) {
		return []claudecode.Line{{Kind: claudecode.Message}, {Kind: claudecode.Text, Text: "Let me check. "}, {Kind: claudecode.Tool, Tool: "WebSearch"}},
			claudecode.ResultInfo{}, errors.New("no output for 60 s")
	})
	ce.speech.done()
	stops = ce.speech.stopped()
	ce.v.claudeAsk("fifth")
	claudeWait(t, "the failure", func() bool { c, _ := ce.card(voiceCardID); return c.Accent == "bad" })
	if got := ce.speech.spoken(); got[len(got)-1] != "Let me check." || ce.v.talkPlaying() || ce.speech.stopped() < stops+2 {
		t.Fatalf("a failed answer's preamble: read %q, still playing %v", got, ce.v.talkPlaying())
	}

	// reading aloud off, or Orbit paused: nothing is read
	ce.setSay(answers("Quiet."))
	ce.speech.done()
	n := len(ce.speech.spoken())
	off := false
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Speak = &off; return nil })
	ce.v.claudeAsk("sixth")
	claudeWait(t, "the answer", func() bool { c, _ := ce.card(claudeCardID); return c.Text == "Quiet." && c.Note == "Listening…" })
	until := time.Now().Add(time.Hour)
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Speak = nil; c.Privacy.PausedUntil = &until; return nil })
	ce.v.claudeHide()
	ce.askSync("seventh")
	if got := ce.speech.spoken(); len(got) != n {
		t.Fatalf("read while off or paused: %q", got[n:])
	}
}

func voiceStopSaid(ce *claudeEnv) voice.Said {
	return voice.Said{Heard: "Orbit stop", Commands: []voice.Spoken{{Rest: "stop", Rank: voice.Rank("stop", ce.srv.voiceTargets())}}}
}

// askSync asks q and waits for its answer's goroutine to end (before the test's cleanup puts the timings back).
func (ce *claudeEnv) askSync(q string) {
	ce.v.claudeAsk(q)
	ce.v.claude.mu.Lock()
	r := ce.v.claude.run
	ce.v.claude.mu.Unlock()
	if r != nil {
		<-r.done
	} else {
		time.Sleep(50 * time.Millisecond)
	}
}

// setSay makes every conversation answer with say from now on.
func (ce *claudeEnv) setSay(say func(q string) ([]claudecode.Line, claudecode.ResultInfo, error)) {
	ce.mu.Lock()
	ce.say = say
	convs := slices.Clone(ce.convs)
	ce.mu.Unlock()
	for _, f := range convs {
		f.mu.Lock()
		f.say = say
		f.mu.Unlock()
	}
}

// A long answer is read up to about talkMax characters, at a sentence, then says the rest is on the screen; the
// chosen voice and speed are used, and a voice that's gone falls back to the default one.
func TestVoiceClaudeSpeakLong(t *testing.T) {
	ce := newClaudeEnv(t)
	long := strings.Repeat("This sentence is about fifty characters long, yes. ", 30)
	ce.say = answers(long)
	ce.cfg.Update(func(c *config.Config) error {
		c.Voice.Claude.SpeakVoice, c.Voice.Claude.SpeakRate = "david", 3
		return nil
	})
	ce.askSync("a long one")
	got := ce.speech.spoken()
	if len(got) < 2 || got[len(got)-1] != talkRest {
		t.Fatalf("read %q", got)
	}
	n := 0
	for _, s := range got[:len(got)-1] {
		n += len(s)
		if s != "This sentence is about fifty characters long, yes." {
			t.Fatalf("read %q", s)
		}
	}
	if n > talkMax || n < talkMax-60 {
		t.Fatalf("read %d characters", n)
	}
	if ce.speech.voice != "david" || ce.speech.rate != 3 {
		t.Fatalf("voice %q rate %d", ce.speech.voice, ce.speech.rate)
	}
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.SpeakVoice = "gone"; return nil })
	ce.askSync("again")
	if ce.speech.voice != "" {
		t.Fatalf("voice %q", ce.speech.voice)
	}
	// one sentence longer than talkMax: cut at a word
	if c := talkCut(strings.Repeat("word ", 200), talkMax); len(c) > talkMax+1 || !strings.HasSuffix(c, "word.") {
		t.Fatalf("cut %q", c)
	}
}

func TestTalkText(t *testing.T) {
	for in, want := range map[string]string{
		"It's on [the BBC](https://bbc.co.uk/weather).": "It's on the BBC.",
		"See https://example.com/a?b=c for more.":       "See a link for more.",
		"Try www.example.com.":                          "Try a link",
		"Use snake_case and *stars* | pipes ~here~.":    "Use snake case and stars pipes here .",
		"<voice required=\"Gender=Female\">Hi</voice>":  "<voice required=\"Gender=Female\">Hi</voice>",
		"https://example.com":                           "a link",
	} {
		if got := talkText(in); got != want {
			t.Errorf("talkText(%q) = %q, want %q", in, got, want)
		}
	}
}

// Settings: the switch, voice and speed, checked against the installed voices; Test reads a sentence.
func TestVoiceClaudeSpeakAPI(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.cfg.Update(func(c *config.Config) error {
		c.Voice.Enabled, c.Voice.Claude.Enabled = voice.Supported(), voice.Supported()
		return nil
	})
	w := ce.req("GET", "/api/voice", local, testKey, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"speak":true,"speakVoice":"","speakRate":0,"voices":[{"id":"zira","name":"Microsoft Zira Desktop","lang":"en-US"}`) {
		t.Fatalf("GET: %d %s", w.Code, w.Body)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"speakVoice":"nobody"}}`); w.Code != 400 {
		t.Fatalf("an unknown voice: %d", w.Code)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"speakRate":9}}`); w.Code != 400 {
		t.Fatalf("a speed out of range: %d", w.Code)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"speak":false,"speakVoice":"zira","speakRate":-2}}`); w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	c := ce.cfg.Get().Voice.Claude
	if c.SpeakOn() || c.SpeakVoice != "zira" || c.SpeakRate != -2 {
		t.Fatalf("saved %+v", c)
	}
	if w := ce.req("POST", "/api/voice/claude/say", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("remote say: %d", w.Code)
	}
	if w := ce.req("POST", "/api/voice/claude/say", local, testKey, ""); w.Code != 200 {
		t.Fatalf("say: %d %s", w.Code, w.Body)
	}
	if got := ce.speech.spoken(); !slices.Equal(got, []string{talkTest}) || ce.speech.voice != "zira" || ce.speech.rate != -2 {
		t.Fatalf("test read %q with %q at %d", got, ce.speech.voice, ce.speech.rate)
	}
}

// The listener: what the microphone captured while Orbit spoke is marked so, as it was captured; a follow-up said
// over the voice is dropped, the same said after it is asked.
func TestVoiceClaudeListenEcho(t *testing.T) {
	ce := newClaudeEnv(t)
	oldCap := audioCapture
	t.Cleanup(func() { audioCapture = oldCap })
	ce.speech.hold = true
	ce.speech.Say("Something long.")
	ce.v.talkEngine(false) // the engine is running and speaking
	ce.v.claude.mu.Lock()
	ce.v.claude.follow = time.Now().Add(time.Hour) // the follow-up window is open
	ce.v.claude.mu.Unlock()
	eng := &fakeVoiceEngine{texts: map[int]string{1: "And what about tomorrow?"}}
	fed := make(chan struct{})
	feed := func(on func([]byte), parts ...[]byte) {
		for _, pcm := range parts {
			for i := 0; i < len(pcm); i += 320 {
				on(slices.Clone(pcm[i:min(i+320, len(pcm))]))
				if i%640 == 0 {
					time.Sleep(time.Millisecond)
				}
			}
		}
	}
	audioCapture = func(id string, on func([]byte)) (audio.Stream, error) {
		st := &fakeMic{done: make(chan struct{})}
		go func() {
			defer close(fed)
			feed(on, fakePCM(0, 0.5), fakePCM(1, 1.5), fakePCM(0, 1.5)) // over the voice
			time.Sleep(200 * time.Millisecond)                          // the listener has it all
			ce.speech.done()
			feed(on, fakePCM(0, 1), fakePCM(1, 1.5), fakePCM(0, 1.5))
		}()
		return st, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); ce.v.listenOnce(ctx, eng) }()
	<-fed
	claudeWait(t, "the question", func() bool { f := ce.conv(0); return f != nil && len(f.questions()) > 0 })
	claudeWait(t, "its answer, read", func() bool { ce.speech.done(); c, _ := ce.card(claudeCardID); return c.Note == "Listening…" })
	time.Sleep(20 * time.Millisecond) // its goroutine ends
	cancel()
	<-done
	if q := ce.conv(0).questions(); !slices.Equal(q, []string{"And what about tomorrow?"}) {
		t.Fatalf("asked %q", q)
	}
}

// natEnv is a claudeEnv whose natural voice is a fake: installed or not, loading or failing.
type natEnv struct {
	*claudeEnv
	nat       *fakeSpeech
	installed bool
	loadErr   error
	loads     int
}

func newNatEnv(t *testing.T) *natEnv {
	ne := &natEnv{claudeEnv: newClaudeEnv(t)}
	speakNatural = func() (speak.Engine, error) {
		ne.mu.Lock()
		defer ne.mu.Unlock()
		ne.loads++
		if ne.loadErr != nil {
			return nil, ne.loadErr
		}
		ne.nat = newFakeSpeech()
		ne.nat.list = speak.NaturalVoices
		return ne.nat, nil
	}
	naturalInstalled = func() bool { ne.mu.Lock(); defer ne.mu.Unlock(); return ne.installed }
	return ne
}

func (ne *natEnv) natural() (*fakeSpeech, int) {
	ne.mu.Lock()
	defer ne.mu.Unlock()
	return ne.nat, ne.loads
}

// The natural voice reads answers when it's chosen and installed, with its own voice and the shared speed; it's
// loaded when asking starts and freed when the conversation ends; when it can't be loaded (or isn't installed) the
// Windows voice reads instead, without trying again on every sentence; switching back closes it.
func TestVoiceNatural(t *testing.T) {
	ne := newNatEnv(t)
	ne.installed = true
	ne.say = answers("Version 4.9.2 costs $12.50. Done.")
	ne.cfg.Update(func(c *config.Config) error {
		c.Voice.Claude.SpeakEngine, c.Voice.Claude.NaturalVoice, c.Voice.Claude.SpeakRate = config.SpeakNatural, "M2", 3
		return nil
	})
	ne.v.claudeWarm() // "ask Claude" heard: it's loaded while the question is said
	claudeWait(t, "the voice to load", func() bool { nat, n := ne.natural(); return nat != nil && n == 1 })
	ne.askSync("what's new")
	nat, loads := ne.natural()
	if got := nat.spoken(); !slices.Equal(got, []string{"Version 4 point 9 point 2 costs 12 dollars 50 cents.", "Done."}) || loads != 1 {
		t.Fatalf("natural read %q (loaded %d times)", got, loads)
	}
	if nat.voice != "M2" || nat.rate != 3 || len(ne.speech.spoken()) != 0 {
		t.Fatalf("voice %q rate %d; the Windows voice read %q", nat.voice, nat.rate, ne.speech.spoken())
	}
	// the conversation ends: the voice's memory goes, the next question loads it again
	claudeIdle = 20 * time.Millisecond
	ne.v.claudeIdleFrom()
	claudeWait(t, "the idle end", func() bool { nat.mu.Lock(); defer nat.mu.Unlock(); return nat.closed })
	claudeIdle = time.Hour
	ne.askSync("again")
	if nat2, loads := ne.natural(); loads != 2 || len(nat2.spoken()) != 2 {
		t.Fatalf("after the idle end: loaded %d times, read %q", loads, nat2.spoken())
	}
	// it fails to load: the Windows voice reads, and it isn't tried again for every sentence
	ne.v.talkClose()
	ne.mu.Lock()
	ne.loadErr = errors.New("no DLL")
	ne.mu.Unlock()
	ne.setSay(answers("One. Two. Three."))
	ne.askSync("third")
	if _, loads := ne.natural(); loads != 3 || !slices.Equal(ne.speech.spoken(), []string{"One.", "Two.", "Three."}) {
		t.Fatalf("fallback: loaded %d times, Windows read %q", loads, ne.speech.spoken())
	}
	ne.v.talk.mu.Lock()
	why := ne.v.talk.natWhy
	ne.v.talk.mu.Unlock()
	if why != "no DLL" {
		t.Fatalf("why: %q", why)
	}
	// Test tries it again, and says why it can't use it
	if w := ne.req("POST", "/api/voice/claude/say", local, testKey, ""); w.Code != 500 || !strings.Contains(w.Body.String(), "natural voice: no DLL") {
		t.Fatalf("test while failing: %d %s", w.Code, w.Body)
	}
	if _, loads := ne.natural(); loads != 4 {
		t.Fatalf("Test didn't try again: loaded %d times", loads)
	}
	// not installed (removed meanwhile): the Windows voice reads
	ne.v.talkClose()
	ne.mu.Lock()
	ne.loadErr, ne.installed = nil, false
	ne.mu.Unlock()
	n := len(ne.speech.spoken())
	ne.askSync("fourth")
	if _, loads := ne.natural(); loads != 4 || len(ne.speech.spoken()) != n+3 {
		t.Fatalf("not installed: loaded %d times, Windows read %q", loads, ne.speech.spoken()[n:])
	}
	// installed again: Test uses it at once; switching to the Windows voice closes it
	ne.mu.Lock()
	ne.installed = true
	ne.mu.Unlock()
	if w := ne.req("POST", "/api/voice/claude/say", local, testKey, ""); w.Code != 200 {
		t.Fatalf("test: %d %s", w.Code, w.Body)
	}
	nat, _ = ne.natural()
	if got := nat.spoken(); !slices.Equal(got, []string{talkTest}) || nat.voice != "M2" {
		t.Fatalf("test read %q with %q", got, nat.voice)
	}
	ne.cfg.Update(func(c *config.Config) error { c.Voice.Claude.SpeakEngine = config.SpeakWindows; return nil })
	n = len(ne.speech.spoken())
	ne.askSync("fifth")
	claudeWait(t, "the natural voice to close", func() bool { nat.mu.Lock(); defer nat.mu.Unlock(); return nat.closed })
	if len(ne.speech.spoken()) != n+3 || len(nat.spoken()) != 1 {
		t.Fatalf("switched back: Windows read %q, natural %q", ne.speech.spoken()[n:], nat.spoken())
	}
}

// Settings: the engine and the natural voice are checked; choosing the natural voice needs it installed; GET has
// its state; install and remove are local only, and removing it puts the Windows voice back.
func TestVoiceNaturalAPI(t *testing.T) {
	ne := newNatEnv(t)
	ne.cfg.Update(func(c *config.Config) error {
		c.Voice.Enabled, c.Voice.Claude.Enabled = voice.Supported(), voice.Supported()
		return nil
	})
	w := ne.req("GET", "/api/voice", local, testKey, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"speakEngine":"windows","natural":{"installed":false,"installing":false,"downloadBytes":`+strconv.FormatInt(voice.NaturalDownloadSize(t.TempDir()), 10)+`,"voices":[{"id":"F1","name":"Female 1","lang":"en"}`) ||
		!strings.Contains(w.Body.String(), `"naturalVoice":"F1"`) {
		t.Fatalf("GET: %d %s", w.Code, w.Body)
	}
	for body, want := range map[string]string{
		`{"claude":{"speakEngine":"sapi"}}`:    "either windows or natural",
		`{"claude":{"speakEngine":"natural"}}`: "install the natural voice first",
		`{"claude":{"naturalVoice":"F9"}}`:     "isn't one of the natural voices",
	} {
		if w := ne.req("PUT", "/api/voice", local, testKey, body); w.Code != 400 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	// install: local only; Windows only; progress while it runs
	if w := ne.req("POST", "/api/voice/natural/install", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("remote install: %d", w.Code)
	}
	naturalSupported = func() bool { return false }
	if w := ne.req("POST", "/api/voice/natural/install", local, testKey, ""); w.Code != 400 {
		t.Fatalf("install without Windows: %d", w.Code)
	}
	naturalSupported = func() bool { return true }
	step, fail := make(chan struct{}), errors.New("server answered 404")
	voiceNaturalInstall = func(ctx context.Context, dir string, c *http.Client, progress func(done, total int64)) error {
		progress(50, 100)
		<-step
		if fail != nil {
			return fail
		}
		ne.mu.Lock()
		ne.installed = true
		ne.mu.Unlock()
		return nil
	}
	if w := ne.req("POST", "/api/voice/natural/install", local, testKey, ""); w.Code != 202 {
		t.Fatalf("install: %d", w.Code)
	}
	claudeWait(t, "progress", func() bool { nv := ne.v.naturalView(); return nv.Installing && nv.Progress == 0.5 })
	if w := ne.req("DELETE", "/api/voice/natural/install", local, testKey, ""); w.Code != 409 {
		t.Fatalf("remove while installing: %d", w.Code)
	}
	step <- struct{}{}
	claudeWait(t, "the failure", func() bool { nv := ne.v.naturalView(); return !nv.Installing && strings.Contains(nv.Error, "404") })
	fail = nil
	ne.req("POST", "/api/voice/natural/install", local, testKey, "")
	step <- struct{}{}
	claudeWait(t, "installed", func() bool { nv := ne.v.naturalView(); return nv.Installed && nv.Error == "" })
	// now it can be chosen
	if w := ne.req("PUT", "/api/voice", local, testKey, `{"claude":{"speakEngine":"natural","naturalVoice":"F3","speakRate":-1}}`); w.Code != 200 ||
		!strings.Contains(w.Body.String(), `"speakEngine":"natural"`) || !strings.Contains(w.Body.String(), `"naturalVoice":"F3"`) {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	if c := ne.cfg.Get().Voice.Claude; !c.Natural() || c.NaturalVoice != "F3" || c.SpeakRate != -1 {
		t.Fatalf("saved %+v", c)
	}
	// remove: the Windows voice reads from then on, and the loaded voice is let go first
	ne.v.talkEngine(true)
	nat, _ := ne.natural()
	if w := ne.req("DELETE", "/api/voice/natural/install", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("remote remove: %d", w.Code)
	}
	if w := ne.req("DELETE", "/api/voice/natural/install", local, testKey, ""); w.Code != 200 {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	nat.mu.Lock()
	closed := nat.closed
	nat.mu.Unlock()
	if c := ne.cfg.Get().Voice.Claude; c.Natural() || !closed {
		t.Fatalf("after remove: %+v, closed %v", c, closed)
	}
}

// Without Windows, asking Claude can't be turned on, but its other settings can still be saved.
func TestVoiceClaudePutElsewhere(t *testing.T) {
	if voice.Supported() {
		t.Skip("Windows")
	}
	ce := newClaudeEnv(t)
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil }) // asking Claude stays on
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"speakRate":2}}`); w.Code != 200 {
		t.Fatalf("another field: %d %s", w.Code, w.Body)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"enabled":true}}`); w.Code != 400 || !strings.Contains(w.Body.String(), "needs Windows") {
		t.Fatalf("turning it on: %d %s", w.Code, w.Body)
	}
}

// "Orbit, stop" heard over the voice (voice.Session.Stop) cancels the answer and the voice at once; with nothing of
// Claude's going on it does nothing (and the stretch is left to the listener).
func TestVoiceClaudeStopHeard(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.speech.hold = true
	ce.say = answers("One. Two. Three.")
	ce.v.claudeAsk("count")
	claudeWait(t, "the voice", func() bool { return ce.v.talkPlaying() })
	stops := ce.speech.stopped()
	if !ce.v.claudeStopHeard() || ce.speech.stopped() <= stops || ce.v.talkPlaying() {
		t.Fatal("didn't stop the voice")
	}
	if c, _ := ce.card(voiceCardID); c.Text != "Stopped" {
		t.Fatalf("pill %+v", c)
	}
	claudeWait(t, "the card to go", func() bool { _, ok := ce.card(claudeCardID); return !ok })
	if ce.v.claudeStopHeard() {
		t.Fatal("stopped with nothing going on")
	}
}
