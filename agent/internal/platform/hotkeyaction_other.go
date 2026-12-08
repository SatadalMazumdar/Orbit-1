// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package platform

// No global shortcuts on this platform (hotkeyaction.go).

var ActionKeys map[string][]LauncherKey

func SetActionHotkey(action, id string, onPress func()) (string, error) {
	if id == "" {
		return "", nil
	}
	return "", ErrUnsupported
}
