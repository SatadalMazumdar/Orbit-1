// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Twenty designs, each with a unique id and a short plain name and description; the three looks before them come
// first under their old values; every field is one the renderers know, and every idle bar is small.
func TestIslandDesignsData(t *testing.T) {
	if len(islandDesigns) != 20 {
		t.Fatalf("%d designs, want 20", len(islandDesigns))
	}
	if ids := IslandDesignIDs(); !slices.Equal(ids[:3], IslandLayouts) {
		t.Fatalf("the first three %v, want island.layout's %v", ids[:3], IslandLayouts)
	}
	for _, l := range IslandLayouts {
		if IslandDesignLayout(l) != l {
			t.Errorf("design %s builds on %s", l, IslandDesignLayout(l))
		}
	}
	ids, names := map[string]bool{}, map[string]bool{}
	for _, d := range islandDesigns {
		if ids[d.ID] || names[d.Name] || d.ID == "" || d.Name == "" {
			t.Errorf("%q / %q: empty or not unique", d.ID, d.Name)
		}
		ids[d.ID], names[d.Name] = true, true
		if d.ID != strings.ToLower(d.ID) || strings.ContainsAny(d.ID, " _") {
			t.Errorf("%s: an id is one lower-case word", d.ID)
		}
		if n := len([]rune(d.Desc)); n < 20 || n > 80 || !strings.HasSuffix(d.Desc, ".") {
			t.Errorf("%s: description %q (%d characters)", d.ID, d.Desc, n)
		}
		for _, w := range []string{"dynamic", "apple", "iphone", "macbook"} { // original looks, no one else's names
			if strings.Contains(strings.ToLower(d.Name+" "+d.Desc), w) {
				t.Errorf("%s: says %q", d.ID, w)
			}
		}
		if !slices.Contains(IslandLayouts, d.Layout) || !slices.Contains(Openings, d.Motion) {
			t.Errorf("%s: layout %q, motion %q", d.ID, d.Layout, d.Motion)
		}
		if _, ok := winMotions[d.Motion]; !ok {
			t.Errorf("%s: no Windows motion for %q", d.ID, d.Motion)
		}
		// the idle bar: a small notch-like bar, never the "slightly big bar"
		if d.BarW < 32 || d.BarW > 96 || d.BarH < 4 || d.BarH > 12 || d.TextH < 20 || d.TextH > 26 {
			t.Errorf("%s: bar %d×%d, %d with text", d.ID, d.BarW, d.BarH, d.TextH)
		}
		if d.Round < 0 || d.Round > 1 || d.Rad < 4 || d.Rad > 32 || d.Margin < 0 || d.Margin > 12 {
			t.Errorf("%s: round %v, corners %d, margin %d", d.ID, d.Round, d.Rad, d.Margin)
		}
		if d.Hang && d.Margin != 0 {
			t.Errorf("%s: hangs from its edge with a margin", d.ID)
		}
		if !slices.Contains([]string{"", "dark", "light"}, d.Theme) ||
			!slices.Contains([]string{FillTint, FillFlat, FillSolid}, d.Fill) ||
			!slices.Contains([]string{EdgeHairline, EdgeNone, EdgeRing, EdgeLine, EdgeDouble}, d.Edge) ||
			!slices.Contains([]string{"", BandTop, BandLeft, BandBottom, BandPanel}, d.Band) {
			t.Errorf("%s: theme %q fill %q edge %q band %q", d.ID, d.Theme, d.Fill, d.Edge, d.Band)
		}
		if d.Edge == EdgeRing && (d.EdgeW < 1 || d.EdgeW > 3) || d.Band != "" && d.BandW < 1 {
			t.Errorf("%s: ring %d, band %d", d.ID, d.EdgeW, d.BandW)
		}
		if d.Alpha != 0 && (d.Alpha < 0.7 || d.Alpha > 1) || d.Glow < 0 || d.Glow > 1 || d.Shadow < 0 || d.Shadow > 1.5 {
			t.Errorf("%s: alpha %v glow %v shadow %v", d.ID, d.Alpha, d.Glow, d.Shadow)
		}
		if w := d.openW("normal", false); w < 360 || w > 560 {
			t.Errorf("%s: open %d wide on Windows", d.ID, w)
		}
		if w := d.openW("normal", true); w > islandWidthPx("normal") || w < 360 {
			t.Errorf("%s: open %d wide on the Mac (never wider than island.width)", d.ID, w)
		}
		if d.Wings < mxWingArtRoom || d.Wings > 64 {
			t.Errorf("%s: wings %d", d.ID, d.Wings)
		}
	}
}

