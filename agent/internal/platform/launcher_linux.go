// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// The quick launcher on Linux (launcher.go): the global hotkey only. There is no launcher window of Orbit's own
// (no web view), so OpenLauncher answers false and the caller brings up the Orbit window with its command palette
// (cmd/orbit/gui.go). The hotkey: an X11 passive grab on an X11 session, the GlobalShortcuts portal on Wayland
// (hotkey_linux.go).
//
// Presets, in fallback order. Alt+Space is the window menu on GNOME and KRunner on Plasma: on X11 the window
// manager's grab makes Orbit's fail (BadAccess) and the next preset is used. Super+Space is GNOME's input-source
// switch, so it isn't offered.
var LauncherKeys = []LauncherKey{
	{ID: "alt+space", Name: "Alt+Space", mods: xkMod1, code: xkSpace},
	{ID: "ctrl+alt+space", Name: "Ctrl+Alt+Space", mods: xkCtrl | xkMod1, code: xkSpace},
	{ID: "super+shift+k", Name: "Super+Shift+K", mods: xkMod4 | xkShift, code: xkK},
	{ID: "ctrl+shift+space", Name: "Ctrl+Shift+Space", mods: xkCtrl | xkShift, code: xkSpace},
}

func OpenLauncher(launch func() string) bool { return false }
func HideLauncher()                          {}
func SizeLauncher(h int)                     {}
func HoldLauncher(on bool)                   {}
func FreeLauncher()                          {}
