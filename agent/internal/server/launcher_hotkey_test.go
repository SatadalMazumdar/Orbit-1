// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/voice"
)

// The quick launcher's hotkey: with no meeting it opens the launcher; during one it asks Claude what to say (the
// answer on the island) and the launcher stays shut; a second press within 2 s opens the launcher while the answer goes
// on, and so does a third within 2 s of that one (it closes it again); later presses answer again. With the setting off
// it always opens the launcher. Why there's no answer shows on the island.
func TestLauncherHotkeyAnswers(t *testing.T) {
	me := newMeetEnv(t, nil)
	now := time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)
	hotkeyNow = func() time.Time { return now }
	press := func(after time.Duration) bool { now = now.Add(after); return me.srv.LauncherHotkey() }
	if press(0) {
		t.Fatal("no meeting, yet the launcher didn't open")
	}
	if err := me.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	if !press(10 * time.Second) {
		t.Fatal("the launcher opened during a meeting")
	}
	if c, _ := me.card(voiceCardID); c.Text != "Nothing was heard yet" || c.Accent != "bad" {
		t.Fatalf("card %+v", c)
	}
	r := me.v.meetNow()
	r.mu.Lock()
	r.t.Add(voice.Them, 0, voice.Rate, "Can you take the release?")
	r.mu.Unlock()
	me.step = make(chan struct{}) // the answer waits
	if !press(5 * time.Second) {
		t.Fatal("the launcher opened instead of answering")
	}
	meetWait(t, "the question", func() bool { return me.conv(0) != nil && len(me.conv(0).questions()) == 1 })
	if q := me.conv(0).questions()[0]; !strings.HasPrefix(q, fmt.Sprintf(meetAsk, meetLookHere)) || !strings.Contains(q, "Them: Can you take the release?") {
		t.Fatalf("asked %q", q)
	}
	if press(1500*time.Millisecond) || press(1900*time.Millisecond) {
		t.Fatal("quick presses didn't go to the launcher")
	}
	if !me.v.claudeBusy() {
		t.Fatal("the answer stopped when the launcher opened")
	}
	close(me.step)
	meetWait(t, "the answer", func() bool { c, _ := me.card(claudeCardID); return c.Text == "Four." })
	if !press(3 * time.Second) {
		t.Fatal("a later press didn't answer")
	}
	meetWait(t, "the next question", func() bool { return len(me.conv(0).questions()) == 2 })
	me.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.HotkeyOff = true; return nil })
	if press(10 * time.Second) {
		t.Fatal("answered with the setting off")
	}
	if mv := me.v.meetView(); mv.Hotkey || mv.HotkeyKey != "" {
		t.Fatalf("view %+v", mv)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.HotkeyOff = false; return nil })
	me.v.meetStop("")
	if press(10 * time.Second) {
		t.Fatal("answered after the meeting")
	}
}

// Settings: the hotkey's name in the meeting's view, and both meeting switches through PUT.
func TestLauncherHotkeySettings(t *testing.T) {
	me := newMeetEnv(t, nil)
	me.srv.opt.Shell = &hotkeyShell{}
	w := me.req("GET", "/api/voice", local, testKey, "")
	if !strings.Contains(w.Body.String(), `"meeting":{"supported":true,"auto":true,"hotkey":true,"hotkeyName":"Alt+Space",`) {
		t.Fatalf("GET %s", w.Body)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil }) // PUT turns voice on only on Windows
	w = me.req("PUT", "/api/voice", local, testKey, `{"meeting":{"auto":false,"hotkey":false}}`)
	if c := me.cfg.Get().Voice.Meeting; w.Code != 200 || !c.AutoOff || !c.HotkeyOff ||
		!strings.Contains(w.Body.String(), `"auto":false,"hotkey":false,`) {
		t.Fatalf("PUT %d %s", w.Code, w.Body)
	}
	if w := me.req("PUT", "/api/voice", local, testKey, `{"meeting":{"auto":true}}`); w.Code != 200 || me.cfg.Get().Voice.Meeting.AutoOff ||
		!me.cfg.Get().Voice.Meeting.HotkeyOff {
		t.Fatalf("PUT auto %d", w.Code)
	}
}

// hotkeyShell is a shell whose quick launcher hotkey is Alt+Space.
type hotkeyShell struct{ fakeShell }

func (h *hotkeyShell) State() ShellState {
	st := h.fakeShell.State()
	st.Launcher.Name = "Alt+Space"
	return st
}
