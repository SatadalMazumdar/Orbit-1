// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/config"
	"orbit/internal/platform"
)

// claudeKeyCard is what the voice pill says after a shortcut (meetCard), and whether in red.
func (ce *claudeEnv) claudeKeyCard(t *testing.T) (string, bool) {
	t.Helper()
	c, ok := ce.card(voiceCardID)
	if !ok {
		return "", false
	}
	return c.Text, c.Accent == "bad"
}

// The Ask Claude shortcut with the listener running (on fakes; no key is pressed): a press waits for a question,
// which then needs no "Orbit"; a press and another take the wait back.
func TestClaudeKeyAskListens(t *testing.T) {
	ce := newChatEnv(t)
	oldCap := audioCapture
	t.Cleanup(func() { audioCapture = oldCap })
	eng := &fakeVoiceEngine{texts: map[int]string{1: "What's two plus two?"}}
	ask := make(chan struct{})
	feed := func(on func([]byte), pcm []byte) {
		for i := 0; i < len(pcm); i += 320 {
			on(slices.Clone(pcm[i:min(i+320, len(pcm))]))
			if i%640 == 0 {
				time.Sleep(time.Millisecond)
			}
		}
	}
	audioCapture = func(id string, on func([]byte)) (audio.Stream, error) {
		st := &fakeMic{done: make(chan struct{})}
		go func() {
			feed(on, fakePCM(0, 0.5))
			<-ask
			feed(on, append(fakePCM(1, 2), fakePCM(0, 2)...))
		}()
		return st, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); ce.v.listenOnce(ctx, eng) }()
	defer func() { cancel(); <-done }()
	claudeWait(t, "the listener", func() bool { return ce.v.status().Listening })

	ce.srv.ClaudeHotkey(platform.HotkeyClaude)
	claudeWait(t, "the wait", ce.v.keys.waiting.Load)
	if c, ok := ce.card(voiceCardID); !ok || c.Accent != "live" || c.Text != "" {
		t.Fatalf("listening card %+v", c)
	}
	close(ask)
	claudeWait(t, "the question", func() bool { f := ce.conv(0); return f != nil && len(f.questions()) == 1 })
	if q := ce.conv(0).questions(); q[0] != "What's two plus two?" {
		t.Fatalf("asked %q", q)
	}
	ce.answered(t)
	claudeWait(t, "the wait to end", func() bool { return !ce.v.keys.waiting.Load() })

	// a press, then another: nothing waits any more
	ce.srv.ClaudeHotkey(platform.HotkeyClaude)
	claudeWait(t, "the second wait", ce.v.keys.waiting.Load)
	ce.srv.ClaudeHotkey(platform.HotkeyClaude)
	claudeWait(t, "the cancel", func() bool { return !ce.v.keys.waiting.Load() })
	if len(ce.conv(0).questions()) != 1 {
		t.Fatal("asked again")
	}
}

// The Ask Claude shortcut while an answer is written stops it; with nobody listening it says why, in red.
func TestClaudeKeyAskStopsAndRefuses(t *testing.T) {
	ce := newChatEnv(t)
	ce.step = make(chan struct{})
	ce.post("", `{"q":"hi"}`)
	claudeWait(t, "the answer to start", ce.v.claudeBusy)
	ce.srv.ClaudeHotkey(platform.HotkeyClaude)
	if ce.v.claudeBusy() {
		t.Fatal("still answering")
	}
	if text, bad := ce.claudeKeyCard(t); text != "Stopped" || bad {
		t.Fatalf("card %q bad %v", text, bad)
	}
	ce.answered(t)

	for _, c := range []struct {
		set  func(*config.Config)
		want string
	}{
		{func(*config.Config) {}, "Voice commands aren’t listening yet"},
		{func(c *config.Config) { c.Voice.Claude.Enabled = false }, "Turn on Ask Claude first"},
		{func(c *config.Config) { c.Voice.Enabled = false }, "Turn on voice commands first"},
	} {
		ce.cfg.Update(func(cf *config.Config) error { c.set(cf); return nil })
		if err := ce.srv.claudeKey(platform.HotkeyClaude); err == nil || err.Error() != c.want {
			t.Fatalf("got %v, want %q", err, c.want)
		}
		if text, bad := ce.claudeKeyCard(t); text != c.want || !bad {
			t.Fatalf("card %q bad %v", text, bad)
		}
	}
	if err := ce.srv.claudeKey("answer"); err != errClaudeKeyUnkn {
		t.Fatalf("an unknown action: %v", err)
	}
}

