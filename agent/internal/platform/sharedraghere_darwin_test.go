// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"orbit/internal/cocoa"
)

// byHand: ORBIT_DRAG_BY_HAND=1 runs the tests that draw on this Mac's screen and post input, with the app's loop on
// the main thread (the process needs Accessibility, as Orbit does).
var byHand = os.Getenv("ORBIT_DRAG_BY_HAND") != ""

func TestMain(m *testing.M) {
	if !byHand {
		os.Exit(m.Run())
	}
	go func() { os.Exit(m.Run()) }()
	cocoa.SetPolicy(1) // accessory: no Dock icon
	cocoa.Run()
}

// The panel catches the press ShareDragHere posts, and a drag of the file begins. Esc ends it, so nothing is
// dropped wherever the pointer happens to be.
func TestShareDragHereByHand(t *testing.T) {
	if !byHand {
		t.Skip("posts a mouse press on this Mac: ORBIT_DRAG_BY_HAND=1 runs it")
	}
	f := filepath.Join(t.TempDir(), "orbit-drag-test.txt")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(700 * time.Millisecond)
	old := shareHereHeld
	shareHereHeld = func() bool { return time.Now().Before(until) }
	defer func() { shareHereHeld = old }()
	start := time.Now()
	err := ShareDragHere([]string{f})
	if err == nil {
		time.Sleep(150 * time.Millisecond)
		ShareDragCancel()
		time.Sleep(100 * time.Millisecond)
	}
	if p, ok := pointerLocation(); ok { // the posted press comes up again, whatever took it
		if ev := cg.mouseEv(0, evLeftUp, p, 0); ev != 0 {
			cg.post(0, ev)
			cg.cfRelease(ev)
		}
	}
	if err != nil {
		t.Fatalf("no drag began: %v", err)
	}
	t.Logf("the drag began %s after the call", time.Since(start).Round(time.Millisecond))
}
