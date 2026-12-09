// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

// The Ask Claude shortcuts' presets on Windows (hotkeyclaude.go), in the meeting shortcuts' two patterns
// (hotkeyaction_windows.go: no Ctrl+Alt+a letter alone, no Win+Alt). The letters are ones that, as far as we know,
// no Windows, Office, VS Code, Visual Studio or JetBrains default uses with these modifiers (JetBrains has
// Ctrl+Alt+Shift+C, J, L, N, S, T, U and V), and none that AltGr+Shift types a capital with on common layouts
// (Polish Ą Ę Ó Ś Ł Ż Ź Ć Ń): Q for a question, Y for the chat, D for a new one, W for the terminal, G for the
// language. Win+Ctrl+Shift+B restarts the graphics driver and PowerToys has Win+Ctrl+Shift+M, R and T.
func init() {
	for a, keys := range map[string][]LauncherKey{
		HotkeyClaude: {
			{ID: "ctrl+alt+shift+q", Name: "Ctrl+Alt+Shift+Q", mods: modCtrl | modAlt | modShift, code: vkQ},
			{ID: "win+ctrl+shift+q", Name: "Win+Ctrl+Shift+Q", mods: modWin | modCtrl | modShift, code: vkQ},
		},
		HotkeyClaudeChat: {
			{ID: "ctrl+alt+shift+y", Name: "Ctrl+Alt+Shift+Y", mods: modCtrl | modAlt | modShift, code: vkY},
			{ID: "win+ctrl+shift+y", Name: "Win+Ctrl+Shift+Y", mods: modWin | modCtrl | modShift, code: vkY},
		},
		HotkeyClaudeNew: {
			{ID: "ctrl+alt+shift+d", Name: "Ctrl+Alt+Shift+D", mods: modCtrl | modAlt | modShift, code: vkD},
			{ID: "win+ctrl+shift+d", Name: "Win+Ctrl+Shift+D", mods: modWin | modCtrl | modShift, code: vkD},
		},
		HotkeyClaudeTerminal: {
			{ID: "ctrl+alt+shift+w", Name: "Ctrl+Alt+Shift+W", mods: modCtrl | modAlt | modShift, code: vkW},
			{ID: "win+ctrl+shift+w", Name: "Win+Ctrl+Shift+W", mods: modWin | modCtrl | modShift, code: vkW},
		},
		HotkeyClaudeLang: {
			{ID: "ctrl+alt+shift+g", Name: "Ctrl+Alt+Shift+G", mods: modCtrl | modAlt | modShift, code: vkG},
			{ID: "win+ctrl+shift+g", Name: "Win+Ctrl+Shift+G", mods: modWin | modCtrl | modShift, code: vkG},
		},
	} {
		ActionKeys[a] = keys
	}
	for i, a := range ClaudeHotkeys { // RegisterHotKey ids 5 to 9, after the meeting shortcuts' 3 and 4
		actionHotkeyIDs[a] = uintptr(5 + i)
	}
}

const (
	vkD = 0x44
	vkG = 0x47
	vkQ = 0x51
	vkW = 0x57
	vkY = 0x59
)
