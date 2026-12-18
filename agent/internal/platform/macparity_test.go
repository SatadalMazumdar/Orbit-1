// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"maps"
	"testing"
)

func TestParseIoregBattery(t *testing.T) {
	out := `+-o AppleDeviceManagementHIDEventService  <class AppleDeviceManagementHIDEventService, id 0x100000a1b, registered>
    {
      "Product" = "Magic Keyboard"
      "DeviceAddress" = "a4-83-e7-12-34-56"
      "BatteryPercent" = 77
    }
+-o AppleDeviceManagementHIDEventService  <class AppleDeviceManagementHIDEventService, id 0x100000a1c, registered>
    {
      "BatteryPercent" = 40
    }
+-o AppleDeviceManagementHIDEventService  <class AppleDeviceManagementHIDEventService, id 0x100000a1d, registered>
    {
      "DeviceAddress" = "A4:83:E7:AB:CD:EF"
      "BatteryPercent" = 5
    }
`
	want := map[string]int{"bt:A483E7123456": 77, "bt:A483E7ABCDEF": 5}
	if got := parseIoregBattery(out); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseProfilerBattery(t *testing.T) {
	out := []byte(`{"SPBluetoothDataType":[{"controller_properties":{"controller_address":"11:22:33:44:55:66"},
	"device_connected":[
	 {"AirPods Pro":{"device_address":"AA:BB:CC:DD:EE:01","device_batteryLevelLeft":"80%","device_batteryLevelRight":"64%","device_batteryLevelCase":"20%"}},
	 {"Beats Flex":{"device_address":"AA:BB:CC:DD:EE:02","device_batteryLevelMain":"55%"}},
	 {"AirPods":{"device_address":"AA:BB:CC:DD:EE:03","device_batteryLevelCase":"90%"}},
	 {"Speaker":{"device_address":"AA:BB:CC:DD:EE:04"}}],
	"device_not_connected":[{"Old":{"device_address":"AA:BB:CC:DD:EE:05","device_batteryLevelMain":"10%"}}]}]}`)
	want := map[string]int{"bt:AABBCCDDEE01": 64, "bt:AABBCCDDEE02": 55, "bt:AABBCCDDEE03": 90}
	if got := parseProfilerBattery(out); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := parseProfilerBattery([]byte("not json")); len(got) != 0 {
		t.Fatalf("bad json: %v", got)
	}
}

func TestParseFocusAssertions(t *testing.T) {
	for _, c := range []struct {
		in     string
		on, ok bool
	}{
		{`{"data":[{"storeAssertionRecords":[{"assertionDetails":{"assertionDetailsModeIdentifier":"com.apple.donotdisturb.mode.default"}}]}],"header":{}}`, true, true},
		{`{"data":[{"storeAssertionRecords":[]}],"header":{}}`, false, true},
		{`{"data":[{}]}`, false, true},
		{`{"header":{}}`, false, false},
		{`nope`, false, false},
	} {
		if on, ok := parseFocusAssertions([]byte(c.in)); on != c.on || ok != c.ok {
			t.Errorf("%s: got %v %v, want %v %v", c.in, on, ok, c.on, c.ok)
		}
	}
}

func TestMacGameApp(t *testing.T) {
	for _, c := range []struct {
		cat, path string
		want      bool
	}{
		{"public.app-category.games", "/Applications/Chess.app", true},
		{"public.app-category.action-games", "", true},
		{"public.app-category.productivity", "/Applications/Pages.app", false},
		{"", "/Users/me/Library/Application Support/Steam/steamapps/common/Hades/Hades.app", true},
		{"", "/Applications/Safari.app", false},
	} {
		if got := macGameApp(c.cat, c.path); got != c.want {
			t.Errorf("%q %q: got %v", c.cat, c.path, got)
		}
	}
}

func TestMacShareExe(t *testing.T) {
	for owner, want := range map[string]string{"Google Chrome": "chrome", "zoom.us": "zoom", "Microsoft Teams": "ms-teams",
		"Microsoft Edge": "msedge", "Brave Browser": "brave", "Slack": "slack", "Firefox": "firefox", "Webex": "webex"} {
		if got := macShareExe(owner); got != want {
			t.Errorf("%q: got %q, want %q", owner, got, want)
		}
	}
	if got := shareApp("meet.google.com is sharing your screen.", macShareExe("Google Chrome")); got != "Google Chrome" {
		t.Errorf("Chrome's bar: %q", got)
	}
}