// A solid body takes the theme its colour reads in (the text on it has the contrast WCAG asks for), and the
// colours it sets are its own.
func TestIslandDesignContrast(t *testing.T) {
	for _, d := range islandDesigns {
		if d.Fill != FillSolid {
			continue
		}
		if d.Theme == "" {
			t.Errorf("%s: a solid body keeps one theme", d.ID)
		}
		text := uint32(0xF5F5F5)
		if !d.dark(true) {
			text = 0x171717
		}
		if c := contrast(d.Body, text); c < 4.5 {
			t.Errorf("%s: text on %06X at %.1f:1", d.ID, d.Body, c)
		}
		if d.dark(true) != d.dark(false) || d.dark(true) != (luminance(d.Body) < 0.2) {
			t.Errorf("%s: theme %q on a body of luminance %.2f", d.ID, d.Theme, luminance(d.Body))
		}
	}
	if !islandDesignOf("minimal").dark(true) || islandDesignOf("minimal").dark(false) {
		t.Fatal("Minimal follows the system's theme")
	}
}

// The default, an unknown id and the layout coupling.
func TestIslandDesignOf(t *testing.T) {
	if defaultDesignFor("darwin") != "notch" || defaultDesignFor("windows") != LayoutMinimal || !ValidIslandDesign(DefaultIslandDesign) {
		t.Fatal("defaults: the Notch on the Mac, Minimal elsewhere")
	}
	if islandDesignOf("dynamic").ID != DefaultIslandDesign || islandDesignOf("").ID != DefaultIslandDesign || ValidIslandDesign("") {
		t.Fatal("an unknown design is the default")
	}
	if IslandDesignLayout("notch") != LayoutMinimal || IslandDesignMotion("tab") != "snappy" {
		t.Fatal("a design's layout and motion")
	}
	cp := IslandDesigns()
	cp[0].Name = "changed"
	if islandDesigns[0].Name == "changed" {
		t.Fatal("IslandDesigns hands out the table itself")
	}
}

// The bar's text: with no text it is the plain bar; with the time it is as wide as the text and the padding
// need (at least the plain bar), TextH high; the time is the 24-hour clock and ticks on the minute.
func TestIslandDesignTextBar(t *testing.T) {
	for _, d := range islandDesigns {
		if w, h := d.textBar(0); w != d.BarW || h != d.BarH {
			t.Errorf("%s: plain bar %d×%d", d.ID, w, h)
		}
		for _, tw := range []int32{28, 34, 46} { // "00:00" in the bar's font, 1× to 1.5× and a wide font
			w, h := d.textBar(tw)
			if w < tw+2*barTextPad || w < d.BarW || h != d.TextH {
				t.Errorf("%s: %d-px text in a %d×%d bar", d.ID, tw, w, h)
			}
			if w > tw+2*max(barTextPad, d.TextH/2) && w > d.BarW {
				t.Errorf("%s: %d-px text in a %d-wide bar: too much room", d.ID, tw, w)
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
func TestIslandDesignMotion(t *testing.T) {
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
	if winMotionOf(IslandDesign{Motion: "warp"}) != winMotions["classic"] {
		t.Fatal("an unknown motion is Classic's")
	}
	if c := winMotions["classic"]; c.Resp != 0.38 || c.Close != 180*time.Millisecond {
		t.Fatal("Classic is the Windows motion before designs")
	}
}

// "Show the island" off (island.media off: IslandPrefs.On false): nothing shows, in any design, on either platform,
// whatever plays or waits.
func TestIslandDesignIslandOff(t *testing.T) {
	at := func(d time.Duration) time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC).Add(d) }
	for _, id := range IslandDesignIDs() {
		for _, mac := range []bool{false, true} {
			m := mediaMachine{mac: mac}
			p := DefaultIslandPrefs
			p.On, p.Design, p.Layout, p.ShowTime = false, id, IslandDesignLayout(id), true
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
