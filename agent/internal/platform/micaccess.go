// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// What the OS answers about Orbit using the microphone (MicAccess), for voice's one-click setup (PROTOCOL 49.1): it
// asks macOS's question itself when it was never asked, and shows the button to System Settings once it was turned
// down.
const (
	MicGranted  = "granted"
	MicNotAsked = "notAsked" // macOS: never asked; AskMicAccess shows its prompt
	MicDenied   = "denied"   // turned off: only System Settings (or Windows' Settings) can turn it on
	MicUnknown  = "unknown"  // the OS doesn't say
)
