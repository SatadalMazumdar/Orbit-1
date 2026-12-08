// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"orbit/internal/platform"
)

// The Ask Claude shortcuts (PROTOCOL 49.16) are kept and registered as the meeting shortcuts are: off by default, a
// picked preset saved under its own name in shell.json and registered again at the next start, a taken one says so,
// each press reaches its own action. Fakes only: nothing is registered with the OS.
func TestShellGlueClaudeKeys(t *testing.T) {
	defer func(k map[string][]platform.LauncherKey, f func(string, string, func()) (string, error)) {
		platform.ActionKeys, setActionHotkey = k, f
	}(platform.ActionKeys, setActionHotkey)
	platform.ActionKeys = map[string][]platform.LauncherKey{}
	for _, a := range platform.ClaudeHotkeys {
		platform.ActionKeys[a] = []platform.LauncherKey{{ID: a + "1", Name: a + " 1"}, {ID: a + "2", Name: a + " 2"}}
	}
	var calls, pressed []string
	setActionHotkey = func(action, id string, onPress func()) (string, error) {
		calls = append(calls, action+"="+id)
		if id == platform.HotkeyClaudeLang+"2" {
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
	g.onAction = map[string]func(){}
	for _, a := range platform.ClaudeHotkeys {
		g.onAction[a] = func() { pressed = append(pressed, a) }
	}
	g.applyActions()
	st := g.State()
	for _, a := range platform.ClaudeHotkeys {
		if k := st.Claude[a]; k.Key != "" || k.Name != "" {
			t.Fatalf("default %s: %+v", a, k)
		}
	}
	if !slices.Equal(calls, []string{"claude=", "claudeChat=", "claudeNew=", "claudeTerminal=", "claudeLang="}) {
		t.Fatalf("default calls %v", calls)
	}
	for _, a := range platform.ClaudeHotkeys {
		st = g.SetActionKey(a, a+"1")
	}
	if !slices.Equal(pressed, platform.ClaudeHotkeys) {
		t.Fatalf("pressed %v", pressed)
	}
	if k := st.Claude[platform.HotkeyClaudeChat]; k.Key != "claudeChat1" || k.Name != "claudeChat 1" || k.Err != "" {
		t.Fatalf("chat: %+v", k)
	}
	if st := g.SetActionKey(platform.HotkeyClaudeLang, "claudeLang2"); st.Claude[platform.HotkeyClaudeLang].Err != "claudeLang 2 is used by another app" {
		t.Fatalf("taken: %+v", st.Claude[platform.HotkeyClaudeLang])
	}
	data, _ := os.ReadFile(path)
	var file map[string]string
	if err := json.Unmarshal(data, &file); err != nil || file["claudeKey"] != "claude1" || file["claudeTerminalKey"] != "claudeTerminal1" ||
		file["claudeLangKey"] != "claudeLang2" || file["meetingKey"] != "" {
		t.Fatalf("shell.json %s", data)
	}
	calls = nil
	g2 := newShellGlue(path, nil, nil) // the next start
	g2.onAction = g.onAction
	g2.applyActions()
	if st := g2.State(); st.Claude[platform.HotkeyClaudeNew].Name != "claudeNew 1" || st.Claude[platform.HotkeyClaudeLang].Key != "claudeLang2" ||
		!slices.Contains(calls, "claudeNew=claudeNew1") {
		t.Fatalf("restart: %+v %v", st.Claude, calls)
	}
	if st := g2.SetActionKey(platform.HotkeyClaude, ""); st.Claude[platform.HotkeyClaude].Key != "" || st.Claude[platform.HotkeyClaude].Name != "" {
		t.Fatalf("off: %+v", st.Claude[platform.HotkeyClaude])
	}
}
