// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin

package platform

import (
	"os"
	"path/filepath"
	"sync/atomic"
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

// Every screen of this Mac goes two steps down and back up, the way each can be changed.
func TestScreenBrightByHand(t *testing.T) {
	if !byHand {
		t.Skip("changes this Mac's screens: ORBIT_DRAG_BY_HAND=1 runs it")
	}
	if err := loadBright(); err != nil {
		t.Fatal(err)
	}
	var ids [16]uint32
	var n uint32
	if e := cg.activeList(uint32(len(ids)), &ids[0], &n); e != 0 || n == 0 {
		t.Fatalf("no displays (%d)", e)
	}
	for _, id := range ids[:n] {
		down, err := macBrightStep(id, -2)
		if err != nil {
			t.Errorf("display %d: %v", id, err)
			continue
		}
		time.Sleep(600 * time.Millisecond)
		up, err := macBrightStep(id, 2)
		if err != nil {
			t.Errorf("display %d, back up: %v", id, err)
			continue
		}
		t.Logf("display %d %q by %q: down to %.3f, back to %.3f", id, down.Screen, down.How, down.Level, up.Level)
		if down.Level >= up.Level {
			t.Errorf("display %d didn't get darker and brighter again", id)
		}
	}
}

// A brightness key press, posted the way a keyboard's arrives, reaches the watch with its direction and is taken
// (so no screen changes); with the watch saying no, it would pass.
func TestBrightKeysByHand(t *testing.T) {
	if !byHand {
		t.Skip("posts brightness keys on this Mac: ORBIT_DRAG_BY_HAND=1 runs it")
	}
	var ups, downs atomic.Int32
	stop, err := WatchBrightKeys(func(up bool) bool {
		if up {
			ups.Add(1)
		} else {
			downs.Add(1)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for i := 0; i < 50 && macBrightKeysCur.Load().port.Load() == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if macBrightKeysCur.Load().port.Load() == 0 {
		t.Fatal("macOS gave no tap (Accessibility)")
	}
	press := func(key int) {
		for _, state := range []int{nxKeyDown, 0x0B} {
			cocoa.Main(func() {
				e := cocoa.Send(cocoa.Class("NSEvent"), "otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:",
					uint64(evSystemDefined), cocoa.Point{}, uint64(state<<8), float64(0), 0, cocoa.ID(0), int16(sysSubtypeAuxKeys), key<<16|state<<8, -1)
				if ev := cocoa.Get[uintptr](e, "CGEvent"); ev != 0 {
					cg.post(0, ev)
				}
			})
			time.Sleep(60 * time.Millisecond)
		}
	}
	press(nxBrightnessDown)
	press(nxBrightnessDown)
	press(nxBrightnessUp)
	time.Sleep(300 * time.Millisecond)
	if ups.Load() != 1 || downs.Load() != 2 {
		t.Fatalf("the watch saw %d up and %d down, want 1 and 2", ups.Load(), downs.Load())
	}
}
