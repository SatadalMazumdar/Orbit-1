// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"runtime"

	"golang.org/x/sys/windows"
)

var setThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority")

// threadBelowNormal is THREAD_PRIORITY_BELOW_NORMAL.
var threadBelowNormal = int32(-1)

// catchLow runs f at below-normal priority: on its own thread, put back to normal after (a reading after a meeting:
// the live reader and the owner's own work get the processor first).
func catchLow(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	th, err := windows.GetCurrentThread()
	if err == nil {
		setThreadPriority.Call(uintptr(th), uintptr(int(threadBelowNormal)))
		defer setThreadPriority.Call(uintptr(th), 0) // THREAD_PRIORITY_NORMAL
	}
	f()
}
