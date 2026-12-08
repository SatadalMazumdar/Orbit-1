// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// every is each combination of the look's choices (the accent: none and two), for tests that walk all of them.
func every(f func(l IslandLook)) {
	for _, rest := range IslandRests {
		for _, pl := range IslandPlayers {
			for _, bg := range IslandBackgrounds {
				for _, ol := range IslandOutlines {
					for _, co := range IslandCornerStyles {
						for _, acc := range []uint32{0, 0xF59E0B, 0x1E3A8A} {
							for _, tiles := range []bool{false, true} {
								f(IslandLook{Rest: rest, Player: pl, Background: bg, Outline: ol, Corners: co, Accent: acc, Tiles: tiles})
							}
						}
					}
				}
			}
		}
	}
}

// The choices: unique plain values in order, the defaults a new install gets, every value named for the settings,
// and an unknown value is the default's.
func TestIslandLookChoices(t *testing.T) {
	if DefaultIslandLook != (IslandLook{Rest: RestNotch, Player: PlayerCard, Background: BgArt, Outline: OutlineThin, Corners: CornersRound}) {
		t.Fatalf("a new install: %+v", DefaultIslandLook)
	}
	if DefaultIslandPrefs.Look != DefaultIslandLook {
		t.Fatal("the prefs' default look")
	}
	for _, c := range []struct {
		vals  []string
		names []islandChoice
	}{{IslandRests, islandRestNames}, {IslandPlayers, islandPlayerNames}, {IslandShortcutStyles, islandShortcutStyleNames},
		{IslandBackgrounds, islandBackgroundNames}, {IslandOutlines, islandOutlineNames}, {IslandCornerStyles, islandCornerNames}} {
		if len(c.vals) != len(c.names) {
			t.Fatalf("%v: %d names", c.vals, len(c.names))
		}
		for i, v := range c.vals {
			n := c.names[i]
			if n.id != v || v != strings.ToLower(v) || strings.ContainsAny(v, " _") || n.name == "" || !strings.HasSuffix(n.desc, ".") {
				t.Errorf("%q: %+v", v, n)
			}
			for _, w := range []string{"dynamic", "apple", "iphone", "pomodoro"} { // original looks, no one else's names
				if strings.Contains(strings.ToLower(n.name+" "+n.desc), w) {
					t.Errorf("%s: says %q", v, w)
				}
			}
		}
	}
	if l := (IslandLook{Rest: "blob", Player: "huge", Background: "plaid", Accent: 0xFF123456}).valid(); l.Rest != RestNotch ||
		l.Player != PlayerCard || l.Background != BgArt || l.Outline != OutlineThin || l.Corners != CornersRound || l.Accent != 0x123456 {
		t.Fatalf("unknown values: %+v", l)
	}
}

// Every combination composes into sizes the renderers can draw: a small rest bar (the Notch hanging from its edge,
// the Pill and the Line floating), corners within the island's, widths in range, a solid body unless See-through.
func TestIslandLookCompose(t *testing.T) {
	every(func(l IslandLook) {
		d := composeIsland(l)
		name := fmt.Sprintf("%+v", l)
		if d.BarW < 32 || d.BarW > 96 || d.BarH < 4 || d.BarH > 12 || d.TextH < 20 || d.TextH > 26 {
			t.Fatalf("%s: bar %d×%d, %d with text", name, d.BarW, d.BarH, d.TextH)
		}
		if d.Hang != (l.Rest == RestNotch) || d.Hang && d.Margin != 0 || !d.Hang && (d.Margin < 6 || d.Margin > 12) {
			t.Fatalf("%s: hang %v margin %d", name, d.Hang, d.Margin)
		}
		if d.BarText != (l.Rest == RestPill) {
			t.Fatalf("%s: only the Pill shows what plays", name)
		}
		if d.Round <= 0 || d.Round > 1 || d.Rad < 4 || d.Rad > 24 {
			t.Fatalf("%s: round %v, corners %d", name, d.Round, d.Rad)
		}
		if (d.Alpha != 0) != (l.Background == BgGlass) || d.Alpha != 0 && (d.Alpha < 0.7 || d.Alpha >= 1) {
			t.Fatalf("%s: alpha %v", name, d.Alpha)
		}
		if d.Tint != (l.Background == BgArt || l.Player == PlayerCover) {
			t.Fatalf("%s: tint %v", name, d.Tint)
		}
		if w := d.openW("normal", false); w < 400 || w > 560 {
			t.Fatalf("%s: open %d wide on Windows", name, w)
		}
		if w := d.openW("normal", true); w != islandWidthPx("normal") {
			t.Fatalf("%s: open %d wide on the Mac (never wider than island.width)", name, w)
		}
		if d.Wings < mxWingArtRoom || d.Wings > 64 || luminance(d.Ink) > 0.05 {
			t.Fatalf("%s: wings %d ink %06X", name, d.Wings, d.Ink)
		}
	})
}

