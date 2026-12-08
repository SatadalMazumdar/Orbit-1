// SPDX-License-Identifier: GPL-3.0-or-later

package server

// btRadioOffReason is why Bluetooth doesn't serve while the radio is off, with where to turn it on.
func btRadioOffReason() string {
	if goos == "darwin" {
		return "Bluetooth is turned off on this Mac (System Settings → Bluetooth)"
	}
	return "Bluetooth is turned off on this PC (Windows Settings → Bluetooth & devices)"
}
