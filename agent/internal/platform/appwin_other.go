// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package platform

// No native app windows here (appwin.go): the page shows the app in the Orbit window.

// AppWindowsNative: never here.
func AppWindowsNative() bool { return false }

// OpenAppWindow: nothing opens (false).
func OpenAppWindow(a AppWindow) bool { return false }

// SetAppWindow: no such window.
func SetAppWindow(win string, op AppWindowOp) bool { return false }