// The twenty designs of 5.0's first builds and the old layouts map to the nearest choices: Notch stays Notch, the
// layouts keep their structure (minimal: Wide, compact: Compact, classic: Card), and what an older Orbit is given
// back builds on the same layout.
func TestIslandLegacyDesigns(t *testing.T) {
	ids := LegacyIslandDesigns()
	if len(ids) != 20 || !slices.Equal(ids[:3], IslandLayouts) {
		t.Fatalf("%d designs, first %v", len(ids), ids[:3])
	}
	seen := map[string]bool{}
	for _, id := range ids {
		l, ok := IslandLookOfDesign(id)
		if !ok || seen[id] || l.valid() != l {
			t.Fatalf("%s: %+v (known %v)", id, l, ok)
		}
		seen[id] = true
		if back := LegacyDesignOf(l); !ok || back == "" {
			t.Fatalf("%s: back to %q", id, back)
		}
		if (id == "notch" || id == "tab") != (l.Rest == RestNotch) {
			t.Errorf("%s: rest %s", id, l.Rest)
		}
	}
	for id, want := range map[string]string{"minimal": PlayerWide, "compact": PlayerCompact, "classic": PlayerCard, "notch": PlayerWide,
		"paper": PlayerCard, "outline": PlayerCompact, "split": PlayerCover} {
		if l, _ := IslandLookOfDesign(id); l.Player != want {
			t.Errorf("%s: player %s, want %s", id, l.Player, want)
		}
	}
	for _, id := range IslandLayouts { // an older Orbit gets back the layout it had
		l, _ := IslandLookOfDesign(id)
		if LegacyDesignOf(l) != id || LegacyLayoutOf(l) != id {
			t.Errorf("%s: back as %s / %s", id, LegacyDesignOf(l), LegacyLayoutOf(l))
		}
	}
	if l, _ := IslandLookOfDesign("notch"); LegacyDesignOf(l) != "notch" || LegacyLayoutOf(l) != LayoutMinimal {
		t.Error("the Notch goes back as the Notch")
	}
	if _, ok := IslandLookOfDesign("dynamic"); ok {
		t.Error("an unknown design")
	}
}

