// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"log"

	"orbit/internal/platform"
	"orbit/internal/server"
)

// The meeting shortcuts (PROTOCOL 49.10) and Ask Claude's (49.16): shell.json keeps the preset picked for each (off
// by default), registered at start and after every change like the quick launcher's hotkey; a press goes to the
// server (server.MeetingHotkey, RecordHotkey: meeting_keys.go; server.ClaudeHotkey: voice_claude_keys.go).

// setActionHotkey registers a meeting shortcut; tests replace it.
var setActionHotkey = platform.SetActionHotkey

// actionState is a meeting shortcut's registration: the active name ("" = none) and why none is although one is
// chosen.
type actionState struct{ name, err string }

// actionField is where shell.json keeps action's preset (nil: an action without one).
func (g *shellGlue) actionField(action string) *string {
	switch action {
	case platform.HotkeyMeeting:
		return &g.st.MeetingKey
	case platform.HotkeyRecord:
		return &g.st.RecordKey
	case platform.HotkeyClaude:
		return &g.st.ClaudeKey
	case platform.HotkeyClaudeChat:
		return &g.st.ClaudeChatKey
	case platform.HotkeyClaudeNew:
		return &g.st.ClaudeNewKey
	case platform.HotkeyClaudeTerminal:
		return &g.st.ClaudeTerminalKey
	case platform.HotkeyClaudeLang:
		return &g.st.ClaudeLangKey
	}
	return nil
}

// actionKeyLocked is action's chosen preset, "" (off) when shell.json names none of this OS's. Caller holds mu.
func (g *shellGlue) actionKeyLocked(action string) string {
	p := g.actionField(action)
	if p == nil {
		return ""
	}
	if _, known := platform.ActionKeyByID(action, *p); !known {
		return ""
	}
	return *p
}

// actionStateLocked is action's part of ShellState. Caller holds mu.
func (g *shellGlue) actionStateLocked(action string) server.ActionKeyState {
	a := g.actions[action]
	return server.ActionKeyState{Key: g.actionKeyLocked(action), Name: a.name, Err: a.err}
}

// claudeStatesLocked is the Ask Claude shortcuts' part of ShellState. Caller holds mu.
func (g *shellGlue) claudeStatesLocked() map[string]server.ActionKeyState {
	m := map[string]server.ActionKeyState{}
	for _, a := range platform.ClaudeHotkeys {
		m[a] = g.actionStateLocked(a)
	}
	return m
}

// SetActionKey picks action's preset (the server checked key; "" = off), saves that and registers it again.
func (g *shellGlue) SetActionKey(action, key string) server.ShellState {
	g.mu.Lock()
	if p := g.actionField(action); p != nil && *p != key {
		*p = key
		g.saveLocked()
	}
	g.mu.Unlock()
	g.applyAction(action)
	return g.State()
}

// applyActions registers the meeting shortcuts and Ask Claude's as shell.json says.
func (g *shellGlue) applyActions() {
	for _, a := range platform.HotkeyActions {
		g.applyAction(a)
	}
}

// applyAction (re)registers action's shortcut: what was registered before goes first, then the chosen preset (none
// when off). A taken one says so in Settings.
func (g *shellGlue) applyAction(action string) {
	if len(platform.ActionKeys[action]) == 0 {
		return
	}
	g.actionMu.Lock()
	defer g.actionMu.Unlock()
	g.mu.Lock()
	key := g.actionKeyLocked(action)
	g.mu.Unlock()
	if _, err := setActionHotkey(action, "", nil); err != nil {
		log.Printf("%s hotkey: unregister: %v", action, err)
	}
	var st actionState
	if k, ok := platform.ActionKeyByID(action, key); ok {
		n, err := setActionHotkey(action, k.ID, g.onAction[action])
		switch {
		case err == nil:
			st.name = n
		case errors.Is(err, platform.ErrHotkeyTaken):
			st.err = k.Name + " is used by another app"
		default:
			st.err = "Couldn't set up the shortcut"
			log.Printf("%s hotkey %s: %v", action, k.ID, err)
		}
	}
	g.mu.Lock()
	if g.actions == nil {
		g.actions = map[string]actionState{}
	}
	g.actions[action] = st
	g.mu.Unlock()
	if st.err != "" {
		log.Printf("%s hotkey: %s", action, st.err)
	}
}
