// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// Voice listening on demand (PROTOCOL 49.22), with the launcher shortcut's rig: the speech model, the microphone and
// Claude Code faked.

// demandRig is keyRig with voice commands and Ask Claude on, listening On demand, answers not read aloud.
func demandRig(t *testing.T) *keyRig {
	r := newKeyRig(t)
	off := false
	r.e.cfg.Update(func(c *config.Config) error {
		c.Voice.Enabled, c.Voice.Listen = true, config.ListenDemand
		c.Voice.Claude.Enabled, c.Voice.Claude.Speak = true, &off
		c.Voice.Launcher, c.Voice.Fallback.On = config.LauncherSearch, false
		return nil
	})
	t.Cleanup(func() { // before the rig's fakes go back: nothing listens or answers any more
		r.v.keyStop()
		r.v.claudeShutdown()
		r.v.claude.answers.Wait()
	})
	return r
}

// micOpen: a microphone is open now.
func (r *keyRig) micOpen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mic != nil
}

// questions are the questions Claude's conversation was asked (not the quick calls).
func (r *keyRig) questions() int {
	r.cmu.Lock()
	defer r.cmu.Unlock()
	n := 0
	for _, q := range r.asked {
		if strings.Contains(strings.ToLower(q), "capital of australia") {
			n++
		}
	}
	return n
}

// On demand nothing listens for "Orbit": the microphone isn't opened and the island has no "Listening for Orbit".
// Switching to Live starts the listener, back to On demand lets the microphone go; a meeting starts it On demand too.
func TestListenDemandManage(t *testing.T) {
	r := demandRig(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); r.v.manage(ctx) }()
	defer func() { cancel(); <-done }()
	time.Sleep(50 * time.Millisecond)
	if r.micOpen() || r.v.status().Listening || r.v.voiceListens() {
		t.Fatal("listening On demand")
	}
	set := func(mode string) {
		r.e.cfg.Update(func(c *config.Config) error { c.Voice.Listen = mode; return nil })
		voicePoke(r.v.changed)
	}
	set(config.ListenLive)
	r.opened()
	claudeWait(t, "the listener", func() bool { return r.v.status().Listening && r.v.voiceListens() })
	set(config.ListenDemand)
	claudeWait(t, "the microphone to be let go", func() bool { return !r.micOpen() && !r.v.status().Listening })

	// a meeting needs the microphone: the listener runs while it's on
	r.v.meet.mu.Lock()
	r.v.meet.run = &meetRun{}
	r.v.meet.mu.Unlock()
	voicePoke(r.v.changed)
	r.opened()
	claudeWait(t, "the meeting's listener", func() bool { return r.v.status().Listening })
	r.v.meet.mu.Lock()
	r.v.meet.run = nil
	r.v.meet.mu.Unlock()
	voicePoke(r.v.changed)
	claudeWait(t, "the microphone to be let go after it", func() bool { return !r.micOpen() && !r.v.status().Listening })
}

// The Ask Claude shortcut On demand opens the microphone for one question, asks it, and lets the microphone go; the
// answer's follow-up window opens it again for a question without a press. A press while it waits takes it back; a
// shortcut pressed in the follow-up window gets the microphone.
func TestListenDemandAskKey(t *testing.T) {
	r := demandRig(t)
	if err := r.e.srv.claudeKey(platform.HotkeyClaude); err != nil {
		t.Fatal(err)
	}
	run := r.run()
	if run.kind != keyForAsk {
		t.Fatalf("kind %d", run.kind)
	}
	r.opened()
	if c := r.cardOf(voiceCardID); c == nil || c.Text != keyHeard {
		t.Fatalf("listening card %+v", c)
	}
	r.speak(saidCanb, 1.2)
	r.speak(0, 1)
	r.over(run)
	claudeWait(t, "the question", func() bool { return r.questions() == 1 })
	if r.hides() != 0 || len(r.calls()) != 0 {
		t.Fatalf("hidden %d, ran %v", r.hides(), r.calls())
	}
	// the answer's follow-up window: the microphone again, no press
	claudeWait(t, "the follow-up", func() bool {
		r.v.key.mu.Lock()
		defer r.v.key.mu.Unlock()
		return r.v.key.run != nil && r.v.key.run.kind == keyForFollow
	})
	follow := r.run()
	r.opened()
	r.speak(saidCanb, 1.2)
	r.speak(0, 1)
	r.over(follow)
	claudeWait(t, "the follow-up question", func() bool { return r.questions() == 2 })

	// in the next window the launcher's shortcut takes the microphone over
	claudeWait(t, "the next follow-up", func() bool {
		r.v.key.mu.Lock()
		defer r.v.key.mu.Unlock()
		return r.v.key.run != nil && r.v.key.run.kind == keyForFollow && r.v.key.run != follow
	})
	follow = r.run()
	r.opened()
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Launcher = config.LauncherVoice; return nil })
	if r.press() {
		t.Fatal("the launcher's press was taken as a stop")
	}
	r.over(follow)
	if run := r.run(); run.kind != keyForLauncher {
		t.Fatalf("kind %d", run.kind)
	}
	r.opened()
	r.press() // ends it
	claudeWait(t, "the microphone to be let go", func() bool { return !r.micOpen() })

	// a press, then another: taken back, nothing asked, nothing left
	r.e.srv.claudeKey(platform.HotkeyClaude)
	run = r.run()
	r.opened()
	r.e.srv.claudeKey(platform.HotkeyClaude)
	r.over(run)
	if r.questions() != 2 {
		t.Fatal("asked again")
	}
	if c := r.cardOf(voiceCardID); c != nil {
		t.Fatalf("left on the island: %+v", c)
	}
	claudeWait(t, "the microphone to be let go", func() bool { return !r.micOpen() })
}

