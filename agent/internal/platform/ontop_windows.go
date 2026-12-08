// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import "sync"

// Keep on top (PROTOCOL 20.6): the window showing a phone's screen stays above other windows (HWND_TOPMOST) until
// the page turns it off or the window goes. Full-screen games and the secure desktop may still cover it.

const swpAsyncWindowPos = 0x4000 // the window's own thread applies it: the caller never waits on that thread

// onTop is the window kept on top, per window (0 = none). A hwnd is only compared, never used after its window went.
var onTop struct {
	sync.Mutex
	orbit, pop uintptr
}

// KeepOnTop keeps the Orbit window (or the pop-out window) above other windows, or makes it a normal window again,
// without activating it. false when that window isn't open. Non-blocking.
func KeepOnTop(popout, on bool) bool {
	var hwnd uintptr
	fly := false
	if popout {
		pop.Lock()
		defer pop.Unlock()
		hwnd = pop.hwnd
	} else {
		win.Lock()
		defer win.Unlock()
		hwnd, fly = win.hwnd, win.flyMode
	}
	if hwnd == 0 {
		return false
	}
	kept := uintptr(0)
	if on {
		kept = hwnd
	}
	onTop.Lock()
	if popout {
		onTop.pop = kept
	} else {
		onTop.orbit = kept
	}
	onTop.Unlock()
	if fly { // the tray flyout is on top anyway; raise applies the choice when it becomes the normal window
		return true
	}
	after := hwndNoTopmost
	if on {
		after = hwndTopmost
	}
	procSetWindowPos.Call(hwnd, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpAsyncWindowPos)
	return true
}

// keptOnTop: hwnd is a window KeepOnTop keeps on top (raise leaves it there).
func keptOnTop(hwnd uintptr) bool {
	onTop.Lock()
	defer onTop.Unlock()
	return hwnd != 0 && (hwnd == onTop.orbit || hwnd == onTop.pop)
}
