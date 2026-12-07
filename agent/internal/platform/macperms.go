// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// What macOS's privacy checks answer, mapped to one state (osperms_darwin.go and privacy_darwin.go ask; these are
// pure, so the tests run on any OS).

import (
	"strconv"
	"strings"
)

// permState is one macOS privacy permission's state as Orbit can see it.
type permState int

const (
	permUnknown  permState = iota // macOS doesn't say (or the check isn't available on this macOS)
	permNotAsked                  // never asked: the button shows macOS's prompt
	permDenied                    // turned off: the button opens System Settings
	permGranted
)

// notificationState maps UNNotificationSettings.authorizationStatus (UNAuthorizationStatus).
func notificationState(status int64) permState {
	switch status {
	case 0: // notDetermined
		return permNotAsked
	case 1: // denied
		return permDenied
	case 2, 3, 4: // authorized, provisional, ephemeral
		return permGranted
	}
	return permUnknown
}

// bluetoothState maps +[CBManager authorization] (CBManagerAuthorization).
func bluetoothState(auth int64) permState {
	switch auth {
	case 0: // notDetermined
		return permNotAsked
	case 1, 2: // restricted, denied
		return permDenied
	case 3: // allowedAlways
		return permGranted
	}
	return permUnknown
}

// automationState maps AEDeterminePermissionToAutomateTarget's answer (asked without a prompt).
func automationState(status int32) permState {
	switch status {
	case 0: // noErr
		return permGranted
	case -1743: // errAEEventNotPermitted
		return permDenied
	case -1744: // errAEEventWouldRequireUserConsent
		return permNotAsked
	}
	return permUnknown // -600 procNotFound: System Events isn't running, so macOS can't tell
}

// macMajor is the major version of a macOS product version ("15.1.1" → 15), 0 when unreadable.
func macMajor(productVersion string) int {
	s, _, _ := strings.Cut(strings.TrimSpace(productVersion), ".")
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// osPerm builds the row for a permission in state st.
func osPerm(id, label, why string, st permState, optional bool) OSPerm {
	return OSPerm{ID: id, Label: label, Why: why, Granted: st == permGranted, Unknown: st == permUnknown, Optional: optional}
}
