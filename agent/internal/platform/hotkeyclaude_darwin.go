// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package platform

// The Ask Claude shortcuts' presets on macOS (hotkeyclaude.go), in the meeting shortcuts' two patterns: with ⌃
// held, ⌥ types no special characters. The letters are Windows' (hotkeyclaude_windows.go); ⌃⌥O (Orbit's flyout) and
// ⌃⌥K (a quick search preset) are taken by Orbit itself. Continuing in a terminal opens one on Windows only for now
// (PROTOCOL 49.14), so it has no shortcut here.
func init() {
	for a, keys := range map[string][]LauncherKey{
		HotkeyClaude: {
			{ID: "ctrl+opt+q", Name: "⌃⌥Q", mods: carbonControl | carbonOption, code: kVKANSIQ},
			{ID: "ctrl+opt+cmd+q", Name: "⌃⌥⌘Q", mods: carbonControl | carbonOption | carbonCmd, code: kVKANSIQ},
		},
		HotkeyClaudeChat: {
			{ID: "ctrl+opt+y", Name: "⌃⌥Y", mods: carbonControl | carbonOption, code: kVKANSIY},
			{ID: "ctrl+opt+cmd+y", Name: "⌃⌥⌘Y", mods: carbonControl | carbonOption | carbonCmd, code: kVKANSIY},
		},
		HotkeyClaudeNew: {
			{ID: "ctrl+opt+d", Name: "⌃⌥D", mods: carbonControl | carbonOption, code: kVKANSID},
			{ID: "ctrl+opt+cmd+d", Name: "⌃⌥⌘D", mods: carbonControl | carbonOption | carbonCmd, code: kVKANSID},
		},
		HotkeyClaudeLang: {
			{ID: "ctrl+opt+g", Name: "⌃⌥G", mods: carbonControl | carbonOption, code: kVKANSIG},
			{ID: "ctrl+opt+cmd+g", Name: "⌃⌥⌘G", mods: carbonControl | carbonOption | carbonCmd, code: kVKANSIG},
		},
	} {
		ActionKeys[a] = keys
	}
	for i, a := range ClaudeHotkeys { // EventHotKeyIDs 5 to 9, after the meeting shortcuts' 3 and 4
		actionHotkeyIDs[a] = uint32(5 + i)
	}
}

// kVK_ANSI_* (Events.h)
const (
	kVKANSID = 0x02
	kVKANSIG = 0x05
	kVKANSIQ = 0x0C
	kVKANSIY = 0x10
)
