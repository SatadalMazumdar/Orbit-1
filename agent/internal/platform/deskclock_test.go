// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"testing"

	"orbit/internal/music"
)

func TestPickDeskLayer24H2(t *testing.T) {
	tops := []deskWindow{
		{hwnd: 1, class: "Chrome_WidgetWin_1"},
		{hwnd: 2, class: "Shell_TrayWnd"},
		{hwnd: 3, class: "Progman", children: []deskWindow{{hwnd: 4, class: "SHELLDLL_DefView"}, {hwnd: 5, class: "WorkerW"}}},
	}
	got, ok := pickDeskLayer(tops)
	if !ok || got.parent != 3 || got.below != 4 || got.layer != "progman" {
		t.Fatalf("24H2: %+v %v", got, ok)
	}
}

func TestPickDeskLayerClassic(t *testing.T) {
	tops := []deskWindow{
		{hwnd: 1, class: "Notepad"},
		{hwnd: 7, class: "WorkerW"}, // an empty one in front: not it
		{hwnd: 8, class: "WorkerW", children: []deskWindow{{hwnd: 9, class: "SHELLDLL_DefView"}}},
		{hwnd: 10, class: "Button"},
		{hwnd: 11, class: "WorkerW"}, // the wallpaper's, behind the icons
		{hwnd: 12, class: "Progman"},
	}
	got, ok := pickDeskLayer(tops)
	if !ok || got.parent != 11 || got.below != 0 || got.layer != "workerw" {
		t.Fatalf("classic: %+v %v", got, ok)
	}
}

func TestPickDeskLayerIconsStillInProgman(t *testing.T) {
	// classic Windows before the split: Progman holds the icons, a WorkerW behind it takes the clock
	tops := []deskWindow{
		{hwnd: 3, class: "Progman", children: []deskWindow{{hwnd: 4, class: "SHELLDLL_DefView"}}},
		{hwnd: 5, class: "WorkerW"},
	}
	if got, ok := pickDeskLayer(tops); !ok || got.parent != 5 {
		t.Fatalf("%+v %v", got, ok)
	}
}

func TestPickDeskLayerNone(t *testing.T) {
	if _, ok := pickDeskLayer([]deskWindow{{hwnd: 1, class: "Notepad"}, {hwnd: 3, class: "Progman"}}); ok {
		t.Fatal("found a layer without the icons' window")
	}
	if _, ok := pickDeskLayer(nil); ok {
		t.Fatal("found a layer in nothing")
	}
}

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

func TestDeskLayoutInside(t *testing.T) {
	roleSets := [][]string{nil, {music.RoleCaptions}, {music.RoleVisualizer}, {music.RoleNowPlaying},
		{music.RoleCaptions, music.RoleNowPlaying}, {music.RoleCaptions, music.RoleVisualizer, music.RoleNowPlaying}}
	for _, size := range [][2]int{{1920, 1080}, {3840, 2160}, {1080, 1920}, {460, 193}} {
		for _, corner := range []bool{false, true} {
			for _, playing := range []bool{false, true} {
				for _, roles := range roleSets {
					boxes := deskLayout(size[0], size[1], corner, playing, roles)
					if len(boxes) == 0 || boxes[0].kind != "clock" {
						t.Fatalf("%v corner=%v playing=%v roles=%v: %+v", size, corner, playing, roles, boxes)
					}
					for i, b := range boxes {
						if b.X < 0 || b.Y < 0 || b.W <= 0 || b.H <= 0 || b.X+b.W > size[0] || b.Y+b.H > size[1] {
							t.Errorf("%v %v %v %v: %+v outside", size, corner, playing, roles, b)
						}
						for _, o := range boxes[i+1:] {
							if b.X < o.X+o.W && o.X < b.X+b.W && b.Y < o.Y+o.H && o.Y < b.Y+b.H {
								t.Errorf("%v %v %v %v: %s and %s overlap", size, corner, playing, roles, b.kind, o.kind)
							}
						}
					}
				}
			}
		}
	}
}

func TestDeskLayoutRoles(t *testing.T) {
	kinds := func(bs []deskBox) map[string]bool {
		m := map[string]bool{}
		for _, b := range bs {
			m[b.kind] = true
		}
		return m
	}
	if k := kinds(deskLayout(1920, 1080, false, true, []string{music.RoleVisualizer})); !k["bars"] || k["captions"] || k["nowplaying"] {
		t.Fatalf("visualizer only: %v", k)
	}
	if k := kinds(deskLayout(1920, 1080, false, true, nil)); !k["bars"] || !k["captions"] || !k["nowplaying"] {
		t.Fatalf("one screen: %v", k)
	}
	if k := kinds(deskLayout(1920, 1080, false, false, nil)); len(k) != 1 || !k["clock"] {
		t.Fatalf("no music: %v", k)
	}
}

func TestThemes(t *testing.T) {
	for _, m := range append([]string{""}, music.Moods...) {
		if _, ok := deskThemes[m]; !ok {
			t.Fatalf("no theme for %q", m)
		}
	}
	a, b := themeFor(music.Calm), themeFor(music.Energetic)
	if got := lerpTheme(a, b, 0); got.bg != a.bg || got.accent != a.accent {
		t.Fatal("lerp at 0")
	}
	if got := lerpTheme(a, b, 1); got.bg != b.bg || got.accent != b.accent {
		t.Fatal("lerp at 1")
	}
	if got := lerpTheme(a, b, 7); got.bg != b.bg {
		t.Fatal("lerp past 1 not clamped")
	}
	if themeFor("unknown").bg != themeFor("").bg {
		t.Fatal("unknown mood")
	}
}
