// SPDX-License-Identifier: GPL-3.0-or-later

package orbitsaver

import "time"

// The background scans Orbit power saver slows down, and by how much. Each stays useful: a device that goes offline
// still shows within a few minutes, a battery still warns before it's empty.
const (
	ScanDiscovery = "discovery" // Tailscale peers and other PCs' status (registry discover / poll / manual probes)
	ScanBattery   = "battery"   // this PC's battery (charge limit, the battery rule)
	ScanBluetooth = "bluetooth" // this PC's Bluetooth accessories
	ScanWalkAway  = "walkaway"  // the walk-away lock's Bluetooth signal
	ScanHogs      = "hogs"      // the power hog watchdog's samples of the processes (Coding mode)
	ScanLocation  = "location"  // where the PC is, for left-behind accessories
)

// factors: how many times longer each scan waits while the mode is on.
var factors = map[string]int{
	ScanDiscovery: 4, // 30 s → 2 min, polls 20 s → 80 s
	ScanBattery:   5, // 1 min → 5 min
	ScanBluetooth: 4, // 90 s → 6 min
	ScanWalkAway:  3, // 10 s → 30 s
	ScanHogs:      3, // 1 min → 3 min
	ScanLocation:  2, // 30 min → 1 h
}

// Factor is how many times longer scan waits while the mode is on (1 for a scan it doesn't slow).
func Factor(scan string) int {
	if f, ok := factors[scan]; ok {
		return f
	}
	return 1
}

// Interval is how long scan waits between rounds: base normally, Factor(scan) times base while on.
func Interval(scan string, base time.Duration, on bool) time.Duration {
	if !on {
		return base
	}
	return base * time.Duration(Factor(scan))
}

// Scans lists every scan the mode slows, for Settings: id, base and the interval while on are computed by the caller.
func Scans() []string {
	return []string{ScanDiscovery, ScanBattery, ScanBluetooth, ScanWalkAway, ScanHogs, ScanLocation}
}
