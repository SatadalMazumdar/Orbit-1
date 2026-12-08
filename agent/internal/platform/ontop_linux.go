// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// KeepOnTop: the dashboard is a browser window here (window_linux.go), which Orbit can't keep on top (X11 window
// managers and Wayland compositors each decide that; Wayland lets no app do it). false: the page shows no button.
func KeepOnTop(popout, on bool) bool { return false }
