// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "testing"

func TestMacPermStates(t *testing.T) {
	for _, c := range []struct {
		name string
		got  permState
		want permState
	}{
		{"notifications not determined", notificationState(0), permNotAsked},
		{"notifications denied", notificationState(1), permDenied},
		{"notifications authorized", notificationState(2), permGranted},
		{"notifications provisional", notificationState(3), permGranted},
		{"notifications future value", notificationState(9), permUnknown},
		{"bluetooth not determined", bluetoothState(0), permNotAsked},
		{"bluetooth restricted", bluetoothState(1), permDenied},
		{"bluetooth denied", bluetoothState(2), permDenied},
		{"bluetooth allowed", bluetoothState(3), permGranted},
		{"automation allowed", automationState(0), permGranted},
		{"automation denied", automationState(-1743), permDenied},
		{"automation not asked", automationState(-1744), permNotAsked},
		{"automation target not running", automationState(-600), permUnknown},
	} {
		if c.got != c.want {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestMacMajor(t *testing.T) {
	for in, want := range map[string]int{"15.1.1": 15, "14.0": 14, "26": 26, " 15.0\n": 15, "": 0, "x.1": 0} {
		if got := macMajor(in); got != want {
			t.Errorf("macMajor(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestOSPermRow(t *testing.T) {
	p := osPerm("localnet", "Local Network", "why", permUnknown, true)
	if p.Granted || !p.Unknown || !p.Optional {
		t.Errorf("unknown row = %+v", p)
	}
	if p := osPerm("notifications", "Notifications", "why", permGranted, false); !p.Granted || p.Unknown || p.Optional {
		t.Errorf("granted row = %+v", p)
	}
	if p := osPerm("bluetooth", "Bluetooth", "why", permDenied, true); p.Granted || p.Unknown {
		t.Errorf("denied row = %+v", p)
	}
}
