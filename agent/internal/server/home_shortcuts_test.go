// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"strings"
	"testing"

	"orbit/internal/config"
	"orbit/internal/platform"
)

func TestValidShortcutID(t *testing.T) {
	for id, want := range map[string]bool{
		"find": true, "lockall": true, "clip": true, "gaming": true, "scene:abc123": true, "screen:bab21d64fc454acf": true, "mirror:bab21d64fc454acf": true, "mirror:": false, "mirror:a b": false,
		"act:bab21d64fc454acf:lock": true, "act:node%3Awith%3Acolons:sleep": true, "act:node:with:colons:sleep": false, "screen:a%3Ab": true, "screen:a%3ab": false, "app:bab21d64fc454acf:VDMgQ29kZQ": true,
		"": false, "nope": false, "screen:": false, "screen:bad id": false, "act:dev": false, "act::lock": false,
		"act:dev:": false, "app:dev:has space": false, "scene:\x00": false, "screen:" + string(make([]byte, 70)): false,
	} {
		if got := validShortcutID(id); got != want {
			t.Errorf("validShortcutID(%q) = %v, want %v", id, got, want)
		}
	}
}

// The dashboard's row reaches config (cleaned, deduplicated, capped) and the island; a scene shortcut runs here,
// a screen shortcut opens the dashboard on it.
func TestHomeShortcuts(t *testing.T) {
	f := newFeat(t, nil)
	var got []platform.IslandShortcut
	old := islandShortcutsSet
	islandShortcutsSet = func(l []platform.IslandShortcut) { got = l }
	t.Cleanup(func() { islandShortcutsSet = old })
	body := `{"items":[{"id":"find","label":"Find phone","icon":"bell"},{"id":"find","label":"dup"},{"id":"evil:x","label":"x"},
		{"id":"screen:dev1","label":"Screen\u0007","icon":"Monitor!","sub":"Z"},{"id":"act:dev1:shutdown","label":"Shut down","icon":"power","hold":true}]}`
	if w := as(localPeer, f.srv.putHomeShortcuts, "PUT", "/api/app/shortcuts", body, nil); w.Code != 200 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	hs := f.cfg.Get().HomeShortcuts
	want := []config.HomeShortcut{{ID: "find", Label: "Find phone", Icon: "bell"}, {ID: "screen:dev1", Label: "Screen", Sub: "Z"},
		{ID: "act:dev1:shutdown", Label: "Shut down", Icon: "power", Hold: true}}
	if len(hs) != len(want) {
		t.Fatalf("saved %+v", hs)
	}
	for i := range want {
		if hs[i] != want[i] {
			t.Fatalf("saved[%d] = %+v, want %+v", i, hs[i], want[i])
		}
	}
	islandShortcutsSet(islandShortcuts(hs, func(string) bool { return true }))
	if len(got) != 3 || got[2].ID != "act:dev1:shutdown" || !got[2].Hold {
		t.Fatalf("island got %+v", got)
	}
	if err := f.srv.RunHomeShortcut("evil:x"); err == nil {
		t.Fatal("ran an unknown shortcut")
	}
	if err := f.srv.RunHomeShortcut("scene:missing"); err == nil {
		t.Fatal("ran a missing scene")
	}
	// a shortcut of a feature that is off (Settings → Features: screen sharing is labs.screen) doesn't run
	if err := f.srv.RunHomeShortcut("screen:dev1"); err == nil || !strings.Contains(err.Error(), "Settings → Features") {
		t.Fatalf("screen shortcut with screen sharing off: %v", err)
	}
	if _, err := f.cfg.Update(func(c *config.Config) error { c.Labs.Screen = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := f.srv.RunHomeShortcut("screen:dev1"); err != nil {
		t.Fatalf("screen shortcut: %v", err)
	}
	if w := as(localPeer, f.srv.appIntent, "POST", "/api/app/intent", "", nil); !strings.Contains(w.Body.String(), `"open":"shortcut:screen:dev1"`) {
		t.Fatalf("intent %s", w.Body)
	}
}

// A pinned "Keep awake" (act:<dev>:keep_awake) is the dashboard's toggle, not an agent action: from the island it
// turns keep awake on, then off again, instead of failing with "unknown action".
func TestHomeShortcutKeepAwakeToggles(t *testing.T) {
	defer func(g string) { goos = g }(goos)
	goos = "windows" // where every built-in action is supported
	var calls []bool
	f := newFeat(t, func(o *Options) {
		o.KeepAwake = func(on bool) error { calls = append(calls, on); return nil }
	})
	for i, want := range []bool{true, false} {
		if err := f.srv.RunHomeShortcut("act:self1:keep_awake"); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if len(calls) != i+1 || calls[i] != want {
			t.Fatalf("keep awake calls %v, want %v last", calls, want)
		}
	}
	if err := f.srv.RunHomeShortcut("act:self1:find"); err != nil {
		t.Fatalf("find pin: %v", err)
	}
	if w := as(localPeer, f.srv.appIntent, "POST", "/api/app/intent", "", nil); !strings.Contains(w.Body.String(), `"open":"shortcut:act:self1:find"`) {
		t.Fatalf("intent %s", w.Body)
	}
}
