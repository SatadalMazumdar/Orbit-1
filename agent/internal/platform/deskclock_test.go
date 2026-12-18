// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "testing"

func TestDeskRect(t *testing.T) {
	d := ControlDisplay{ID: `\\.\DISPLAY2`, X: -1920, Y: 0, W: 1920, H: 1080}
	if x, y, w, h := deskRect(d, "full", ""); x != -1920 || y != 0 || w != 1920 || h != 1080 {
		t.Fatalf("full: %d %d %d %d", x, y, w, h)
	}
	for _, p := range DeskPlaces[1:] {
		x, y, w, h := deskRect(d, p, "medium")
		if x < d.X || y < d.Y || x+w > d.X+d.W || y+h > d.Y+d.H {
			t.Errorf("%s: %d %d %d %d outside the display", p, x, y, w, h)
		}
		if w != 460 || h != 193 {
			t.Errorf("%s: size %dx%d", p, w, h)
		}
	}
	xl, _, _, _ := deskRect(d, "top-left", "small")
	xr, _, _, _ := deskRect(d, "top-right", "small")
	_, yt, _, _ := deskRect(d, "top-left", "small")
	_, yb, _, _ := deskRect(d, "bottom-left", "small")
	if xl >= xr || yt >= yb {
		t.Fatalf("corners: left %d right %d top %d bottom %d", xl, xr, yt, yb)
	}
	if _, _, w, _ := deskRect(ControlDisplay{W: 800, H: 600}, "top-left", "small"); w != 280 {
		t.Fatalf("small display: width %d, want the 280 px floor", w)
	}
}

func TestDeskMonitors(t *testing.T) {
	ds := []ControlDisplay{{ID: "A", Primary: true}, {ID: "B"}, {ID: "C"}}
	if got := deskMonitors(ds, ""); len(got) != 1 || got[0].ID != "A" {
		t.Fatalf("main: %v", got)
	}
	if got := deskMonitors(ds, "all"); len(got) != 3 {
		t.Fatalf("all: %v", got)
	}
	if got := deskMonitors(ds, "C"); len(got) != 1 || got[0].ID != "C" {
		t.Fatalf("named: %v", got)
	}
	if got := deskMonitors(ds, "Z"); len(got) != 0 {
		t.Fatalf("away: %v", got)
	}
}
