// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// The Windows island's shortcuts area: Home's shortcuts in two rows of islandRowMax (⋯ only once both are full), the
// Listen and Record group as a column at its right end (Listen alone; Pause or Resume above Stop during a meeting),
// the island as high as the rows need, every button hit where it is drawn, inside the island or the floating pill.
func TestIslandShortcutRowsWindows(t *testing.T) {
	noIslandWindow(t)
	defer func() {
		mw.cards, mw.item, mw.batts, mw.shortcuts, mw.row, mw.more = nil, nil, nil, nil, nil, nil
		mw.listen, mw.sc = IslandListen{}, shortcutUI{}
		mw.free()
		mw.out.free()
		mw.sideC.free()
		mw.sideOut.free()
		mw.comp.free()
		mw.final, mw.sideR, mw.offX, mw.offY = nil, rect{}, 0, 0
	}()
	mk := func(n int) []IslandShortcut {
		var out []IslandShortcut
		for i := range n {
			out = append(out, IslandShortcut{ID: fmt.Sprint("s", i), Label: fmt.Sprint("Shortcut ", i), Icon: "lock"})
		}
		return out
	}
	song := &MediaIslandItem{DeviceID: "ph1", Device: "Pixel 8", Title: "Song", Playing: true, At: time.Now(), CanPrev: true, CanNext: true}
	// render lays the Card player out with n shortcuts and the group l, and returns the shortcuts' and the group's
	// targets
	render := func(n int, l IslandListen, float, tiles bool) (scs, group []miTarget) {
		p := DefaultIslandPrefs
		p.Look, p.FloatSc = lookOf(LayoutClassic), float
		p.Look.Tiles = tiles
		mw.dpi, mw.dark, mw.anim, mw.fontDPI, mw.prefs = 96, true, false, 0, p
		mw.item, mw.hover, mw.cards, mw.mini, mw.batts, mw.pos, mw.mons = song, -1, nil, nil, nil, nil, nil
		mw.shortcuts, mw.listen = mk(n), l
		mw.row, mw.more = islandRows(mw.shortcuts, true, islandRowsWin)
		mediaSetArt("")
		ensureMediaFonts()
		w, h := mediaSizes(phaseExpanded)
		mw.curW, mw.curH, mw.alpha, mw.prog = pxAt(w, 96), pxAt(h, 96), 1, 1
		mw.fromPh, mw.toPh, mw.phase, mw.animating = phaseExpanded, phaseExpanded, phaseExpanded, false
		mediaRender()
		for i, tg := range mw.targets {
			switch tg.kind {
			case tkShortcut:
				scs = append(scs, tg)
			case tkListen:
				group = append(group, tg)
			default:
				continue
			}
			box := rect{0, 0, mw.curW, mw.curH}
			if tg.side {
				box = mw.sideR
			}
			if tg.side != float || tg.tile != tiles || !inRect(box, tg.r.Left, tg.r.Top) || !inRect(box, tg.r.Right-1, tg.r.Bottom-1) {
				t.Fatalf("%d shortcuts (float %v, tiles %v): %s %+v outside %+v", n, float, tiles, tg.act, tg.r, box)
			}
			if got := mediaHit((tg.r.Left+tg.r.Right)/2, (tg.r.Top+tg.r.Bottom)/2); got != i {
				t.Fatalf("%d shortcuts: a click on %s hits target %d, want %d", n, tg.act, got, i)
			}
		}
		return scs, group
	}
	idle, rec := IslandListen{On: true}, IslandListen{On: true, Meeting: true, Rec: true}
	two := int32(mRowH + mScBtn + mScRowGap)

	// up to six: one row, Listen at its right end
	scs, group := render(6, idle, false, false)
	if _, h := mediaSizes(phaseExpanded); h != 128+mRowH {
		t.Fatalf("six shortcuts and Listen: %d high, want one row", h)
	}
	if len(scs) != 6 || len(group) != 1 || group[0].act != actListen+ListenDictate || group[0].icon != mglyphMic {
		t.Fatalf("six shortcuts: %d buttons, group %+v", len(scs), group)
	}
	if g := group[0].r; g.Right != mw.curW-pxAt(12, 96) || g.Top != scs[0].r.Top || g.Left <= scs[5].r.Right {
		t.Fatalf("Listen %+v is not at the row's right end (last shortcut %+v)", g, scs[5].r)
	}

	// seven to twelve: a second row under the first, no ⋯
	for _, n := range []int{7, 9, 12} {
		scs, group = render(n, idle, false, false)
		if _, h := mediaSizes(phaseExpanded); h != 128+two {
			t.Fatalf("%d shortcuts: %d high, want two rows (%d)", n, h, 128+two)
		}
		if len(scs) != n || len(mw.more) != 0 {
			t.Fatalf("%d shortcuts: %d buttons, %d behind ⋯", n, len(scs), len(mw.more))
		}
		r0, r1 := scs[0].r, scs[islandRowMax].r
		if r1.Left != r0.Left || r1.Top != r0.Bottom+pxAt(mScRowGap, 96) {
			t.Fatalf("%d shortcuts: the second row %+v is not under the first %+v", n, r1, r0)
		}
	}

	// thirteen: two full rows, the last button ⋯ with the other two
	scs, _ = render(13, idle, false, false)
	if len(scs) != 2*islandRowMax || len(mw.more) != 2 || scs[len(scs)-1].act != actMore {
		t.Fatalf("13 shortcuts: %d buttons, %d behind ⋯", len(scs), len(mw.more))
	}

	// a meeting: Pause above Stop (Resume while paused), so even one row of shortcuts gets two rows
	scs, group = render(3, rec, false, false)
	if _, h := mediaSizes(phaseExpanded); h != 128+two {
		t.Fatalf("a meeting: %d high, want two rows for Pause and Stop", h)
	}
	if len(group) != 2 || group[0].act != actListen+ListenPause || group[1].act != actListen+ListenStop ||
		group[1].r.Left != group[0].r.Left || group[1].r.Top <= group[0].r.Bottom {
		t.Fatalf("a meeting's group: %+v", group)
	}
	_, group = render(3, IslandListen{On: true, Meeting: true, Paused: true}, false, false)
	if len(group) != 2 || group[0].act != actListen+ListenResume {
		t.Fatalf("a paused meeting's group: %+v", group)
	}

	// no shortcuts: the group alone still shows; voice off and no shortcuts: no area
	scs, group = render(0, idle, false, false)
	if len(scs) != 0 || len(group) != 1 || !mediaRowOn() {
		t.Fatalf("the group alone: %d shortcuts, %+v", len(scs), group)
	}
	render(0, IslandListen{}, false, false)
	if mediaRowOn() {
		t.Fatal("nothing to show: a shortcuts area")
	}

	// tiles inside, and both styles in the floating pill: two rows there too, the group at the pill's right end
	for _, c := range []struct{ float, tiles bool }{{false, true}, {true, false}, {true, true}} {
		scs, group = render(9, rec, c.float, c.tiles)
		if len(scs) != 9 || len(group) != 2 || scs[islandRowMax].r.Top <= scs[0].r.Bottom {
			t.Fatalf("%+v: %d shortcuts, group %+v, rows %+v %+v", c, len(scs), group, scs[0].r, scs[islandRowMax].r)
		}
		for _, sc := range scs {
			if sc.r.Right > group[0].r.Left {
				t.Fatalf("%+v: %s %+v overlaps the group %+v", c, sc.act, sc.r, group[0].r)
			}
		}
		if c.float && group[0].r.Right != mw.sideR.Right-pxAt(mFloatPad, 96) && !c.tiles {
			t.Fatalf("%+v: the group %+v is not at the pill's right end %+v", c, group[0].r, mw.sideR)
		}
	}
}

