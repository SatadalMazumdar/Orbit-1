// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"os"
	"slices"
	"strings"
	"testing"

	"orbit/internal/config"
)

// The meeting shortcut: a press starts listening, the next ends the meeting; each says so on the island; the
// listening pill is the green mic, never the red record sign.
func TestMeetingHotkey(t *testing.T) {
	me := newMeetEnv(t, nil)
	me.srv.MeetingHotkey()
	if !me.v.meetOn() {
		t.Fatal("the shortcut didn't start the meeting")
	}
	if c, ok := me.card(voiceCardID); !ok || c.Text != meetKeyStarted || c.Accent != "live" {
		t.Fatalf("card %+v", c)
	}
	if p := me.island(); p != meetPill || p.Accent == "bad" || p.Icon == "record" || recPill.Accent != "bad" || recPill.Icon != "record" {
		t.Fatalf("pill %+v", p)
	}
	me.srv.MeetingHotkey()
	if me.v.meetOn() {
		t.Fatal("the second press didn't end it")
	}
	if c, ok := me.card(voiceCardID); !ok || c.Text != meetKeyEnded {
		t.Fatalf("card %+v", c)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil })
	me.srv.MeetingHotkey()
	if c, ok := me.card(voiceCardID); me.v.meetOn() || !ok || c.Accent != "bad" || c.Text != "Turn on voice commands first" {
		t.Fatalf("voice off: on %v, card %+v", me.v.meetOn(), c)
	}
}

// The recording shortcut with Ask before recording on (the default) and Record meetings off: a press starts a
// recorded meeting that asks first (nothing on disk), the next is Start recording, the next ends the meeting with
// the recording saved. It never skips.
func TestRecordHotkeyAsks(t *testing.T) {
	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Record = false; return nil })
	re.srv.RecordHotkey()
	r := re.v.meetNow()
	if r == nil || r.rec == nil || r.rec.now() != recAsking || re.meetings(t) != nil || re.island() != meetPill {
		t.Fatalf("first press: %+v, %q, pill %+v", r, re.meetings(t), re.island())
	}
	if c, ok := re.card(recCardID); !ok || !slices.Contains(buttons(c), "start") {
		t.Fatalf("no consent card: %+v", c)
	}
	re.srv.RecordHotkey()
	if !r.rec.recording() || len(re.meetings(t)) != 1 || re.island() != recPill {
		t.Fatalf("second press: state %d, %q, pill %+v", r.rec.now(), re.meetings(t), re.island())
	}
	if c, ok := re.card(recCardID); !ok || slices.Contains(buttons(c), "start") || c.Title != "Recording this meeting" || c.Icon != "record" {
		t.Fatalf("card after Start %+v", c)
	}
	meetSpeak(r, 1, 0.5)
	re.srv.RecordHotkey()
	if re.v.meetOn() || r.rec.now() != recEnded {
		t.Fatalf("third press: on %v, state %d", re.v.meetOn(), r.rec.now())
	}
	if c, ok := re.card(voiceCardID); !ok || c.Text != recKeySaved {
		t.Fatalf("card %+v", c)
	}
	list := re.meetings(t)
	if len(list) != 1 {
		t.Fatalf("recordings %q", list)
	}
	if _, err := os.Stat(re.srv.vaultDir() + "/" + recMeetings + "/" + list[0] + "/" + recMeFile); err != nil {
		t.Fatalf("the recording wasn't kept: %v", err)
	}
}

// With Ask before recording off a press records at once; a meeting started without recording can't be recorded
// later, and a skipped one stays skipped: the island says why.
func TestRecordHotkeyNoAsk(t *testing.T) {
	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.AskOff = true; return nil })
	re.srv.RecordHotkey()
	r := re.v.meetNow()
	if r == nil || !r.rec.recording() || re.island() != recPill {
		t.Fatalf("not recording: %+v", r)
	}
	re.v.recSkip(r)
	if err := re.v.recToggle(); err != errRecOver || !re.v.meetOn() {
		t.Fatalf("after Skip: %v, on %v", err, re.v.meetOn())
	}
	if c, _ := re.card(voiceCardID); c.Text != errRecOver.Error() || c.Accent != "bad" {
		t.Fatalf("card %+v", c)
	}
	re.v.meetStop("")
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Record = false; return nil })
	re.srv.MeetingHotkey()
	if err := re.v.recToggle(); err != errRecNotNow || !strings.Contains(err.Error(), "End it") {
		t.Fatalf("a meeting without recording: %v", err)
	}
}

func TestMeetingToggleEndpoint(t *testing.T) {
	re := newRecEnv(t)
	if w := re.req("POST", "/api/voice/meeting/toggle", tsPeer, testKey, `{}`); w.Code != 403 {
		t.Fatalf("from another device: %d", w.Code)
	}
	if w := re.req("POST", "/api/voice/meeting/toggle", local, testKey, `{}`); w.Code != 200 || !re.v.meetOn() {
		t.Fatalf("listen: %d %s", w.Code, w.Body)
	}
	if w := re.req("POST", "/api/voice/meeting/toggle", local, testKey, `{"record":true}`); w.Code != 200 || !re.v.meetNow().rec.recording() {
		t.Fatalf("record: %d %s", w.Code, w.Body)
	}
	re.v.recSkip(re.v.meetNow())
	if w := re.req("POST", "/api/voice/meeting/toggle", local, testKey, `{"record":true}`); w.Code != 409 || !strings.Contains(w.Body.String(), "skipped") {
		t.Fatalf("skipped: %d %s", w.Code, w.Body)
	}
}
