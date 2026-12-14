// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// testLook is a look with a name for the tests' files and messages.
type testLook struct {
	ID   string
	Look IslandLook
}

// namedLooks are a few looks that cover what the bars and pills depend on: each rest shape with the player it goes
// with most, and the See-through and Light backgrounds.
func namedLooks() []testLook {
	l := func(rest, pl, bg string) IslandLook {
		return IslandLook{Rest: rest, Player: pl, Background: bg, Outline: OutlineThin, Corners: CornersRound}
	}
	return []testLook{{"notch-card", l(RestNotch, PlayerCard, BgArt)}, {"pill-wide", l(RestPill, PlayerWide, BgArt)},
		{"line-compact", l(RestLine, PlayerCompact, BgSystem)}, {"hidden-cover", l(RestHidden, PlayerCover, BgDark)},
		{"pill-glass", l(RestPill, PlayerCompact, BgGlass)}, {"line-light", l(RestLine, PlayerCard, BgLight)}}
}

// lookOf is the look an old layout or design id stands for.
func lookOf(id string) IslandLook {
	l, _ := IslandLookOfDesign(id)
	return l
}

// testLooks are the looks the Windows tests walk: every rest shape with every player (the other choices the
// default's), then every background, outline and corner style, and tiles, on the Notch with the Card.
func testLooks() []IslandLook {
	var out []IslandLook
	for _, rest := range IslandRests {
		for _, pl := range IslandPlayers {
			l := DefaultIslandLook
			l.Rest, l.Player = rest, pl
			out = append(out, l)
		}
	}
	for _, bg := range IslandBackgrounds {
		for _, ol := range IslandOutlines {
			for _, co := range IslandCornerStyles {
				l := DefaultIslandLook
				l.Background, l.Outline, l.Corners, l.Tiles = bg, ol, co, ol == OutlineThin
				out = append(out, l)
			}
		}
	}
	return out
}

