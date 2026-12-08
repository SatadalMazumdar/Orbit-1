// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import "fmt"

// The meeting shortcuts' presets on Windows (hotkeyaction.go). Ctrl+Alt+M / R alone would take characters away on
// keyboards where AltGr (Ctrl+Alt) types them (µ on a German one), the Game Bar has Win+Alt+M and Win+Alt+R, and
// Win+Ctrl+M is often taken, so none of them is offered.
var ActionKeys = map[string][]LauncherKey{
	HotkeyMeeting: {
		{ID: "ctrl+alt+shift+m", Name: "Ctrl+Alt+Shift+M", mods: modCtrl | modAlt | modShift, code: vkM},
		{ID: "win+ctrl+shift+m", Name: "Win+Ctrl+Shift+M", mods: modWin | modCtrl | modShift, code: vkM},
	},
	HotkeyRecord: {
		{ID: "ctrl+alt+shift+r", Name: "Ctrl+Alt+Shift+R", mods: modCtrl | modAlt | modShift, code: vkR},
		{ID: "win+ctrl+shift+r", Name: "Win+Ctrl+Shift+R", mods: modWin | modCtrl | modShift, code: vkR},
	},
}

const (
	vkM = 0x4D
	vkR = 0x52
)

// actionHotkeyIDs are the actions' RegisterHotKey ids on the hotkey thread (1 and 2 are the flyout's and the
// launcher's).
var actionHotkeyIDs = map[string]uintptr{HotkeyMeeting: 3, HotkeyRecord: 4}

// SetActionHotkey registers action's preset id ("" = unregister); onPress runs on a new goroutine per press. A key
// registered before for action is unregistered first (also when the new one turns out taken). Returns the preset's
// name; ErrHotkeyTaken when another app has it.
func SetActionHotkey(action, id string, onPress func()) (string, error) {
	hid, ok := actionHotkeyIDs[action]
	if !ok {
		return "", fmt.Errorf("unknown hotkey action %q", action)
	}
	req := hotkeyReq{id: hid}
	var k LauncherKey
	if id != "" {
		if k, ok = ActionKeyByID(action, id); !ok {
			return "", fmt.Errorf("unknown %s hotkey %q", action, id)
		}
		req.on, req.mods, req.code = true, k.mods, k.code
	}
	hotkey.req.Lock()
	defer hotkey.req.Unlock()
	if err := hotkeyCtl(req, onPress); err != nil || id == "" {
		return "", err
	}
	return k.Name, nil
}
