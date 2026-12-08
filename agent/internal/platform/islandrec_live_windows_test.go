// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"
)

// TestLiveMeetingPills shows the real island window with the meeting pills (PROTOCOL 49.8, 49.9) in a few designs and
// takes a screenshot of each into <dir>/live-<design>-<pill>.png. It puts a window on the screen for a few seconds
// (shown in captures, unlike the island's default), so it only runs when asked:
//
//	ORBIT_LIVE_PILLS=<dir> platform.test.exe -test.run TestLiveMeetingPills
func TestLiveMeetingPills(t *testing.T) {
	dir := os.Getenv("ORBIT_LIVE_PILLS")
	if dir == "" {
		t.Skip("ORBIT_LIVE_PILLS not set")
	}
	defer func() {
		SetIslandMini(nil)
		noIslandWindow(t)
		SetIslandPrefs(DefaultIslandPrefs)
	}()
	mons, err := Monitors()
	if err != nil || len(mons) == 0 {
		t.Fatalf("monitors: %v", err)
	}
	mon := mons[0]
	for _, m := range mons {
		if m.Primary {
			mon = m
		}
	}
	for _, d := range []string{"minimal", "classic", "notch", "capsule"} {
		for _, m := range []IslandMini{testRecPill, testMeetPill} {
			p := DefaultIslandPrefs
			p.Design, p.Layout, p.InShare = d, islandDesignOf(d).Layout, true
			SetIslandPrefs(p)
			SetIslandMini(&m)
			ShowMediaIsland(nil, nil)
			time.Sleep(2 * time.Second) // it opens and settles into the pill
			var wr rect
			procGetWindowRect.Call(mw.hwnd, uintptr(unsafe.Pointer(&wr)))
			g, err := OpenScreen(mon, 1)
			if err != nil {
				t.Fatalf("screen: %v", err)
			}
			img, err := g.Grab()
			g.Close()
			if err != nil {
				t.Fatalf("grab: %v", err)
			}
			b := image.Rect(int(wr.Left)-mon.X-16, int(wr.Top)-mon.Y-8, int(wr.Right)-mon.X+16, int(wr.Bottom)-mon.Y+8).Intersect(img.Bounds())
			f, err := os.Create(filepath.Join(dir, "live-"+d+"-"+m.Text+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, img.SubImage(b))
			f.Close()
			noIslandWindow(t) // closes it
			mi.Lock()
			mi.quit = false
			mi.Unlock()
		}
	}
}
