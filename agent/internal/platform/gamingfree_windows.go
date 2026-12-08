// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import "golang.org/x/sys/windows"

var procSetProcessWorkingSetSize = kernel32.NewProc("SetProcessWorkingSetSize")

// FreeHiddenWebViews frees the web views nobody is looking at (gaming mode, docs/NOTES.md 6): the tray flyout while
// it is hidden and the quick launcher while it is hidden, as their idle timers would after a while. Each opens again
// on demand, loading afresh. A window that shows, the Orbit window and the pop-out stay. Non-blocking.
func FreeHiddenWebViews() {
	win.Lock()
	if win.hwnd != 0 && win.flyMode && !win.flyShow {
		procPostMessageW.Call(win.hwnd, wmTimer, idFlyIdle, 0) // the window checks again that it is hidden
	}
	win.Unlock()
	lnch.Lock()
	if lnch.hwnd != 0 && !lnch.show {
		procPostMessageW.Call(lnch.hwnd, wmTimer, idLauncherIdle, 0) // the same: freed only while it is hidden
	}
	lnch.Unlock()
}

// TrimMemory gives the pages of Orbit's own process that it isn't using back to Windows (SetProcessWorkingSetSize
// with -1, -1: the working set is emptied; pages come back as they are touched). Only this process.
func TrimMemory() {
	procSetProcessWorkingSetSize.Call(uintptr(windows.CurrentProcess()), ^uintptr(0), ^uintptr(0))
}