// Text stays readable on every background, art colour, accent and theme (computed, WCAG): the title and the
// quieter line 4.5:1 on the body, the accent 3:1 on it (progress, rings), a selected chip's text 4.5:1 on the accent.
func TestIslandLookContrast(t *testing.T) {
	arts := []uint32{0x000000, 0xFFFFFF, 0xFFEB3B, 0x7C3AED, 0x0EA5E9, 0xEF4444, 0x22C55E, 0x808080, 0x1E3A8A}
	accents := []uint32{0, 0xFFFFFF, 0x000000, 0xFFEB3B, 0x3B82F6, 0x8B5CF6, 0xF43F5E, 0xF59E0B, 0x10B981, 0x14B8A6, 0x71717A}
	for _, bg := range IslandBackgrounds {
		for _, pl := range []string{PlayerCard, PlayerCover} {
			for _, system := range []bool{true, false} {
				for _, acc := range accents {
					for _, orbit := range []uint32{0, 0x8B5CF6} {
						for _, art := range arts {
							for _, playing := range []bool{true, false} {
								st := composeIsland(IslandLook{Player: pl, Background: bg, Accent: acc})
								dark := st.dark(system)
								base, fg, fb := uint32(0xFFFFFF), uint32(0x09090B), uint32(0x6366F1)
								if dark {
									base, fg, fb = 0x17171A, 0xFAFAFA, 0x818CF8
								}
								b0, b1, a := st.islandBody(dark, base, fb, art, true, playing, orbit)
								mid := mix(b0, b1, 0.5)
								sub := mix(fg, mid, 0.4)
								name := fmt.Sprintf("%s %s dark %v accent %06X orbit %06X art %06X playing %v", bg, pl, dark, acc, orbit, art, playing)
								for _, b := range []uint32{b0, b1} {
									if c := contrastRatio(fg, b); c < 4.5 {
										t.Fatalf("%s: text %.2f:1 on %06X", name, c, b)
									}
									if c := contrastRatio(sub, b); c < 4.5 {
										t.Fatalf("%s: quieter text %.2f:1 on %06X", name, c, b)
									}
								}
								if c := contrastRatio(a, mid); c < 3 {
									t.Fatalf("%s: accent %06X %.2f:1 on %06X", name, a, c, mid)
								}
								if c := contrastRatio(readableOn(a), a); c < 4.5 {
									t.Fatalf("%s: chip text %.2f:1", name, c)
								}
							}
						}
					}
				}
			}
		}
	}
}

// The player layouts differ in structure, not colour, and lay out cleanly at every width, with and without ⏮ ⏭,
// what plays and the battery ring: everything inside the media part, nothing overlapping, room for the title.
func TestPlayerLayouts(t *testing.T) {
	type sig struct {
		h, art             int32
		flush, ring, times bool
		oneLine            bool
		ctrlBelow          bool // the controls under the text, not beside it
	}
	sigs := map[sig]string{}
	for _, pl := range IslandPlayers {
		for _, width := range IslandWidths {
			W := composeIsland(IslandLook{Player: pl}).openW(width, false)
			for _, mac := range []bool{false, true} {
				if mac {
					W = composeIsland(IslandLook{Player: pl}).openW(width, true)
				}
				for _, item := range []bool{true, false} {
					for _, pn := range [][2]bool{{true, true}, {false, true}, {true, false}, {false, false}} {
						for _, ring := range []bool{false, true} {
							g := playerLayout(pl, W, item, item && pn[0], item && pn[1], ring)
							name := fmt.Sprintf("%s %s %d item %v prev/next %v ring %v", pl, width, W, item, pn, ring)
							parts := map[string]pRect{"art": g.Art, "title": g.Title, "sub": g.Sub, "prog": g.Prog, "timeL": g.TimeL,
								"timeR": g.TimeR, "prev": g.Prev, "play": g.Play, "next": g.Next, "gear": g.Gear, "ring": g.Ring}
							for k, r := range parts {
								if r.none() {
									continue
								}
								if r.X < 0 || r.Y < 0 || r.r() > W || r.b() > g.H {
									t.Fatalf("%s: %s %+v outside %d×%d", name, k, r, W, g.H)
								}
							}
							for _, k := range []string{"title", "gear"} {
								if parts[k].none() {
									t.Fatalf("%s: no %s", name, k)
								}
							}
							if g.Title.W < 120 {
								t.Fatalf("%s: title only %d wide", name, g.Title.W)
							}
							if item != !g.Play.none() || (item && pn[0]) != !g.Prev.none() || (item && pn[1]) != !g.Next.none() || ring != !g.Ring.none() {
								t.Fatalf("%s: the wrong controls", name)
							}
							over := func(a, b pRect) bool {
								return !a.none() && !b.none() && a.X < b.r() && b.X < a.r() && a.Y < b.b() && b.Y < a.b()
							}
							keys := []string{"art", "title", "sub", "prev", "play", "next", "gear", "ring", "timeL", "timeR"}
							for i, a := range keys {
								for _, b := range keys[i+1:] {
									if over(parts[a], parts[b]) {
										t.Fatalf("%s: %s %+v overlaps %s %+v", name, a, parts[a], b, parts[b])
									}
								}
							}
							if item && !ring && pn == [2]bool{true, true} && width == "normal" && !mac {
								s := sig{h: g.H, art: g.Art.W, flush: g.ArtFlush, ring: g.ProgRing, times: !g.TimeL.none(),
									oneLine: g.Sub.none(), ctrlBelow: g.Play.Y >= g.Sub.b() && !g.Sub.none()}
								if o, dup := sigs[s]; dup && o != pl {
									t.Fatalf("%s looks like %s: %+v", pl, o, s)
								}
								sigs[s] = pl
							}
						}
					}
				}
			}
		}
	}
	if len(sigs) != len(IslandPlayers) {
		t.Fatalf("%d distinct layouts for %d players", len(sigs), len(IslandPlayers))
	}
	if g := playerLayout(PlayerCompact, 420, true, true, true, false); !g.ProgRing || !g.Prog.none() || g.Play.cy() != g.H/2 {
		t.Error("Compact: one row, the progress round ⏯")
	}
	if g := playerLayout(PlayerWide, 520, true, true, true, false); !g.Sub.none() || g.Prog.b() < g.H-4 || g.H > 52 {
		t.Error("Wide: low, one line, the progress along the bottom")
	}
	if g := playerLayout(PlayerCover, 460, true, true, true, false); !g.ArtFlush || g.Art.X != 0 || g.Art.Y != 0 || g.Art.H != g.H {
		t.Error("Cover: the art edge to edge")
	}
	if g := playerLayout(PlayerCard, 420, true, true, true, false); g.TimeL.none() || g.Play.Y < g.Prog.b() {
		t.Error("Card: times, the controls under the progress")
	}
	if songTime(95_000) != "1:35" || songTime(3_734_000) != "1:02:14" || songTime(-5) != "0:00" {
		t.Error("songTime")
	}
}

