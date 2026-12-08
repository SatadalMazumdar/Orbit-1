// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package platform

import (
	"fmt"

	"orbit/internal/cocoa"
)

// The meeting shortcuts' presets on macOS (hotkeyaction.go): with ⌃ held, ⌥ types no special characters.
var ActionKeys = map[string][]LauncherKey{
	HotkeyMeeting: {
		{ID: "ctrl+opt+m", Name: "⌃⌥M", mods: carbonControl | carbonOption, code: kVKANSIM},
		{ID: "ctrl+opt+cmd+m", Name: "⌃⌥⌘M", mods: carbonControl | carbonOption | carbonCmd, code: kVKANSIM},
	},
	HotkeyRecord: {
		{ID: "ctrl+opt+r", Name: "⌃⌥R", mods: carbonControl | carbonOption, code: kVKANSIR},
		{ID: "ctrl+opt+cmd+r", Name: "⌃⌥⌘R", mods: carbonControl | carbonOption | carbonCmd, code: kVKANSIR},
	},
}

const (
	kVKANSIM = 0x2E
	kVKANSIR = 0x0F
)

// actionHotkeyIDs are the actions' EventHotKeyIDs (1 and 2 are the flyout's and the launcher's).
var actionHotkeyIDs = map[string]uint32{HotkeyMeeting: 3, HotkeyRecord: 4}

// actionHotkeys are the registered meeting shortcuts, by EventHotKeyID; guarded by hotkey's lock (the Carbon
// handler reads onPress there).
var actionHotkeys struct {
	refs    map[uint32]uintptr
	onPress map[uint32]func()
}

// SetActionHotkey registers action's preset id, replacing the one registered before, or only removes it (""); onPress
// runs on a new goroutine per press. Returns the preset's name; ErrHotkeyTaken when macOS or another app has it (as
// far as launcherHotKey can tell).
func SetActionHotkey(action, id string, onPress func()) (string, error) {
	hid, ok := actionHotkeyIDs[action]
	if !ok {
		return "", fmt.Errorf("unknown hotkey action %q", action)
	}
	var k LauncherKey
	if id != "" {
		if k, ok = ActionKeyByID(action, id); !ok {
			return "", fmt.Errorf("unknown %s hotkey %q", action, id)
		}
	}
	if !loadCarbon() {
		if id == "" {
			return "", nil
		}
		return "", ErrUnsupported
	}
	var err error
	cocoa.Main(func() {
		hotkey.Lock()
		defer hotkey.Unlock()
		if actionHotkeys.refs == nil {
			actionHotkeys.refs, actionHotkeys.onPress = map[uint32]uintptr{}, map[uint32]func(){}
		}
		if ref := actionHotkeys.refs[hid]; ref != 0 {
			carbonUnregister(ref)
			delete(actionHotkeys.refs, hid)
		}
		actionHotkeys.onPress[hid] = onPress
		if id == "" {
			return
		}
		var ref uintptr
		if ref, err = launcherHotKey(k.code, k.mods, hid); err == nil {
			actionHotkeys.refs[hid] = ref
		}
	})
	if err != nil || id == "" {
		return "", err
	}
	return k.Name, nil
}
