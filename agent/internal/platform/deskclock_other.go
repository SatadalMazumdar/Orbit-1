// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

// The desktop clock is drawn into Windows' desktop layer (deskclock_windows.go); elsewhere there is none yet.

// DeskClockSupported: this PC can show the desktop clock.
func DeskClockSupported() bool { return false }

// ShowDeskClock shows the desktop clock (Windows only).
func ShowDeskClock(DeskClockOptions) {}

// HideDeskClock takes it off the desktop.
func HideDeskClock() {}

// DeskClockShown: it is on the desktop.
func DeskClockShown() bool { return false }

// DeskClockStatus is how it's doing.
func DeskClockStatus() DeskClockStat { return DeskClockStat{Monitors: []string{}} }

// SetDeskMusic gives the music mode what to draw.
func SetDeskMusic(*DeskMusic) {}
