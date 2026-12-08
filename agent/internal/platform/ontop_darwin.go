// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "orbit/internal/cocoa"

// Keep on top (PROTOCOL 20.6): the window showing a phone's screen floats above other apps' windows
// (NSFloatingWindowLevel) until the page turns it off or the window closes. Other apps in full screen (their own
// Space) still cover it.

const (
	normalWindowLevel   = 0 // NSNormalWindowLevel
	floatingWindowLevel = 3 // NSFloatingWindowLevel
)

// KeepOnTop floats the Orbit window above other windows, or makes it a normal window again, without bringing it
// forward. There is no pop-out window here: false for it, and when the Orbit window isn't open.
func KeepOnTop(popout, on bool) bool {
	if popout {
		return false
	}
	ok := false
	cocoa.Main(func() {
		if mac.window == 0 {
			return
		}
		level := int64(normalWindowLevel)
		if on {
			level = floatingWindowLevel
		}
		cocoa.Send(mac.window, "setLevel:", level)
		ok = true
	})
	return ok
}
