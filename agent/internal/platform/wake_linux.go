// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// WakeDisplay turns the monitors back on after ActScreenOff (X11 with xset; elsewhere the next input does it).
func WakeDisplay() error {
	if sessionKind() == SessionX11 && have("xset") {
		_, err := tool(toolWait, "xset", "dpms", "force", "on")
		return err
	}
	return ErrUnsupported
}
