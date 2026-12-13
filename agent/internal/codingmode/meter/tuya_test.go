// SPDX-License-Identifier: GPL-3.0-or-later

package meter

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPowerOf(t *testing.T) {
	r, err := PowerOf(map[string]any{"1": true, "17": 3.0, "18": 412.0, "19": 962.0, "20": 2301.0})
	if err != nil || r.Watts != 96.2 || *r.Amps != 0.412 || *r.Volts != 230.1 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := PowerOf(map[string]any{"19": "150"}); err != nil || r.Watts != 15 || r.Volts != nil {
		t.Errorf("string: %+v %v", r, err)
	}
	if r, err := PowerOf(map[string]any{"1": true, "5": 1200.0, "6": 2300.0}); err != nil || r.Watts != 120 {
		t.Errorf("old layout: %+v %v", r, err)
	}
	if _, err := PowerOf(map[string]any{"1": true}); !errors.Is(err, ErrNoPower) {
		t.Errorf("no power: %v", err)
	}
}

func TestCheckSaysPlug(t *testing.T) {
	err := Settings{DeviceID: "bf0123456789abcdefgh", LocalKey: "0123456789abcdef", Version: "3.3"}.Check() // forge:allow-secret (made-up test key)
	if err == nil || !strings.Contains(err.Error(), "plug") {
		t.Errorf("check: %v", err)
	}
	if _, err := Read(context.Background(), Settings{DeviceID: "x", LocalKey: "0123456789abcdef", Version: "3.3"}); err == nil || strings.Contains(err.Error(), "0123456789abcdef") { // forge:allow-secret
		t.Errorf("read: %v", err)
	}
}
