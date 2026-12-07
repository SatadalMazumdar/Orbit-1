// SPDX-License-Identifier: GPL-3.0-or-later

package audio

// MicUser is a process capturing from a microphone (MicUsers, Windows).
type MicUser struct {
	PID uint32
	Exe string // its program's file name ("Zoom.exe"; "" when it can't be read)
}
