// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"maps"
	"sync"
	"time"
)

// Battery of the Bluetooth accessories connected to this Mac. macOS has no public API for it, so it's read from what
// macOS itself shows, through two system tools (parsers in macparity.go):
//
//	ioreg -r -l -d 1 -k BatteryPercent      Magic Keyboard / Mouse / Trackpad and other HID devices (fast)
//	system_profiler -json SPBluetoothDataType  AirPods, Beats and other audio devices (left, right, case; ~1 s)
//
// Both run in the background at most once a minute, only while an accessory is connected; Accessories uses the last
// result and never waits for them. A device neither reports has no battery, as before.

const btBatteryTTL = time.Minute

var btBatt struct {
	sync.Mutex
	at      time.Time
	running bool
	levels  map[string]int // btAddrID → percent
}

// btBatteries returns the last known levels and starts a refresh when they are older than btBatteryTTL.
func btBatteries() map[string]int {
	btBatt.Lock()
	defer btBatt.Unlock()
	if !btBatt.running && (btBatt.at.IsZero() || time.Since(btBatt.at) > btBatteryTTL) {
		btBatt.running = true
		go refreshBTBatteries()
	}
	return btBatt.levels
}

func refreshBTBatteries() {
	levels := map[string]int{}
	if out, err := tool(5*time.Second, "/usr/sbin/ioreg", "-r", "-l", "-d", "1", "-k", "BatteryPercent"); err == nil {
		maps.Copy(levels, parseIoregBattery(out))
	}
	if out, err := tool(15*time.Second, "/usr/sbin/system_profiler", "-json", "SPBluetoothDataType"); err == nil {
		for id, n := range parseProfilerBattery([]byte(out)) {
			if _, ok := levels[id]; !ok { // the HID reading is the device's own, fresher one
				levels[id] = n
			}
		}
	}
	btBatt.Lock()
	btBatt.levels, btBatt.at, btBatt.running = levels, time.Now(), false
	btBatt.Unlock()
}
