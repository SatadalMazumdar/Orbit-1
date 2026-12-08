// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !darwin

package platform

import "slices"

// MicAccess is the OSPerms row "mic" (Windows' microphone switches for desktop apps); unknown without one.
func MicAccess() string {
	perms := OSPerms()
	i := slices.IndexFunc(perms, func(p OSPerm) bool { return p.ID == "mic" })
	switch {
	case i < 0:
		return MicUnknown
	case perms[i].Granted:
		return MicGranted
	}
	return MicDenied
}

// AskMicAccess: Windows has no prompt for desktop apps (its switches are in Settings).
func AskMicAccess() {}
