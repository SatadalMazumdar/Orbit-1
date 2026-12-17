// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import "sync/atomic"

// wmSaverViews (WM_APP+71, the Orbit window): Orbit power saver went on or off; look whether the page should pause.
const wmSaverViews = 0x8000 + 71

// saverViews: Orbit power saver is on, so the Orbit window's web view stops rendering while the window is minimised.
var saverViews atomic.Bool

// SuspendHiddenWebViews pauses the Orbit window's web view (WebView2 IsVisible off: no rendering, timers throttled)
// while the window is minimised, on is Orbit power saver (PROTOCOL 18); it renders again when restored, or at once
// when the mode goes off. The tray flyout already does this whenever it hides. Non-blocking.
func SuspendHiddenWebViews(on bool) {
	saverViews.Store(on)
	win.Lock()
	h := win.hwnd
	win.Unlock()
	if h != 0 {
		procPostMessageW.Call(h, wmSaverViews, 0, 0)
	}
}

// saverViewsStep hides or shows the page as the mode and the window's state say (the window's thread). Only a
// minimised window is paused: restoring it always sends WM_SIZE, which brings the page back.
func (w *webWindow) saverViewsStep(hwnd uintptr) {
	if w == nil || w.c == nil || w.embedding || w.flyout {
		return
	}
	ic, _, _ := procIsIconic.Call(hwnd)
	hide := saverViews.Load() && ic != 0
	switch {
	case hide && !w.saverHid:
		w.c.Hide()
		w.saverHid = true
	case !hide && w.saverHid:
		w.c.Show()
		w.saverHid = false
	}
}