// The bar's text: with no text it is the plain bar; with the time it is as wide as the text and the padding
// need (at least the plain bar), TextH high; the time is the 24-hour clock and ticks on the minute.
func TestIslandLookTextBar(t *testing.T) {
	for _, rest := range IslandRests {
		d := composeIsland(IslandLook{Rest: rest})
		if w, h := d.textBar(0); w != d.BarW || h != d.BarH {
			t.Errorf("%s: plain bar %d×%d", rest, w, h)
		}
		for _, tw := range []int32{28, 34, 46} { // "00:00" in the bar's font, 1× to 1.5× and a wide font
			w, h := d.textBar(tw)
			if w < tw+2*barTextPad || w < d.BarW || h != d.TextH {
				t.Errorf("%s: %d-px text in a %d×%d bar", rest, tw, w, h)
			}
			if w > tw+2*max(barTextPad, d.TextH/2) && w > d.BarW {
				t.Errorf("%s: %d-px text in a %d-wide bar: too much room", rest, tw, w)
			}
		}
	}
	at := time.Date(2026, 12, 7, 9, 5, 42, 0, time.Local)
	for _, c := range []struct{ format, morning, evening string }{
		{"", "09:05", "19:05"}, // unknown: the 24-hour clock
		{"HH:mm", "09:05", "19:05"},
		{"H:mm", "9:05", "19:05"},
		{"h:mm tt", "9:05 AM", "7:05 PM"},
		{"hh:mm tt", "09:05 AM", "07:05 PM"},
		{"tt h:mm", "AM 9:05", "PM 7:05"},
		{"h:mm", "9:05", "7:05"},      // 12-hour without AM / PM, as set
		{"HH'h'mm", "09h05", "19h05"}, // quoted text is shown as it is
		{"HH 'h' mm", "09 h 05", "19 h 05"},
		{"'Uhr' H.mm", "9.05", "19.05"}, // its own separator
	} {
		s := clockStyleOf(c.format)
		if m, e := islandClock(at, s), islandClock(at.Add(10*time.Hour), s); m != c.morning || e != c.evening {
			t.Errorf("%q: %q / %q, want %q / %q", c.format, m, e, c.morning, c.evening)
		}
	}
	if s := clockSamples(clockStyleOf("h:mm tt")); len(s) != 2 || s[0] != "00:00 AM" || s[1] != "00:00 PM" {
		t.Errorf("12-hour samples %q", s)
	}
	if s := clockSamples(clockStyleOf("H:mm")); len(s) != 1 || s[0] != "00:00" {
		t.Errorf("24-hour samples %q", s)
	}
	if islandClock(time.Date(2026, 12, 7, 0, 30, 0, 0, time.Local), clockStyleOf("h:mm tt")) != "12:30 AM" {
		t.Error("half past midnight, 12-hour")
	}
	if d := clockNextTick(at); d < 18*time.Second || d > 18*time.Second+10*time.Millisecond {
		t.Fatalf("next tick in %v, want just after the minute", d)
	}
}

