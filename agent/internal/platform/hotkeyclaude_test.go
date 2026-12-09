// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "testing"

// This OS's global shortcut presets (PROTOCOL 23.4, 49.10, 49.16): every action has none or two, and no combination
// is offered twice: not for two actions, not as a quick search preset, not as the flyout's hotkey. Nothing is
// registered.
func TestHotkeyPresetsDistinct(t *testing.T) {
	type combo struct{ mods, code uint32 }
	seen := map[combo]string{}
	ids := map[string]bool{}
	for _, k := range LauncherKeys {
		seen[combo{k.mods, k.code}] = "quick search's " + k.Name
	}
	for _, a := range HotkeyActions {
		keys := ActionKeys[a]
		if n := len(keys); n != 0 && n != 2 {
			t.Errorf("%s has %d presets", a, n)
		}
		for _, k := range keys {
			c := combo{k.mods, k.code}
			if other, ok := seen[c]; ok {
				t.Errorf("%s's %s is also %s", a, k.Name, other)
			}
			seen[c] = a + "'s " + k.Name
			if ids[k.ID] {
				t.Errorf("preset id %s twice", k.ID)
			}
			ids[k.ID] = true
			if k.Name == HotkeyName {
				t.Errorf("%s's %s is the flyout's hotkey", a, k.Name)
			}
			if got, ok := ActionKeyByID(a, k.ID); !ok || got.Name != k.Name {
				t.Errorf("ActionKeyByID(%s, %s) = %+v, %v", a, k.ID, got, ok)
			}
		}
	}
	for _, a := range ClaudeHotkeys {
		if _, ok := ActionKeyByID(a, "ctrl+alt+shift+m"); ok {
			t.Errorf("%s takes the meeting shortcut's preset", a)
		}
	}
	t.Logf("%d combinations", len(seen))
}
