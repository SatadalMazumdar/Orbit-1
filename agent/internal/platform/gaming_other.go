// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package platform

// GameRunning: full-screen games are only noticed on Windows and macOS; elsewhere gaming mode is switched on by hand.
func GameRunning() bool { return false }
