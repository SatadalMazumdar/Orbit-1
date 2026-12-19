// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

// The desktop clock is a WebView2 window on Windows' desktop (deskclock_windows.go); elsewhere there is none yet
// (a Mac or Linux PC shows the control page in the Orbit window itself, PROTOCOL 55.5).

// DeskClockSupported: this PC can show the desktop clock.
func DeskClockSupported() bool { return false }

// ShowDeskClock shows the desktop clock (Windows only).
func ShowDeskClock(DeskClockOptions, func(key string) string) {}

// HideDeskClock takes it off the desktop.
func HideDeskClock() {}

// ResetDeskClock loads a display's page again.
func ResetDeskClock(string) {}

// DeskClockShown: it is on the desktop.
func DeskClockShown() bool { return false }

// DeskClockStatus is how it's doing.
func DeskClockStatus() DeskClockStat { return DeskClockStat{Monitors: []string{}} }
