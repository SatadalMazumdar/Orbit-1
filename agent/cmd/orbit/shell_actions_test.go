// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"path/filepath"
	"slices"
	"testing"

	"orbit/internal/platform"
)

// The meeting shortcuts (PROTOCOL 49.10): off by default; a picked preset is saved, registered (the old one first)
// and registered again at the next start; a taken one says so; off unregisters.
func TestShellGlueActions(t *testing.T) {
	defer func(k map[string][]platform.LauncherKey, f func(string, string, func()) (string, error)) {
		platform.ActionKeys, setActionHotkey = k, f
	}(platform.ActionKeys, setActionHotkey)
	platform.ActionKeys = map[string][]platform.LauncherKey{
		platform.HotkeyMeeting: {{ID: "m1", Name: "M1"}, {ID: "m2", Name: "M2"}},
		platform.HotkeyRecord:  {{ID: "r1", Name: "R1"}},
	}
	var calls []string
	pressed := ""
	setActionHotkey = func(action, id string, onPress func()) (string, error) {
		calls = append(calls, action+"="+id)
		if id == "m2" {
			return "", platform.ErrHotkeyTaken
		}
		if id != "" {
			onPress()
			k, _ := platform.ActionKeyByID(action, id)
			return k.Name, nil
		}
		return "", nil
	}
	path := filepath.Join(t.TempDir(), "shell.json")
	g := newShellGlue(path, nil, nil)
	g.onAction = map[string]func(){platform.HotkeyMeeting: func() { pressed = "meeting" }, platform.HotkeyRecord: func() { pressed = "record" }}
	g.applyActions()
	if st := g.State(); st.Meeting.Key != "" || st.Meeting.Name != "" || st.Record.Key != "" ||
		!slices.Equal(calls, []string{"meeting=", "record="}) {
		t.Fatalf("default: %+v %v", st, calls)
	}
	calls = nil
	st := g.SetActionKey(platform.HotkeyMeeting, "m1")
	if st.Meeting.Key != "m1" || st.Meeting.Name != "M1" || st.Meeting.Err != "" || pressed != "meeting" ||
		!slices.Equal(calls, []string{"meeting=", "meeting=m1"}) {
		t.Fatalf("m1: %+v %v %q", st.Meeting, calls, pressed)
	}
	if st := g.SetActionKey(platform.HotkeyMeeting, "m2"); st.Meeting.Name != "" || st.Meeting.Err != "M2 is used by another app" {
		t.Fatalf("taken: %+v", st.Meeting)
	}
	g.SetActionKey(platform.HotkeyRecord, "r1")
	calls = nil
	g2 := newShellGlue(path, nil, nil) // the next start
	g2.onAction = g.onAction
	g2.applyActions()
	if st := g2.State(); st.Meeting.Key != "m2" || st.Record.Key != "r1" || st.Record.Name != "R1" ||
		!slices.Equal(calls, []string{"meeting=", "meeting=m2", "record=", "record=r1"}) {
		t.Fatalf("restart: %+v %+v %v", st.Meeting, st.Record, calls)
	}
	calls = nil
	if st := g2.SetActionKey(platform.HotkeyRecord, ""); st.Record.Key != "" || st.Record.Name != "" ||
		!slices.Equal(calls, []string{"record="}) {
		t.Fatalf("off: %+v %v", st.Record, calls)
	}
}
