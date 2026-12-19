// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// Pure parts of the Mac's accessory batteries (btbattery_darwin.go), Focus (dnd_darwin.go), game and screen-share
// detection (gaming_darwin.go, sharedetect_darwin.go): reading ioreg, system_profiler and Focus's Assertions.json,
// and a few name rules. No macOS calls here, so the tests run on any OS.

import (
	"encoding/json"
	"strconv"
	"strings"
)

// parseIoregBattery reads `ioreg -r -l -d 1 -k BatteryPercent`: one object per Bluetooth HID device that reports
// its battery (Magic Keyboard, Mouse, Trackpad, some game controllers):
//
//	+-o AppleDeviceManagementHIDEventService  <class AppleDeviceManagementHIDEventService, …>
//	    {
//	      "DeviceAddress" = "a4-83-e7-12-34-56"
//	      "BatteryPercent" = 77
//	    }
//
// The result maps the device's id (btAddrID) to its level; objects without an address or level are skipped.
func parseIoregBattery(out string) map[string]int {
	levels := map[string]int{}
	id, level := "", -1
	flush := func() {
		if id != "" && level >= 0 && level <= 100 {
			levels[id] = level
		}
		id, level = "", -1
	}
	for line := range strings.Lines(out) {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "+-o ") {
			flush()
			continue
		}
		k, v, ok := strings.Cut(t, " = ")
		if !ok {
			continue
		}
		switch strings.Trim(k, `"`) {
		case "DeviceAddress":
			id = btAddrID(strings.Trim(v, `"`))
		case "BatteryPercent":
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				level = n
			}
		}
	}
	flush()
	return levels
}

// parseProfilerBattery reads `system_profiler -json SPBluetoothDataType`'s connected devices: AirPods and Beats
// report device_batteryLevelLeft / Right / Case, other accessories device_batteryLevelMain ("80%"). An earbud pair
// reports its lower bud (the one that runs out first); the case alone counts only when no bud is out of it.
func parseProfilerBattery(out []byte) map[string]int {
	var doc struct {
		Controllers []struct {
			Connected []map[string]map[string]any `json:"device_connected"`
		} `json:"SPBluetoothDataType"`
	}
	levels := map[string]int{}
	if json.Unmarshal(out, &doc) != nil {
		return levels
	}
	pct := func(m map[string]any, k string) int {
		s, _ := m[k].(string)
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%")))
		if err != nil || n < 0 || n > 100 {
			return -1
		}
		return n
	}
	for _, c := range doc.Controllers {
		for _, entry := range c.Connected {
			for _, d := range entry {
				addr, _ := d["device_address"].(string)
				id := btAddrID(addr)
				if id == "" {
					continue
				}
				level := pct(d, "device_batteryLevelMain")
				for _, k := range []string{"device_batteryLevelLeft", "device_batteryLevelRight"} {
					if n := pct(d, k); n >= 0 && (level < 0 || n < level) {
						level = n
					}
				}
				if level < 0 {
					level = pct(d, "device_batteryLevelCase")
				}
				if level >= 0 {
					levels[id] = level
				}
			}
		}
	}
	return levels
}

// parseFocusAssertions reads ~/Library/DoNotDisturb/DB/Assertions.json, where macOS keeps the Focus turned on by
// hand (Control Centre, a shortcut, another Apple device): a non-empty storeAssertionRecords means a Focus is on.
// ok is false when the file isn't the expected shape. Focus that a schedule turns on isn't recorded there.
func parseFocusAssertions(b []byte) (on, ok bool) {
	var doc struct {
		Data []struct {
			Records []json.RawMessage `json:"storeAssertionRecords"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &doc) != nil || doc.Data == nil {
		return false, false
	}
	for _, d := range doc.Data {
		if len(d.Records) > 0 {
			return true, true
		}
	}
	return false, true
}

// macGameApp: an app's Info.plist category (LSApplicationCategoryType) or install place says it is a game — the
// Games category and its sub-categories ("public.app-category.action-games", …), or a Steam library folder.
func macGameApp(category, path string) bool {
	c := strings.ToLower(category)
	if c == "public.app-category.games" || strings.HasPrefix(c, "public.app-category.") && strings.HasSuffix(c, "-games") {
		return true
	}
	return strings.Contains(strings.ToLower(path), "/steamapps/common/")
}

// macShareExe maps a Mac app's name (the window owner CGWindowList reports) to the key shareApp knows its Windows
// executable by ("Google Chrome" → "chrome"); the lowercased name when there is none.
func macShareExe(owner string) string {
	o := strings.ToLower(strings.TrimSpace(owner))
	switch {
	case o == "google chrome" || strings.HasPrefix(o, "google chrome "):
		return "chrome"
	case strings.HasPrefix(o, "microsoft edge"):
		return "msedge"
	case strings.HasPrefix(o, "brave browser"):
		return "brave"
	case o == "zoom.us" || o == "zoom":
		return "zoom"
	case strings.HasPrefix(o, "microsoft teams") || o == "msteams":
		return "ms-teams"
	case strings.Contains(o, "webex"):
		return "webex"
	}
	return o
}
