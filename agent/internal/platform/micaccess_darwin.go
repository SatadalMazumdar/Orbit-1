// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// MicAccess is the Microphone permission's state (micperm_darwin.go); checking never shows a prompt.
func MicAccess() string {
	switch micPerm() {
	case permGranted:
		return MicGranted
	case permNotAsked:
		return MicNotAsked
	case permDenied:
		return MicDenied
	}
	return MicUnknown
}

// AskMicAccess shows macOS's microphone prompt (only while Orbit was never answered); MicAccess changes once the
// user answers.
func AskMicAccess() { askMic() }
