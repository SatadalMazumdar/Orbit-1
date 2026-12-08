// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// Global shortcuts for meetings (PROTOCOL 49.10): one starts or stops listening to a meeting, one starts or stops
// recording it. Each is off until the owner picks one of a few fixed combinations in Settings (ActionKeys), the same
// way the quick launcher's hotkey is picked from LauncherKeys, and is registered with the same mechanism:
// RegisterHotKey on the hotkey thread on Windows (hotkey_windows.go), a Carbon hot key on macOS (app_darwin.go).
// Registering a combination only asks the OS for presses of exactly that combination; Orbit sees no other keys.
//
//	ActionKeys map[string][]LauncherKey                         // per action, this OS's presets (nil: none here)
//	SetActionHotkey(action, id string, onPress func()) (string, error)
//	                                                            // registers preset id for action ("" = unregister);
//	                                                            // onPress runs on a new goroutine per press;
//	                                                            // ErrHotkeyTaken when another app has it

// The actions with a global shortcut.
const (
	HotkeyMeeting = "meeting" // start or stop listening to a meeting
	HotkeyRecord  = "record"  // start or stop recording it
)

// ActionKeyByID finds action's preset id on this OS.
func ActionKeyByID(action, id string) (LauncherKey, bool) {
	for _, k := range ActionKeys[action] {
		if k.ID == id {
			return k, true
		}
	}
	return LauncherKey{}, false
}
