// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// The bar with the date and the time (island.showDate) in every design, both DPI scales the render tests use, with
// and without the battery ring: the longest plausible date and a 12-hour time ("mer. 28 sept. · 10:00 PM") are never
// cut off, and the bar's width doesn't change with the date.

// testLongDate is a style with long abbreviations (French's), and a Wednesday 28 September at 22:00 shows its widest.
var (
	testLongDate = dateStyle{parts: dateParts("dddd d MMMM yyyy", false),
		days:   [7]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
		months: [12]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}}
	testLongAt = time.Date(2022, 9, 28, 22, 0, 0, 0, time.Local)
)

// dateSetup puts the island in design d at dpi tucked away with the date and the time in the long style (and the
// battery ring when ring).
func dateSetup(d IslandDesign, dpi uint32, dark, ring bool) (W, H int32) {
	p := DefaultIslandPrefs
	p.Design, p.Layout, p.ShowTime, p.ShowDate, p.Batteries = d.ID, d.Layout, true, true, ring
	mw.dpi, mw.sysDark, mw.anim, mw.fontDPI, mw.prefs = dpi, dark, true, 0, p
	mediaApplyTheme()
	mw.item, mw.hover, mw.busy, mw.err, mw.cards, mw.mini, mw.batts = nil, -1, "", "", nil, nil, nil
	if ring {
		mw.batts = []IslandBattery{{ID: "p", Name: "Pixel", Level: 80}}
	}
	mw.shortcuts, mw.row, mw.more, mw.sc, mw.inside = nil, nil, nil, shortcutUI{}, false
	mediaSetArt("")
	ensureMediaFonts()
	datePin(time.Now())
	w, h := mediaSizes(phaseBar)
	mw.curW, mw.curH, mw.alpha, mw.prog = pxAt(w, dpi), pxAt(h, dpi), 1, 1
	mw.fromPh, mw.toPh, mw.phase, mw.animating = phaseBar, phaseBar, phaseBar, false
	return mw.curW, mw.curH
}

// datePin makes the bar read the long style and a 12-hour clock at at, not the user's.
func datePin(at time.Time) {
	at = at.Add(-time.Second)
	userClock.at, userClock.style = at, clockStyleOf("h:mm tt")
	userDate.at, userDate.style = at, testLongDate
	userDate.widest = dateWidest(testLongDate, func(t string) int32 { return mediaTextWidth(mfChip, t) })
}

func dateCleanup() {
	userClock.at, userDate.at = time.Time{}, time.Time{}
	miniCleanup()
}

func TestDatePillsFit(t *testing.T) {
	noIslandWindow(t)
	defer dateCleanup()
	for _, d := range islandDesigns {
		for _, dpi := range []uint32{96, 144} {
			for _, ring := range []bool{false, true} {
				name := d.ID + " " + strconv.Itoa(int(dpi)) + " ring " + strconv.FormatBool(ring)
				W, H := dateSetup(d, dpi, true, ring)
				px := make([]uint32, int(W)*int(H))
				want := "mer. 28 sept." + dateSep + "10:00 PM"
				datePin(testLongAt)
				if got := mediaBarTime(testLongAt); got != want {
					t.Fatalf("%s: %q, want %q", name, got, want)
				}
				// the bar is as wide on any day
				datePin(time.Now())
				if w2, _ := mediaSizes(phaseBar); pxAt(w2, dpi) != W {
					t.Errorf("%s: the bar's width changed", name)
				}
				for _, at := range []time.Time{testLongAt, time.Date(2026, 5, 3, 9, 5, 0, 0, time.Local)} {
					datePin(at)
					labels, _, _ := mediaBarLayout(px, W, H, mediaLook(palette(mw.dark)), at)
					if len(labels) != 1 {
						t.Fatalf("%s: labels %v", name, labels)
					}
					l := labels[0]
					tw := mediaTextWidth(mfChip, l.text)
					right := W
					if mediaRingOn() { // a slim layout's ring (the classic one has none)
						right = W - pxAt(5, dpi) - (H - 2*pxAt(4, dpi)) // the ring's left
					}
					cx := (l.r.Left + l.r.Right) / 2
					if l.r.Right-l.r.Left < tw || cx-tw/2 < 0 || cx+(tw+1)/2 > right {
						t.Errorf("%s: %q is cut off: %d px wide in %v, %d px to its right edge (bar %d)", name, l.text, tw, l.r, right, W)
					}
				}
			}
		}
	}
}

// TestRenderDatePills draws the bar with today's date and the time with the real renderer into
// date-<design>-<dpi>-<theme>[-ring].png (the long style) and date-os-<design>.png (this PC's own date and time
// formats) for a look: ORBIT_RENDER_DATE=<dir> island.test.exe -test.run RenderDatePills. Skipped otherwise.
func TestRenderDatePills(t *testing.T) {
	dir := os.Getenv("ORBIT_RENDER_DATE")
	if dir == "" {
		t.Skip("ORBIT_RENDER_DATE not set")
	}
	noIslandWindow(t)
	defer dateCleanup()
	for _, d := range islandDesigns {
		for _, dpi := range []uint32{96, 144} {
			for _, dark := range []bool{true, false} {
				for _, ring := range []bool{false, true} {
					dateSetup(d, dpi, dark, ring)
					mediaRender()
					o := mediaFinal()
					if o == nil || o.bits == nil {
						t.Fatalf("%s: no frame", d.ID)
					}
					name := "date-" + d.ID + "-" + strconv.Itoa(int(dpi)) + "-" + map[bool]string{true: "dark", false: "light"}[dark]
					if ring {
						name += "-ring"
					}
					writeOver(t, filepath.Join(dir, name+".png"), o, dark)
				}
			}
		}
		dateSetup(d, 96, true, false)
		userClock.at, userDate.at = time.Time{}, time.Time{} // this PC's formats
		w, h := mediaSizes(phaseBar)
		mw.curW, mw.curH = w, h
		mediaRender()
		writeOver(t, filepath.Join(dir, "date-os-"+d.ID+".png"), mediaFinal(), true)
	}
}
