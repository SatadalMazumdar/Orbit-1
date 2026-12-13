// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package codingmode

import "os/exec"

// The Mac has no plan values to write without admin and no efficiency mode: Coding mode keeps it awake
// (platform.SetSystemAwake, caffeinate -s) and turns the display off after the idle time itself (Engine.ScreenTick).
// Everything else reports "Windows only".
func init() {
	sysPower = Power{ScreenOff: func() error { return exec.Command("/usr/bin/pmset", "displaysleepnow").Run() }}
}
