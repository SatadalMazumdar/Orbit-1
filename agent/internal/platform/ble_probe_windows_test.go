// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestBLEProbe listens to BLE advertisements for 8 s and prints each sender's RSSI, marking the paired devices.
// Passive and read-only. Run on real hardware with
//
//	ORBIT_PROBE=1 orbit-probe.test.exe -test.run TestBLEProbe -test.v
func TestBLEProbe(t *testing.T) {
	if os.Getenv("ORBIT_PROBE") != "1" {
		t.Skip("set ORBIT_PROBE=1 to probe this machine")
	}
	ctx := context.Background()
	paired, err := PairedBluetooth(ctx)
	t.Logf("paired: %d err=%v", len(paired), err)
	names := map[string]string{}
	for _, d := range paired {
		names[strings.TrimPrefix(d.ID, "bt:")] = d.Name
		t.Logf("  %s %q connected=%v", d.ID, d.Name, d.Connected)
	}
	start := time.Now()
	r, err := BLERSSI(ctx, 8*time.Second)
	t.Logf("BLERSSI: %d senders err=%v (%v)", len(r), err, time.Since(start).Round(time.Millisecond))
	for a, v := range r {
		med, _ := RSSIMedian(v)
		t.Logf("  %s n=%-3d median=%-4d %s", a, len(v), med, names[a])
	}
}
