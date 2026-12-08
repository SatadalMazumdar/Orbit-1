// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !darwin

package voice

// clearQuarantine: only macOS marks downloads (quarantine_darwin.go).
func clearQuarantine(string) {}
