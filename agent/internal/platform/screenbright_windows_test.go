// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"os"
	"testing"
	"time"
)

// The monitor under the pointer goes two steps down and back up (ORBIT_BRIGHT_BY_HAND=1, in the signed-in session:
// a service's session has no monitors).
func TestScreenBrightByHand(t *testing.T) {
	if os.Getenv("ORBIT_BRIGHT_BY_HAND") == "" {
		t.Skip("changes this PC's monitor: ORBIT_BRIGHT_BY_HAND=1 runs it")
	}
	down, err := ScreenBrightStep(-2)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	up, err := ScreenBrightStep(2)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%q by %q: down to %.2f, back to %.2f", down.Screen, down.How, down.Level, up.Level)
	if down.Level >= up.Level {
		t.Error("the monitor didn't get darker and brighter again")
	}
}
