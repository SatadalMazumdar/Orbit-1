// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package powersave

import "testing"

// Reads this Mac's Low Power Mode (changes nothing): a Mac without it (a CI machine) reports it isn't available.
func TestMacLowPowerRead(t *testing.T) {
	lp, err := readLowPower()
	if err != nil {
		if Available() {
			t.Errorf("available without Low Power Mode: %v", err)
		}
		t.Logf("no Low Power Mode here: %v", err)
		return
	}
	if !Available() {
		t.Error("Low Power Mode is read but power saver isn't available")
	}
	back, err := DecodeLowPower(lp.Encode())
	if err != nil || back.Encode() != lp.Encode() {
		t.Errorf("%q doesn't decode back: %v", lp.Encode(), err)
	}
	t.Logf("Low Power Mode: %s", lp.Encode())
}