// The chat shortcut opens the chat as the island's Reply does; New conversation ends the running one; Continue in a
// terminal opens it, or says there's none yet.
func TestClaudeKeyChatNewTerminal(t *testing.T) {
	ce := newChatEnv(t)
	oldRun, oldFind := claudeTermRun, claudeTermFind
	t.Cleanup(func() { claudeTermRun, claudeTermFind = oldRun, oldFind })
	var ran [][]string
	claudeTermRun = func(name string, args []string, dir string) error {
		ran = append(ran, append([]string{name}, args...))
		return nil
	}
	claudeTermFind = func(string) string { return "" }

	ce.srv.ClaudeHotkey(platform.HotkeyClaudeChat)
	ce.srv.intent.mu.Lock()
	open := ce.srv.intent.open
	ce.srv.intent.mu.Unlock()
	if open != "sheet:claude" {
		t.Fatalf("intent %q", open)
	}

	if err := ce.srv.claudeKey(platform.HotkeyClaudeTerminal); err == nil || err.Error() != claudeKeyNoConv || len(ran) != 0 {
		t.Fatalf("no conversation: %v %q", err, ran)
	}
	if text, bad := ce.claudeKeyCard(t); text != claudeKeyNoConv || !bad {
		t.Fatalf("card %q", text)
	}
	ce.post("", `{"q":"hi"}`)
	ce.answered(t)
	ce.srv.ClaudeHotkey(platform.HotkeyClaudeTerminal)
	if len(ran) != 1 || !slices.Contains(ran[0], fakeID(0)) || !slices.Contains(ran[0], "--fork-session") {
		t.Fatalf("ran %q", ran)
	}
	if text, _ := ce.claudeKeyCard(t); text != claudeKeyTerminal {
		t.Fatalf("card %q", text)
	}

	ce.srv.ClaudeHotkey(platform.HotkeyClaudeNew)
	if cv := ce.chat(t); cv.Session != "" || len(cv.Turns) != 0 || len(cv.Past) != 1 || cv.Past[0].Session != fakeID(0) {
		t.Fatalf("after New: %+v", cv)
	}
	if text, bad := ce.claudeKeyCard(t); text != claudeKeyNew || bad {
		t.Fatalf("card %q", text)
	}

	// the route does the same; an unknown action is refused
	if w := ce.req("POST", "/api/voice/claude/key", local, testKey, `{"action":"claudeTerminal"}`); w.Code != 409 ||
		!strings.Contains(w.Body.String(), "There’s no conversation to continue yet") {
		t.Fatalf("route: %d %s", w.Code, w.Body)
	}
	if w := ce.req("POST", "/api/voice/claude/key", local, testKey, `{"action":"meeting"}`); w.Code != 400 {
		t.Fatalf("meeting through the route: %d", w.Code)
	}
	if w := ce.req("POST", "/api/voice/claude/key", tsPeer, testKey, `{"action":"claudeNew"}`); w.Code != 403 {
		t.Fatalf("from the tailnet: %d", w.Code)
	}
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Enabled = false; return nil })
	for _, a := range []string{platform.HotkeyClaudeNew, platform.HotkeyClaudeTerminal} {
		if err := ce.srv.claudeKey(a); err != errClaudeKeyOff {
			t.Fatalf("%s with asking off: %v", a, err)
		}
	}
}

// The language shortcut switches Hindi and English, and English; to Hindi only with a model that reads it, chosen
// and downloaded, else nothing changes and the island says why.
func TestClaudeKeyLanguage(t *testing.T) {
	ce := newChatEnv(t)
	old := heavyInstalled
	t.Cleanup(func() { heavyInstalled = old })
	there := false
	heavyInstalled = func(string) bool { return there }
	lang := func() string { return ce.cfg.Get().Voice.Language }

	err := ce.srv.claudeKey(platform.HotkeyClaudeLang)
	if err == nil || !strings.HasPrefix(err.Error(), "Hindi needs Whisper") || lang() != "" {
		t.Fatalf("light model: %v, language %q", err, lang())
	}
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Model = "whisper-turbo"; return nil })
	if err := ce.srv.claudeKey(platform.HotkeyClaudeLang); err == nil || err.Error() != modelName("whisper-turbo")+" isn’t downloaded yet: download it in Settings" || lang() != "" {
		t.Fatalf("not downloaded: %v, language %q", err, lang())
	}
	if text, bad := ce.claudeKeyCard(t); !bad || !strings.Contains(text, "isn’t downloaded") {
		t.Fatalf("card %q", text)
	}
	there = true
	if err := ce.srv.claudeKey(platform.HotkeyClaudeLang); err != nil || lang() != config.SpeechHindiEnglish {
		t.Fatalf("to Hindi: %v, language %q", err, lang())
	}
	if text, _ := ce.claudeKeyCard(t); text != claudeKeyLangHi {
		t.Fatalf("card %q", text)
	}
	there = false // back to English needs nothing
	if err := ce.srv.claudeKey(platform.HotkeyClaudeLang); err != nil || lang() != "" {
		t.Fatalf("to English: %v, language %q", err, lang())
	}
	if text, _ := ce.claudeKeyCard(t); text != claudeKeyLangEn {
		t.Fatalf("card %q", text)
	}
}