// The group's captions: what the mouse on each button says, in the row's caption.
func TestIslandListenCaption(t *testing.T) {
	defer func() { mw.listen = IslandListen{} }()
	mw.listen = IslandListen{On: true}
	if title, sub, ok := mediaListenHover(actListen + ListenDictate); !ok || title != "Listen" || !strings.Contains(sub, "Double-click") {
		t.Fatalf("Listen: %q %q", title, sub)
	}
	mw.listen = IslandListen{On: true, Meeting: true, Rec: true}
	if title, _, _ := mediaListenHover(actListen + ListenStop); title != "Stop recording" {
		t.Fatalf("Stop while recording: %q", title)
	}
	if _, _, ok := mediaListenHover(actSc + "x"); ok {
		t.Fatal("a shortcut is not the group")
	}
	if d := doubleClickTime(); d < 100*time.Millisecond || d > 5*time.Second {
		t.Fatalf("double-click time %v", d)
	}
}

// Shortcuts over two rows split evenly, so none sits alone under a full row.
func TestScCols(t *testing.T) {
	for n, want := range map[int]int{0: 0, 1: 1, 6: 6, 7: 4, 8: 4, 9: 5, 11: 6, 12: 6} {
		if got := scCols(n); got != want {
			t.Errorf("scCols(%d) = %d, want %d", n, got, want)
		}
	}
}
