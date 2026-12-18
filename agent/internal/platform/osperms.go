// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// OSPerm is one operating-system privacy permission Orbit needs on this computer (macOS: Accessibility, Screen
// Recording, Notifications, Automation, Bluetooth, Local Network; Windows: microphone for desktop apps,
// notifications) and whether the OS grants it now (Settings → Permissions, the first page of first-run setup).
type OSPerm struct {
	ID      string `json:"id"`      // accessibility | screen | notifications | automation | bluetooth | localnet | mic | fulldisk
	Label   string `json:"label"`   // as System Settings names it
	Why     string `json:"why"`     // what it enables, one short line
	Granted bool   `json:"granted"` // false: Orbit asks once per run; the user turns it on in System Settings
	// Unknown: the OS doesn't let Orbit read it (macOS Local Network); Granted is false and the button opens the
	// settings page where the user can see it.
	Unknown bool `json:"unknown,omitempty"`
	// Optional: only extras need it (Bluetooth accessories, shut down from a phone): setup doesn't count it.
	Optional bool `json:"optional,omitempty"`
}