// Every look on the Windows island, on displays from a small laptop to 4K at 100–200 % and a portrait one, idle
// (with and without the time, with the battery ring) and open (a song, a card): the island stays on the display at
// its full size, hangs from the top edge with the Notch (else its margin below it), the idle bar is the rest shape's
// small bar when the time is off, the time fits its bar beside the ring, and every button and text area of the open
// island lies inside it. Each state draws. (The rest shapes and players on every display; the colours, outlines
// and corners on two.)
func TestIslandLooksWindows(t *testing.T) {
	noIslandWindow(t)
	defer func() {
		mw.cards, mw.item, mw.batts, mw.shortcuts, mw.row, mw.more, mw.mons, mw.pos = nil, nil, nil, nil, nil, nil, nil, nil
		mw.listen = IslandListen{}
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
	song := &MediaIslandItem{DeviceID: "ph1", Device: "Pixel 8", Title: "Midnight City (Extended Version) - Remastered 2024",
		Artist: "M83 and the Very Long Orchestra Name", Playing: true, At: time.Now(), CanPrev: true, CanNext: true,
		PositionMs: 1000, DurationMs: 200_000}
	card := IslandCard{ID: "c", Kind: "job", Icon: "check", Title: "Build finished", Text: "orbit-agent in 2 min 14 s",
		Buttons: []IslandButton{{ID: "open", Label: "Open", Primary: true}}}
	batts := []IslandBattery{{ID: "p", Name: "Pixel", Level: 80}}
	scs := []IslandShortcut{{ID: "a", Label: "Lock", Icon: "lock"}, {ID: "b", Label: "Do not disturb", Icon: "moon"},
		{ID: "c", Label: "Screenshot", Icon: "camera"}}
	var many []IslandShortcut // two full rows and ⋯
	for i := range 2*islandRowMax + 2 {
		many = append(many, IslandShortcut{ID: fmt.Sprint("m", i), Label: fmt.Sprint("Shortcut ", i), Icon: "lock"})
	}
	rec := IslandListen{On: true, Meeting: true, Rec: true}
	type state struct {
		name  string
		phase islandPhase
		time  bool
		batts []IslandBattery
		item  *MediaIslandItem
		cards []IslandCard
		sc    []IslandShortcut
		float bool
		lis   IslandListen // the Listen and Record group
	}
	states := []state{{"idle", phaseBar, false, nil, nil, nil, nil, false, IslandListen{}}, {"idle-time", phaseBar, true, nil, nil, nil, nil, false, IslandListen{}},
		{"idle-ring", phaseBar, false, batts, nil, nil, nil, false, IslandListen{}}, {"idle-time-ring", phaseBar, true, batts, nil, nil, nil, false, IslandListen{}},
		{"song", phaseExpanded, true, batts, song, nil, scs, false, IslandListen{}}, {"song-float", phaseExpanded, false, nil, song, nil, scs, true, IslandListen{}},
		{"card", phaseExpanded, false, nil, nil, []IslandCard{card}, nil, false, IslandListen{}},
		{"song-listen", phaseExpanded, false, nil, song, nil, scs, false, IslandListen{On: true}},
		{"song-rows-rec", phaseExpanded, false, batts, song, nil, many, false, rec},
		{"song-rows-float-rec", phaseExpanded, false, nil, song, nil, many, true, rec},
		{"card-listen-only", phaseExpanded, false, nil, nil, []IslandCard{card}, []IslandShortcut{}, false, rec}}
	for li, l := range testLooks() {
		d := composeIsland(l)
		for _, st := range states {
			for mi, m := range mons {
				if li >= len(IslandRests)*len(IslandPlayers) && mi != 1 && mi != 5 {
					continue
				}
				p := DefaultIslandPrefs
				p.Look, p.ShowTime, p.Batteries, p.FloatSc, p.Shortcuts, p.Bar = l, st.time, st.batts != nil, st.float, st.sc != nil, true
				mw.dpi, mw.sysDark, mw.anim, mw.fontDPI, mw.prefs = m.DPI, true, false, 0, p
				mediaApplyTheme()
				mw.item, mw.hover, mw.cards, mw.mini, mw.batts = st.item, -1, st.cards, nil, st.batts
				mw.mons, mw.pos, mw.shortcuts = []islandMonitor{m}, nil, st.sc
				mw.row, mw.more = islandRows(st.sc, st.sc != nil, islandRowsWin)
				mw.listen = st.lis
				mediaSetArt("")
				ensureMediaFonts()
				where := fmt.Sprintf("%+v/%s/%v@%d", l, st.name, m.Bounds, m.DPI)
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
						t.Fatalf("%s: idle bar %d×%d, want the rest shape's %d×%d", where, w, h, d.BarW, d.BarH)
					}
					if st.time { // the time fits, with its padding, left of the ring
						tw := mediaTextWidth(mfChip, tm)
						room := mw.curW - pxAt(2*barTextPad, m.DPI)
						if mediaRingOn() {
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
				for _, tg := range mw.targets { // nothing cut off by the island's edge (the floating pill's are in mw.sideR)
					box := rect{0, 0, mw.curW, mw.curH}
					if tg.side {
						box = mw.sideR
					}
					if tg.r.Left < box.Left || tg.r.Top < box.Top || tg.r.Right > box.Right || tg.r.Bottom > box.Bottom {
						t.Fatalf("%s: %q %+v outside %+v", where, tg.act, tg.r, box)
					}
				}
			}
		}
	}
}

// The in-island settings' Layout row: the four players, the current one selected.
func TestIslandPlayerChips(t *testing.T) {
	var ids []string
	for _, c := range mediaPlayerChips(PlayerWide) {
		ids = append(ids, strings.TrimPrefix(c.act, actPlayer))
		if c.sel != (c.act == actPlayer+PlayerWide) {
			t.Errorf("%s selected %v", c.act, c.sel)
		}
	}
	if strings.Join(ids, ",") != strings.Join(IslandPlayers, ",") {
		t.Fatalf("chips %v", ids)
	}
}
