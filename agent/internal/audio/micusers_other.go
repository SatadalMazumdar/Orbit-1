// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package audio

// MicUsers lists the processes capturing from a microphone: Windows and macOS only.
func MicUsers(ids ...string) ([]MicUser, error) { return nil, nil }
