// SPDX-License-Identifier: GPL-3.0-or-later

package server

import "time"

// The quick launcher's hotkey during a meeting (PROTOCOL 49.8; the hotkey itself is registered by cmd/orbit/shell.go,
// RegisterHotKey on Windows, a Carbon hot key on macOS). While a meeting is listened to and config
// voice.meeting.hotkeyOff is unset (the default), a press asks Claude what to say, as "Orbit, answer that" does, and
// the answer shows on the island; the launcher doesn't open. A second press within hotkeyTwice opens the launcher (the
// answer asked for goes on), and so does each press within hotkeyTwice of the one before, so a third closes it again.
// With no meeting, or the setting off, every press opens the launcher as always. Meetings are Windows only, so on
// macOS the hotkey always opens the launcher.

const hotkeyTwice = 2 * time.Second

// hotkeyNow is the hotkey's clock (tests replace it).
var hotkeyNow = time.Now

// hotkeyState is the hotkey's part of meetState.
type hotkeyState struct {
	last time.Time // the last press during a meeting
}

// LauncherHotkey is told about each press of the quick launcher's hotkey (cmd/orbit). true: it asked for an answer in
// the meeting and the launcher stays as it is; false: open (or close) the launcher.
func (s *Server) LauncherHotkey() bool {
	v := s.voice()
	if !s.cfg.Get().Voice.Meeting.HotkeyOn() || !v.meetOn() {
		return false
	}
	now := hotkeyNow()
	v.meet.mu.Lock()
	again := !v.meet.hot.last.IsZero() && now.Sub(v.meet.hot.last) < hotkeyTwice
	v.meet.hot.last = now
	v.meet.mu.Unlock()
	if again {
		return false
	}
	if err := v.meetAnswer(); err != nil {
		v.meetCard(err.Error(), "bad")
	}
	return true
}

// launcherKeyName is the quick launcher's hotkey as Settings shows it ("Alt+Space"; "": none is registered).
func (s *Server) launcherKeyName() string {
	if s.opt.Shell == nil {
		return ""
	}
	return s.opt.Shell.State().Launcher.Name
}
