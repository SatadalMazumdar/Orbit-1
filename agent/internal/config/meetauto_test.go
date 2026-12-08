// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"testing"
)

// What a call does: Ask by default; a config with the older switch on (autoOff unset) reads as Ask and with it off as
// Off; a choice wins over the older switch and keeps it in step, so an older Orbit reads the same; anything else in
// auto is read from the older switch.
func TestMeetAutoMode(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{}`, MeetAutoAsk},
		{`{"autoOff":false}`, MeetAutoAsk},
		{`{"autoOff":true}`, MeetAutoOff},
		{`{"auto":"start"}`, MeetAutoStart},
		{`{"auto":"start","autoOff":true}`, MeetAutoStart},
		{`{"auto":"off"}`, MeetAutoOff},
		{`{"auto":"loud","autoOff":true}`, MeetAutoOff},
		{`{"auto":"loud"}`, MeetAutoAsk},
	} {
		var m VoiceMeeting
		if err := json.Unmarshal([]byte(c.in), &m); err != nil {
			t.Fatal(err)
		}
		if got := m.AutoMode(); got != c.want || m.AutoOn() != (c.want != MeetAutoOff) {
			t.Errorf("%s: %q (on %v), want %q", c.in, got, m.AutoOn(), c.want)
		}
	}
	var m VoiceMeeting
	for _, mode := range []string{MeetAutoOff, MeetAutoStart, MeetAutoAsk} {
		m.SetAuto(mode)
		if m.AutoMode() != mode || m.AutoOff != (mode == MeetAutoOff) {
			t.Errorf("set %q: %+v", mode, m)
		}
	}
	m.SetAuto(MeetAutoOff)
	if b, _ := json.Marshal(m); string(b) != `{"auto":"off","autoOff":true}` {
		t.Errorf("written as %s", b)
	}
}
