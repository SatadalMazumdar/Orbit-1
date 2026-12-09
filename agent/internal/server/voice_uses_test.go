// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"testing"
	"time"

	"orbit/internal/config"
)

// Meetings use their own Claude model (PROTOCOL 49.20): an older config's one choice until Ask Claude's changes, which
// leaves meetings with what they had; Ask Claude's questions use Ask Claude's.
func TestMeetClaudeModel(t *testing.T) {
	se := newMeetSessEnv(t)
	se.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Model = "sonnet"; return nil })
	model := func() string {
		t.Helper()
		if err := se.v.meetBegin("Zoom"); err != nil {
			t.Fatal(err)
		}
		meetWait(t, "the session", func() bool { se.claudeEnv.mu.Lock(); defer se.claudeEnv.mu.Unlock(); return len(se.opts) > 0 })
		se.claudeEnv.mu.Lock()
		m := se.opts[len(se.opts)-1].Model
		se.opts = nil
		se.claudeEnv.mu.Unlock()
		se.v.meetStop("")
		return m
	}
	if m := model(); m != "sonnet" {
		t.Fatalf("older config: meetings use %q", m)
	}
	if w := se.req("PUT", "/api/voice", local, testKey, `{"enabled":false,"claude":{"model":"haiku"}}`); w.Code != 200 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	se.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = true; return nil }) // (PUT can't turn it on here: Linux)
	if c := se.cfg.Get().Voice; c.AskModel() != "haiku" || c.Meeting.ClaudeModel != "sonnet" {
		t.Fatalf("after Ask Claude's change: %q %q", c.AskModel(), c.Meeting.ClaudeModel)
	}
	if m := model(); m != "sonnet" {
		t.Fatalf("meetings use %q", m)
	}
	if o, err := se.v.claudeOptions(); err != nil || o.Model != "haiku" {
		t.Fatalf("Ask Claude's options %+v %v", o, err)
	}
	if w := se.req("PUT", "/api/voice/key", local, testKey, `{"meetModel":"fable"}`); w.Code != 200 {
		t.Fatalf("put key: %d %s", w.Code, w.Body)
	}
	if m := model(); m != "fable" {
		t.Fatalf("meetings use %q", m)
	}
	if w := se.req("PUT", "/api/voice/key", local, testKey, `{"meetModel":""}`); w.Code != 200 || se.cfg.Get().Voice.MeetModel() != "opus" {
		t.Fatalf("default: %d %s", w.Code, w.Body)
	}
}

// A meeting read by a speech model of its own loads it at the start, beside the commands' one, and frees it at the end;
// "Same as commands" shares the commands' model; not installed, the light one reads and the note says why.
func TestMeetOwnSpeech(t *testing.T) {
	me := newMeetEnv(t, map[int]string{1: "Shall we start?"})
	v := me.v
	me.cfg.Update(func(c *config.Config) error {
		c.Voice.Enabled, c.Voice.Model, c.Voice.Meeting.Speech = true, config.SpeechLight, config.SpeechHeavy
		return nil
	})
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechLight || mv.Note != modelMissing("heavy") {
		t.Fatalf("not installed: %+v", mv)
	}
	me.v.meetStop("")

	me.set(func() { me.heavyThere = true; me.sound = playPaced(pcm48(1, 1.2)) })
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechHeavy || mv.Note != "" {
		t.Fatalf("view %+v", mv)
	}
	meetWait(t, "the PC's sound read", func() bool { return len(me.lines()) > 0 })
	if got := me.lines(); !slices.Equal(got, []string{"Them: heavy: Shall we start?"}) {
		t.Fatalf("lines %q", got)
	}
	if loads, closed := me.heavy.counts(); loads != 1 || closed != 0 || v.heavyView().Loaded {
		t.Fatalf("loaded %d, freed %d, the commands' %v", loads, closed, v.heavyView().Loaded)
	}
	me.v.meetStop("")
	if loads, closed := me.heavy.counts(); loads != 1 || closed != 1 {
		t.Fatalf("after: loaded %d, freed %d", loads, closed)
	}

	// the same as commands: one instance, kept by the listener
	me.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Meeting.Speech = config.SpeechHeavy, ""
		return nil
	})
	if h, _ := v.heavyAcquire("heavy"); h == nil {
		t.Fatal("not loaded for the listener")
	}
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechHeavy {
		t.Fatalf("shared: %+v", mv)
	}
	me.v.meetStop("")
	time.Sleep(10 * time.Millisecond)
	if loads, closed := me.heavy.counts(); loads != 2 || closed != 1 {
		t.Fatalf("shared: loaded %d, freed %d", loads, closed)
	}
	v.heavyRelease()

	// a meeting model removed from the PC goes back to the same as commands
	me.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Meeting.Speech = config.SpeechLight, config.SpeechHeavy
		return nil
	})
	if w := me.req("DELETE", "/api/voice/heavy/install", local, testKey, ""); w.Code != 200 || me.cfg.Get().Voice.Meeting.Speech != "" {
		t.Fatalf("delete: %d %s %q", w.Code, w.Body, me.cfg.Get().Voice.Meeting.Speech)
	}
}
