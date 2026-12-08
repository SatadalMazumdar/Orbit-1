// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"testing"
	"time"
)

// The looks' sizes on Windows (each rest shape's bar, each player's open island), the battery ring as a target in
// every player, and the floating shortcuts laid out beside the card — their targets and the window's hit area
// (mediaOnCard) match where they are drawn, and the frame that goes on screen holds both.
func TestIslandSlimLayout(t *testing.T) {
	noIslandWindow(t)
	defer func() {
		mw.cards, mw.item, mw.batts, mw.shortcuts, mw.row, mw.more = nil, nil, nil, nil, nil, nil
		mw.free()
		mw.out.free()
		mw.sideC.free()
		mw.sideOut.free()
		mw.comp.free()
		mw.final, mw.sideR, mw.offX, mw.offY = nil, rect{}, 0, 0
	}()
	scs := []IslandShortcut{{ID: "lockall", Label: "Lock all", Icon: "lock"}, {ID: "find", Label: "Find phone", Icon: "bell"}}
	song := &MediaIslandItem{DeviceID: "ph1", Device: "Pixel 8", Title: "Song", Playing: true, At: time.Now(), CanPrev: true, CanNext: true}
	setup := func(id string, batts []IslandBattery, float, tiles bool) {
		p := DefaultIslandPrefs
		p.Look, p.FloatSc = lookOf(id), float
		p.Look.Tiles = tiles
		mw.dpi, mw.dark, mw.anim, mw.fontDPI, mw.prefs = 96, true, false, 0, p
		mw.item, mw.hover, mw.cards, mw.mini, mw.batts, mw.pos, mw.mons = song, -1, nil, nil, batts, nil, nil
		mw.shortcuts = scs
		mw.row, mw.more = islandRow(scs, true)
		mediaSetArt("")
		ensureMediaFonts()
	}
	batts := []IslandBattery{{ID: "p", Name: "Pixel", Level: 80}, {ID: "s", Name: "This PC", Level: 20, Charging: true}}

	// sizes: classic is the Line and the Card, minimal the Pill and Wide, compact the Line and Compact
	setup(LayoutClassic, batts, false, false)
	line := composeIsland(lookOf(LayoutClassic))
	if w, h := mediaSizes(phaseBar); w != mRingBarW || h != line.TextH {
		t.Fatalf("the Line with the ring %dx%d", w, h)
	}
	if w, h := mediaSizes(phaseExpanded); w != islandWidthPx("normal") || h != 128+mRowH {
		t.Fatalf("the Card %dx%d", w, h)
	}
	setup(LayoutClassic, batts, false, true)
	if _, h := mediaSizes(phaseExpanded); h != 128+scTileRowH {
		t.Fatalf("the Card with tiles %d high", h)
	}
	setup(LayoutMinimal, batts, true, false)
	if w, h := mediaSizes(phaseBar); w != mSlimBarW || h != mSlimBarH {
		t.Fatalf("the Pill's bar %dx%d", w, h)
	}
	if w, h := mediaSizes(phaseExpanded); w != islandWidthPx("normal")+100 || h != 48 {
		t.Fatalf("Wide %dx%d: wider, lower, no shortcut row inside", w, h)
	}
	setup(LayoutMinimal, batts, false, false)
	if _, h := mediaSizes(phaseExpanded); h != 48+mRowH {
		t.Fatalf("floating off: the row is back inside (%d)", h)
	}
	setup(LayoutCompact, nil, true, false)
	if w, h := mediaSizes(phaseBar); w != line.BarW || h != line.BarH {
		t.Fatalf("the Line without batteries: the thin bar, not %dx%d", w, h)
	}
	if w, h := mediaSizes(phaseExpanded); w != islandWidthPx("normal") || h != 56 {
		t.Fatalf("Compact %dx%d", w, h)
	}

	// the open island in every player: the ring at the right, the shortcuts floating left of it (icons or tiles)
	for _, id := range []string{LayoutMinimal, LayoutCompact, LayoutClassic, "split"} {
		for _, tiles := range []bool{false, true} {
			setup(id, batts, true, tiles)
			w, h := mediaSizes(phaseExpanded)
			mw.curW, mw.curH, mw.alpha, mw.prog = pxAt(w, 96), pxAt(h, 96), 1, 1
			mw.fromPh, mw.toPh, mw.animating = phaseExpanded, phaseExpanded, false
			mediaRender()
			ring, ok := mediaTargetRect(actBattery)
			if !ok || ring.Right > mw.curW || ring.Left < mw.curW/2 {
				t.Fatalf("%s: the battery ring sits at the island's right: %v %v", id, ring, ok)
			}
			if mw.sideR.Right > -pxAt(mFloatSep, 96)+1 || mw.sideR.Right <= mw.sideR.Left {
				t.Fatalf("%s: the shortcuts float left of the card: %v", id, mw.sideR)
			}
			n := 0
			for i, tg := range mw.targets {
				if !tg.side {
					continue
				}
				n++
				if tg.tile != tiles || !inRect(mw.sideR, tg.r.Left, tg.r.Top) || !inRect(mw.sideR, tg.r.Right-1, tg.r.Bottom-1) {
					t.Fatalf("%s: shortcut %s drawn outside its pill: %v in %v (tile %v)", id, tg.act, tg.r, mw.sideR, tg.tile)
				}
				cx, cy := (tg.r.Left+tg.r.Right)/2, (tg.r.Top+tg.r.Bottom)/2
				if got := mediaHit(cx, cy); got != i {
					t.Fatalf("%s: a click on %s hits target %d, want %d", id, tg.act, got, i)
				}
				if !mediaOnCard(cx, cy) {
					t.Fatalf("%s: the mouse on %s is not on the island", id, tg.act)
				}
			}
			if n != len(scs) {
				t.Fatalf("%s: %d floating shortcuts, want %d", id, n, len(scs))
			}
			if mediaOnCard(mw.sideR.Right+1, mw.sideR.Top+1) {
				t.Fatalf("%s: the gap between the pill and the card is not the island", id)
			}
			f := mediaFinal()
			if f != &mw.comp || f.bw < mw.curW+(mw.sideR.Right-mw.sideR.Left) || mw.offX < mw.sideR.Right-mw.sideR.Left {
				t.Fatalf("%s: the frame on screen holds the card and the pill: %dx%d off %d,%d", id, f.bw, f.bh, mw.offX, mw.offY)
			}
		}
	}

	// the row inside the Card: the frame is the card's
	setup(LayoutClassic, batts, false, true)
	w, h := mediaSizes(phaseExpanded)
	mw.curW, mw.curH = pxAt(w, 96), pxAt(h, 96)
	mediaRender()
	if mw.sideR.Right > mw.sideR.Left || mediaFinal() != &mw.out || mw.offX != 0 {
		t.Fatal("the row inside: no floating pill")
	}
	for _, tg := range mw.targets {
		if tg.side {
			t.Fatal("the row inside: the shortcuts are in the card")
		}
		if tg.kind == tkShortcut && (!tg.tile || tg.r.Bottom > mw.curH) {
			t.Fatalf("a tile %+v in a %d-high island", tg.r, mw.curH)
		}
	}
}

// noIslandWindow closes the island's window if another test's Set… call opened one (its thread draws with the same
// mw state this test lays out) and keeps it closed until the test ends.
func noIslandWindow(t *testing.T) {
	CloseMediaIsland()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mi.Lock()
		running := mi.running
		mi.Unlock()
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the island's window didn't close")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Cleanup(func() {
		mi.Lock()
		mi.quit = false
		mi.Unlock()
	})
}
