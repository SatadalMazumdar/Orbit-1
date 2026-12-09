// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	intents "orbit/internal/intent"
	"orbit/internal/model"
	"orbit/internal/voice"
)

func TestIntentAPI(t *testing.T) {
	oldOS := goos
	goos = "windows" // this PC can sleep
	t.Cleanup(func() { goos = oldOS })
	e := newEnv(t, nil)
	get := func(q string) (map[string]json.RawMessage, *intents.Command) {
		t.Helper()
		w := e.req("GET", "/api/intent?q="+url.QueryEscape(q), local, testKey, "")
		if w.Code != 200 {
			t.Fatalf("GET %q: %d %s", q, w.Code, w.Body)
		}
		var out map[string]json.RawMessage
		var cmd *intents.Command
		if json.Unmarshal(w.Body.Bytes(), &out) != nil || json.Unmarshal(out["intent"], &cmd) != nil {
			t.Fatalf("GET %q: %s", q, w.Body)
		}
		return out, cmd
	}
	if w := e.req("GET", "/api/intent?q=lock", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("remote: %d", w.Code)
	}
	out, cmd := get("put the desk to sleep in half an hour")
	if cmd == nil || cmd.Kind != intents.KindAction || cmd.Action != "sleep" || cmd.Device != "self1" || cmd.DelaySec != 1800 ||
		cmd.Text != "Sleep Desk in 30 min" || string(out["claude"]) != "false" || string(out["meeting"]) != "false" {
		t.Fatalf("sleep: %+v %s", cmd, out)
	}
	if _, cmd := get("Set a timer for an hour and a half called Tea"); cmd == nil || cmd.Kind != intents.KindTimer ||
		cmd.Minutes != 90 || cmd.Label != "Tea" {
		t.Fatalf("timer: %+v", cmd)
	}
	if out, cmd := get("what's the weather like"); cmd != nil || string(out["intent"]) != "null" {
		t.Fatalf("a question: %+v", cmd)
	}
	// Ask Claude: off here (and never on Linux)
	if w := e.req("POST", "/api/intent/ask", local, testKey, `{"text":"what's the weather"}`); w.Code != 409 {
		t.Fatalf("ask while off: %d %s", w.Code, w.Body)
	}
	if w := e.req("POST", "/api/intent/ask", local, testKey, `{"text":"  "}`); w.Code != 400 {
		t.Fatalf("ask nothing: %d", w.Code)
	}
	if w := e.req("POST", "/api/intent/ask", local, testKey, `{"text":"`+strings.Repeat("a", intentAskMax+1)+`"}`); w.Code != 400 {
		t.Fatalf("ask too much: %d", w.Code)
	}
	if w := e.req("POST", "/api/intent/ask", tsPeer, testKey, `{"text":"hi"}`); w.Code != 403 {
		t.Fatalf("remote ask: %d", w.Code)
	}
}

// Voice runs sentences its own phrases don't match: timers, actions later; never shut down, and its rules stay.
func TestVoiceSentence(t *testing.T) {
	oldOS := goos
	goos = "windows"
	t.Cleanup(func() { goos = oldOS })
	e := newEnv(t, nil)
	s := e.srv
	v := s.voice()
	say := func(rest string) voiceHeard {
		t.Helper()
		v.command("Orbit "+rest, voice.Spoken{Rest: rest, Rank: voice.Rank(rest, s.voiceTargets())})
		return v.status().Recent[0]
	}
	if h := say("set a timer for twenty five minutes called tea"); !h.OK || h.Result != "Timer 25 min · tea" {
		t.Fatalf("timer: %+v", h)
	}
	if ts := s.timerList(); len(ts) != 1 || ts[0].Minutes != 25 || ts[0].Label != "tea" || ts[0].Pomodoro {
		t.Fatalf("timers %+v", ts)
	}
	if h := say("start a focus timer"); !h.OK {
		t.Fatalf("focus timer: %+v", h)
	}
	if ts := s.timerList(); len(ts) != 2 {
		t.Fatalf("timers %+v", ts)
	}
	if h := say("lock the desk in 10 minutes"); !h.OK || h.Intent != "act|self1|lock" {
		t.Fatalf("lock later: %+v", h)
	}
	s.pw.mu.Lock()
	p := s.pw.pending
	s.pw.mu.Unlock()
	if p == nil || p.Action != model.ActLock || time.Until(p.At) < 9*time.Minute {
		t.Fatalf("pending %+v", p)
	}
	if h := say("shut down in 10 minutes"); h.OK || !strings.Contains(h.Result, "can’t be done by voice") {
		t.Fatalf("shut down: %+v", h)
	}
	if h := say("put the desk to sleep in half an hour"); h.OK || !strings.Contains(h.Result, "Sleep by voice is off") {
		t.Fatalf("sleep: %+v", h)
	}
	e.cfg.Update(func(c *config.Config) error { c.Voice.Off = []string{voice.Lock}; return nil })
	if h := say("lock this computer in 5 minutes"); h.OK || !strings.Contains(h.Result, "off") {
		t.Fatalf("lock while its command is off: %+v", h)
	}
	if h := say("turn the music down"); !h.OK || h.Intent != voice.VolumeDown {
		t.Fatalf("volume: %+v", h)
	}
	// what voice doesn't do: as before
	if h := say("I'm leaving in 20 minutes"); h.OK {
		t.Fatalf("leaving: %+v", h)
	}
	until := time.Now().Add(time.Hour)
	e.cfg.Update(func(c *config.Config) error { c.Privacy.PausedUntil = &until; return nil })
	if h := say("set a timer for 5 minutes"); h.OK || !strings.Contains(h.Result, "paused") {
		t.Fatalf("timer while paused: %+v", h)
	}
	if ts := s.timerList(); len(ts) != 2 {
		t.Fatalf("a timer started while paused: %+v", ts)
	}
}