// A typed question's answer never opens the microphone On demand (no follow-up window by voice for it).
func TestListenDemandTypedNoMic(t *testing.T) {
	r := demandRig(t)
	if w := r.e.req("POST", "/api/voice/claude/chat", local, testKey, `{"q":"What's the capital of Australia?"}`); w.Code >= 300 {
		t.Fatalf("chat: %d %s", w.Code, w.Body)
	}
	claudeWait(t, "the answer", func() bool { return r.questions() == 1 && !r.v.claudeBusy() })
	time.Sleep(50 * time.Millisecond)
	r.v.key.mu.Lock()
	listening := r.v.key.run != nil
	r.v.key.mu.Unlock()
	if listening || r.micOpen() {
		t.Fatal("the microphone was opened for a typed question")
	}
}

// On demand the Ask Claude shortcut says why it can't listen; Live without the listener it says so as before.
func TestListenDemandAskRefused(t *testing.T) {
	r := demandRig(t)
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Enabled = false; return nil })
	if err := r.e.srv.claudeKey(platform.HotkeyClaude); err == nil || err.Error() != errClaudeKeyOff.Error() {
		t.Fatalf("Ask Claude off: %v", err)
	}
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Enabled = true; return nil })
	r.v.mu.Lock()
	r.v.training = 1
	r.v.mu.Unlock()
	if err := r.e.srv.claudeKey(platform.HotkeyClaude); err == nil || err.Error() != "Try again once voice training is done" {
		t.Fatalf("training: %v", err)
	}
	r.v.mu.Lock()
	r.v.training = 0
	r.v.mu.Unlock()
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Listen = config.ListenLive; return nil })
	if err := r.e.srv.claudeKey(platform.HotkeyClaude); err == nil || err.Error() != "Voice commands aren’t listening yet" {
		t.Fatalf("Live: %v", err)
	}
	r.v.key.mu.Lock()
	listening := r.v.key.run != nil
	r.v.key.mu.Unlock()
	if listening {
		t.Fatal("listening")
	}
}

// GET /api/voice says how voice listens; PUT changes it and refuses anything else.
func TestListenDemandAPI(t *testing.T) {
	r := demandRig(t)
	e := r.e
	e.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil }) // voice.Supported is the real one here
	get := func() string {
		w := e.req("GET", "/api/voice", local, testKey, "")
		var v struct {
			Listen string `json:"listen"`
		}
		json.Unmarshal(w.Body.Bytes(), &v)
		return v.Listen
	}
	if got := get(); got != "demand" {
		t.Fatalf("GET: %q", got)
	}
	for body, want := range map[string]int{`{"listen":"sometimes"}`: 400, `{"listen":""}`: 400, `{"listen":"live"}`: 200} {
		if w := e.req("PUT", "/api/voice", local, testKey, body); w.Code != want {
			t.Fatalf("PUT %s: %d %s", body, w.Code, w.Body)
		}
	}
	if c := e.cfg.Get().Voice; c.Listen != config.ListenLive || get() != "live" {
		t.Fatalf("saved %q", c.Listen)
	}
	if w := e.req("PUT", "/api/voice", local, testKey, `{"listen":"demand"}`); w.Code != 200 || e.cfg.Get().Voice.Live() {
		t.Fatalf("PUT demand: %d", w.Code)
	}
	if w := e.req("PUT", "/api/voice", tsPeer, testKey, `{"listen":"live"}`); w.Code != 403 {
		t.Fatalf("remote: %d", w.Code)
	}
}