// Every motion opens from 0 to 1 and settles there; the softer ones overshoot a little, Snappy never; each closes
// in under a quarter second.
func TestIslandLookMotion(t *testing.T) {
	for name, m := range winMotions {
		if springAt(0, m.Damp, m.Resp) != 0 || springAt(-1, m.Damp, m.Resp) != 0 {
			t.Errorf("%s: moves before it starts", name)
		}
		peak := 0.0
		for i := 1; i <= 300; i++ {
			peak = max(peak, springAt(float64(i)/100, m.Damp, m.Resp))
		}
		if end := springAt(3, m.Damp, m.Resp); end < 0.999 || end > 1.001 {
			t.Errorf("%s: at 3 s %v", name, end)
		}
		if m.Damp >= 1 && peak > 1.0001 || m.Damp < 1 && (peak < 1.001 || peak > 1.2) {
			t.Errorf("%s: peaks at %v", name, peak)
		}
		if m.Close <= 0 || m.Close > 250*time.Millisecond {
			t.Errorf("%s: closes in %v", name, m.Close)
		}
	}
	if winMotionOf("warp") != winMotions[DefaultOpening] || winMotionOf("snappy") != winMotions["snappy"] {
		t.Fatal("an unknown opening is the default's")
	}
	if c := winMotions["classic"]; c.Resp != 0.38 || c.Close != 180*time.Millisecond {
		t.Fatal("Classic is the Windows motion before 5.0")
	}
	for _, o := range Openings { // one list for both islands
		if _, ok := winMotions[o]; !ok {
			t.Errorf("no Windows motion for %q", o)
		}
	}
}

// "Show the island" off (island.media off: IslandPrefs.On false): nothing shows, in any look, on either platform,
// whatever plays or waits.
func TestIslandLookIslandOff(t *testing.T) {
	at := func(d time.Duration) time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC).Add(d) }
	for _, id := range LegacyIslandDesigns() {
		for _, mac := range []bool{false, true} {
			m := mediaMachine{mac: mac}
			p := DefaultIslandPrefs
			p.Look, _ = IslandLookOfDesign(id)
			p.On, p.ShowTime = false, true
			m.setPrefs(p)
			m.feed(at(0), &MediaIslandItem{Title: "Song", Playing: true, Start: 1})
			m.feedCards(at(0), []IslandCard{{ID: "c", Kind: "info", Title: "Hello"}})
			for _, d := range []time.Duration{0, time.Second, 20 * time.Second} {
				if ph := m.phase(at(d)); ph != phaseHidden {
					t.Fatalf("%s (mac %v): island off, phase %d at %v", id, mac, ph, d)
				}
			}
		}
	}
}
