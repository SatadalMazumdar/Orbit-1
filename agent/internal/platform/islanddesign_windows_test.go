// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Every design on the Windows island, on displays from a small laptop to 4K at 100–200 % and a portrait one, idle
// (with and without the time, with the battery ring) and open (a song, a card): the island stays on the display at
// its full size, hangs from the top edge when the design says so (else its margin below it), the idle bar is the
// design's small bar when the time is off, and the time fits its bar beside the ring. Each state draws.
func TestIslandDesignsWindows(t *testing.T) {
	noIslandWindow(t)
	defer func() {
		mw.cards, mw.item, mw.batts, mw.shortcuts, mw.row, mw.more, mw.mons, mw.pos = nil, nil, nil, nil, nil, nil, nil, nil
		mw.free()
		mw.out.free()
		mw.sideC.free()
		mw.sideOut.free()
		mw.comp.free()
		mw.final, mw.sideR, mw.offX, mw.offY = nil, rect{}, 0, 0
	}()
	mon := func(w, h int32, dpi uint32) islandMonitor {
		return islandMonitor{Bounds: iRect{0, 0, w, h}, Work: iRect{0, 0, w, h - pxAt(48, dpi)}, DPI: dpi}
	}
	mons := []islandMonitor{mon(1366, 768, 96), mon(1920, 1080, 96), mon(1920, 1080, 120), mon(1920, 1200, 144),
		mon(2560, 1440, 144), mon(3840, 2160, 192), mon(1080, 1920, 144),
		{Bounds: iRect{-1920, 0, 0, 1080}, Work: iRect{-1920, 40, 0, 1080}, DPI: 96}} // left of the main one, taskbar on top
	song := &MediaIslandItem{DeviceID: "ph1", Device: "Pixel 8", Title: "Midnight City", Artist: "M83", Playing: true,
		At: time.Now(), CanPrev: true, CanNext: true, PositionMs: 1000, DurationMs: 200_000}
	card := IslandCard{ID: "c", Kind: "job", Icon: "check", Title: "Build finished", Text: "orbit-agent in 2 min 14 s",
		Buttons: []IslandButton{{ID: "open", Label: "Open", Primary: true}}}
	batts := []IslandBattery{{ID: "p", Name: "Pixel", Level: 80}}
	type state struct {
		name  string
		phase islandPhase
		time  bool
		batts []IslandBattery
		item  *MediaIslandItem
		cards []IslandCard
	}
	states := []state{{"idle", phaseBar, false, nil, nil, nil}, {"idle-time", phaseBar, true, nil, nil, nil},
		{"idle-ring", phaseBar, false, batts, nil, nil}, {"idle-time-ring", phaseBar, true, batts, nil, nil},
		{"song", phaseExpanded, true, nil, song, nil}, {"card", phaseExpanded, false, nil, nil, []IslandCard{card}}}
	for _, d := range islandDesigns {
		for _, st := range states {
			for _, m := range mons {
				p := DefaultIslandPrefs
				p.Design, p.Layout, p.ShowTime, p.Batteries = d.ID, d.Layout, st.time, st.batts != nil
				mw.dpi, mw.sysDark, mw.anim, mw.fontDPI, mw.prefs = m.DPI, true, false, 0, p
				mediaApplyTheme()
				mw.item, mw.hover, mw.cards, mw.mini, mw.batts = st.item, -1, st.cards, nil, st.batts
				mw.mons, mw.pos, mw.shortcuts, mw.row, mw.more = []islandMonitor{m}, nil, nil, nil, nil
				mediaSetArt("")
				ensureMediaFonts()
				where := fmt.Sprintf("%s/%s/%v@%d", d.ID, st.name, m.Bounds, m.DPI)
				w, h := mediaSizes(st.phase)
				mw.curW, mw.curH, mw.alpha, mw.prog = pxAt(w, m.DPI), pxAt(h, m.DPI), 1, 1
				mw.fromPh, mw.toPh, mw.phase, mw.animating = st.phase, st.phase, st.phase, false

				r, _ := mediaRect()
				if r.w() != mw.curW || r.h() != mw.curH || r.L < m.Work.L || r.R > m.Work.R || r.T < m.Work.T || r.B > m.Work.B {
					t.Fatalf("%s: %+v (%d×%d) off the work area %+v", where, r, mw.curW, mw.curH, m.Work)
				}
				if top := m.Work.T + mediaMargin(m.DPI); r.T != top || d.Hang && r.T != m.Work.T {
					t.Fatalf("%s: top %d, want %d (hangs: %v)", where, r.T, top, d.Hang)
				}
				if st.phase == phaseBar {
					tm := mediaBarTime(time.Now())
					if (tm != "") != st.time {
						t.Fatalf("%s: time %q with island.showTime %v", where, tm, st.time)
					}
					if !st.time && st.batts == nil && (w != d.BarW || h != d.BarH) {
						t.Fatalf("%s: idle bar %d×%d, want the design's %d×%d", where, w, h, d.BarW, d.BarH)
					}
					if st.time { // the time fits, with its padding, left of the ring
						tw := mediaTextWidth(mfChip, tm)
						room := mw.curW - pxAt(2*barTextPad, m.DPI)
						if mediaRingOn() { // (the classic island has no ring)
							room -= pxAt(mediaRingRoom, m.DPI)
						}
						if tw > room || mw.curH > pxAt(26, m.DPI) {
							t.Fatalf("%s: %q (%d px) in a %d×%d bar, %d px for it", where, tm, tw, mw.curW, mw.curH, room)
						}
					}
				}
				mediaRender()
				if o := mediaFinal(); o == nil || o.bits == nil || o.bw < mw.curW || o.bh < mw.curH {
					t.Fatalf("%s: no frame", where)
				}
			}
		}
	}
}

// The in-island settings' Design row: the three classic designs, and the current one first when it is another.
func TestIslandDesignChips(t *testing.T) {
	ids := func(cs []chip) string {
		var out []string
		for _, c := range cs {
			out = append(out, strings.TrimPrefix(c.act, actDesign))
		}
		return strings.Join(out, ",")
	}
	if got := ids(mediaDesignChips(islandDesignOf("compact"))); got != "minimal,compact,classic" {
		t.Fatalf("chips %s", got)
	}
	if got := ids(mediaDesignChips(islandDesignOf("ember"))); got != "ember,minimal,compact,classic" {
		t.Fatalf("chips %s", got)
	}
}
