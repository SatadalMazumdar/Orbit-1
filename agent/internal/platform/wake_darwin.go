// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// WakeDisplay turns the display back on after ActScreenOff: caffeinate -u declares the user active for a moment.
func WakeDisplay() error {
	_, err := tool(toolWait, "/usr/bin/caffeinate", "-u", "-t", "1")
	return err
}
