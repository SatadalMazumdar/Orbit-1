// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// Global shortcuts for Ask Claude (PROTOCOL 49.16): registered, stored and picked exactly like the meeting shortcuts
// (hotkeyaction.go: ActionKeys, SetActionHotkey), each off until a preset is picked in Settings. This OS's presets are
// added to ActionKeys by hotkeyclaude_windows.go and hotkeyclaude_darwin.go; an action without presets here isn't
// offered.

// The Ask Claude actions with a global shortcut.
const (
	HotkeyClaude         = "claude"         // start listening for a question (as "Orbit, ask Claude"), cancel it, or stop an answer
	HotkeyClaudeChat     = "claudeChat"     // open the chat in the Orbit window
	HotkeyClaudeNew      = "claudeNew"      // start a new conversation
	HotkeyClaudeTerminal = "claudeTerminal" // continue the running conversation in a terminal (Windows)
	HotkeyClaudeLang     = "claudeLang"     // switch questions between Hindi and English, and English
)

// ClaudeHotkeys are the Ask Claude shortcuts' actions, in Settings' order.
var ClaudeHotkeys = []string{HotkeyClaude, HotkeyClaudeChat, HotkeyClaudeNew, HotkeyClaudeTerminal, HotkeyClaudeLang}

// HotkeyActions are all the actions with a global shortcut: the meeting shortcuts, then Ask Claude's.
var HotkeyActions = append([]string{HotkeyMeeting, HotkeyRecord}, ClaudeHotkeys...)
