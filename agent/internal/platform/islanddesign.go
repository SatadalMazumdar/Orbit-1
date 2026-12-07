// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The island's designs (island.design, docs/SYNC.md 2f): twenty named looks, as data both renderers read — the
// Windows island (mediaisland_windows.go, mediaisland_slim_windows.go) and the Mac Island (mediaisland_darwin.go) —
// and the dashboard draws its previews from (GET /api/island/designs), so the three never drift. A design sets the
// tucked-away bar (always a small bar: its size, corners and colour), the open island's corners and colours, its
// border, glow, shadow, band and opacity, how it grows (Motion), whether it hangs from its edge like a notch, and on
// the Mac its wings and its colour on a display without a notch. Behaviour — peeks, cards, calls, the edge, drag and
// drop — is the same in every design. Minimal, Compact and Classic are the looks island.layout named before (their
// values stay valid).
//
// Sizes are logical px on Windows and points on the Mac.

// IslandDesign is one of the island's looks.
type IslandDesign struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Desc   string `json:"desc"`
	Layout string `json:"layout"` // the Windows island's structure it builds on (IslandLayouts: slim or classic card)

	// The bar, tucked away.
	BarW  int32   `json:"barW"`  // without text (the time)
	BarH  int32   `json:"barH"`  // …
	TextH int32   `json:"textH"` // its height while it holds text: the time, or (minimal-type) what plays
	Round float64 `json:"round"` // its corners as a share of half its height: 1 = round ends, 0 = square
	// BarColor is the bar's colour (0 = a neutral grey); BarAccent: the accent's. Either way it takes the accent while
	// something plays, a waiting card's colour while one waits.
	BarColor  uint32 `json:"barColor"`
	BarAccent bool   `json:"barAccent"`

	// The island, open (and the bar while it holds text).
	Hang   bool    `json:"hang"`   // hangs from its edge like a notch: square corners there, no gap
	Margin int32   `json:"margin"` // from its edge (Windows; 0 with Hang)
	Rad    int32   `json:"rad"`    // its corners (the Mac: the bottom ones)
	Theme  string  `json:"theme"`  // "" the system's, or always "dark" / "light"
	Fill   string  `json:"fill"`   // FillTint | FillFlat | FillSolid
	Body   uint32  `json:"body"`   // FillSolid's colour (0xRRGGBB)
	Edge   string  `json:"edge"`   // EdgeHairline | EdgeNone | EdgeRing | EdgeLine | EdgeDouble
	EdgeW  int32   `json:"edgeW"`  // EdgeRing's width
	Glow   float64 `json:"glow"`   // a halo of the accent around it (0 = none … 1)
	Shadow float64 `json:"shadow"` // the drop shadow (1 = the usual, 0 = none)
	Band   string  `json:"band"`   // "" | BandTop | BandLeft | BandBottom: a line of BandColor | BandPanel: a shaded panel
	BandW  int32   `json:"bandW"`  // the band's thickness (the panel's width)
	// BandColor is the band's colour (0 = the accent).
	BandColor uint32  `json:"bandColor"`
	Alpha     float64 `json:"alpha"`  // the body's opacity (1 = solid)
	Mono      bool    `json:"mono"`   // greys only: the art never tints it, the accent is grey
	Motion    string  `json:"motion"` // how it grows open and folds: one of Openings
	Wide      int32   `json:"wide"`   // added to island.width when open (the Mac only takes it when it is negative)

	// The Mac.
	Wings int32  `json:"wings"` // each wing's width beside the notch (or half the pill on a display without one)
	Ink   uint32 `json:"ink"`   // its colour on a display without a notch (on a notch display it is the notch's black)
}

// Fills, edges and bands (IslandDesign.Fill, .Edge, .Band).
const (
	FillTint  = "tint"  // the album art's colour, else the theme's (the look before designs)
	FillFlat  = "flat"  // the theme's colours only
	FillSolid = "solid" // Body

	EdgeHairline = "hairline" // a 1 px line a shade off the body
	EdgeNone     = "none"
	EdgeRing     = "ring"   // EdgeW px of the accent
	EdgeLine     = "line"   // a 1 px line in the text's colour
	EdgeDouble   = "double" // two hairlines with a gap

	BandTop    = "top"
	BandLeft   = "left"
	BandBottom = "bottom"
	BandPanel  = "panel" // a panel BandW wide at the left, a shade off the body (behind the art or a card's icon)
)

// The designs, in the order the dashboard shows them. The first three are the looks before 5.0 (island.layout).
var islandDesigns = []IslandDesign{
	{ID: "minimal", Name: "Minimal", Desc: "A short floating bar; opens wide and low, tinted by what plays.",
		Layout: LayoutMinimal, BarW: 64, BarH: 8, TextH: 26, Round: 1, Margin: 8, Rad: 18, Fill: FillTint, Edge: EdgeHairline,
		Shadow: 1, Motion: "classic", Wide: 100, Wings: 52, Ink: 0x000000},
	{ID: "compact", Name: "Compact", Desc: "A thin line that opens into a neat card at your chosen width.",
		Layout: LayoutCompact, BarW: 48, BarH: 6, TextH: 26, Round: 1, Margin: 8, Rad: 18, Fill: FillTint, Edge: EdgeHairline,
		Shadow: 1, Motion: "classic", Wings: 48, Ink: 0x000000},
	{ID: "classic", Name: "Classic", Desc: "The thin line and taller card with the shortcuts inside it.",
		Layout: LayoutClassic, BarW: 48, BarH: 6, TextH: 24, Round: 1, Margin: 10, Rad: 22, Fill: FillTint, Edge: EdgeHairline,
		Shadow: 1, Motion: "classic", Wings: 48, Ink: 0x000000},
	{ID: "notch", Name: "Notch", Desc: "A black tab hanging from the top edge that grows down when there is news.",
		Layout: LayoutMinimal, BarW: 96, BarH: 8, TextH: 24, Round: 1, BarColor: 0x050505, Hang: true, Rad: 10,
		Theme: "dark", Fill: FillSolid, Body: 0x050505, Edge: EdgeNone, Shadow: 0.6, Motion: "swell", Wide: -40, Wings: 48,
		Ink: 0x000000},
	{ID: "tab", Name: "Tab", Desc: "A small accent tab on the edge; the card opens with an accent line on top.",
		Layout: LayoutMinimal, BarW: 40, BarH: 10, TextH: 24, Round: 1, BarAccent: true, Hang: true, Rad: 12, Fill: FillFlat,
		Edge: EdgeHairline, Shadow: 0.8, Band: BandTop, BandW: 3, Motion: "snappy", Wings: 48, Ink: 0x111827},
	{ID: "ink", Name: "Ink", Desc: "Near-black in light and dark, crisp corners and a deep shadow.",
		Layout: LayoutMinimal, BarW: 56, BarH: 10, TextH: 26, Round: 1, BarColor: 0x0E0E10, Margin: 8, Rad: 12, Theme: "dark",
		Fill: FillSolid, Body: 0x0E0E10, Edge: EdgeHairline, Shadow: 1.3, Motion: "bouncy", Wide: 40, Wings: 56, Ink: 0x0E0E10},
	{ID: "paper", Name: "Paper", Desc: "Always light, like a note card, with soft corners and a grey line.",
		Layout: LayoutClassic, BarW: 56, BarH: 6, TextH: 24, Round: 1, Margin: 10, Rad: 10, Theme: "light", Fill: FillSolid,
		Body: 0xFAFAF7, Edge: EdgeHairline, Shadow: 0.7, Motion: "classic", Wings: 52, Ink: 0x262626},
	{ID: "frost", Name: "Frost", Desc: "See-through, so your desktop shows faintly behind it.",
		Layout: LayoutMinimal, BarW: 64, BarH: 6, TextH: 26, Round: 1, Margin: 8, Rad: 20, Fill: FillTint, Edge: EdgeHairline,
		Shadow: 0.5, Alpha: 0.84, Motion: "swell", Wide: 60, Wings: 52, Ink: 0x1F2937},
	{ID: "outline", Name: "Outline", Desc: "A ring in your accent colour around a plain body, no shadow.",
		Layout: LayoutCompact, BarW: 48, BarH: 8, TextH: 26, Round: 1, Margin: 8, Rad: 16, Fill: FillFlat, Edge: EdgeRing,
		EdgeW: 2, Motion: "snappy", Wings: 48, Ink: 0x18181B},
	{ID: "halo", Name: "Halo", Desc: "Dark, with a soft glow of your accent colour around it.",
		Layout: LayoutMinimal, BarW: 60, BarH: 8, TextH: 26, Round: 1, BarColor: 0x111114, Margin: 10, Rad: 22, Theme: "dark",
		Fill: FillSolid, Body: 0x111114, Edge: EdgeNone, Glow: 0.55, Motion: "swell", Wide: 60, Wings: 56, Ink: 0x111114},
	{ID: "slate", Name: "Slate", Desc: "Cool blue-grey with small corners; calm on any wallpaper.",
		Layout: LayoutClassic, BarW: 52, BarH: 6, TextH: 24, Round: 1, BarColor: 0x334155, Margin: 10, Rad: 12, Theme: "dark",
		Fill: FillSolid, Body: 0x1E293B, Edge: EdgeHairline, Shadow: 1, Motion: "classic", Wings: 52, Ink: 0x1E293B},
	{ID: "ember", Name: "Ember", Desc: "Warm and dark, with an amber stripe down its left side.",
		Layout: LayoutMinimal, BarW: 56, BarH: 8, TextH: 26, Round: 1, BarColor: 0xB45309, Margin: 8, Rad: 16, Theme: "dark",
		Fill: FillSolid, Body: 0x1C1412, Edge: EdgeHairline, Shadow: 1, Band: BandLeft, BandW: 4, BandColor: 0xF59E0B,
		Motion: "bouncy", Wide: 60, Wings: 52, Ink: 0x1C1412},
	{ID: "mint", Name: "Mint", Desc: "Pale green with dark text, round and friendly.",
		Layout: LayoutCompact, BarW: 56, BarH: 8, TextH: 26, Round: 1, BarColor: 0x3FA373, Margin: 8, Rad: 20, Theme: "light",
		Fill: FillSolid, Body: 0xE6F4EC, Edge: EdgeHairline, Shadow: 0.8, Motion: "swell", Wings: 52, Ink: 0x0F2A1F},
	{ID: "split", Name: "Split", Desc: "Two tones: a darker panel behind the art and icons, the body beside it.",
		Layout: LayoutMinimal, BarW: 64, BarH: 8, TextH: 26, Round: 0.6, Margin: 8, Rad: 14, Fill: FillFlat, Edge: EdgeHairline,
		Shadow: 1, Band: BandPanel, BandW: 64, Motion: "classic", Wide: 80, Wings: 52, Ink: 0x18181B},
	{ID: "underline", Name: "Underline", Desc: "A plain card with a thin accent line along its bottom.",
		Layout: LayoutClassic, BarW: 48, BarH: 4, TextH: 22, Round: 1, BarAccent: true, Margin: 10, Rad: 14, Fill: FillFlat,
		Edge: EdgeNone, Shadow: 1, Band: BandBottom, BandW: 2, Motion: "snappy", Wings: 48, Ink: 0x18181B},
	{ID: "capsule", Name: "Capsule", Desc: "Round ends everywhere, from the bar to the open island.",
		Layout: LayoutMinimal, BarW: 44, BarH: 12, TextH: 26, Round: 1, Margin: 8, Rad: 32, Fill: FillTint, Edge: EdgeHairline,
		Shadow: 1, Motion: "bouncy", Wide: 40, Wings: 56, Ink: 0x000000},
	{ID: "block", Name: "Block", Desc: "Square corners, flat colours and a firm outline; no shadow.",
		Layout: LayoutClassic, BarW: 56, BarH: 6, TextH: 22, Round: 0.3, Margin: 10, Rad: 4, Fill: FillFlat, Edge: EdgeLine,
		Motion: "snappy", Wings: 48, Ink: 0x18181B},
	{ID: "double", Name: "Double", Desc: "Two fine lines frame it, like a mount around a picture.",
		Layout: LayoutMinimal, BarW: 64, BarH: 8, TextH: 26, Round: 1, Margin: 8, Rad: 18, Fill: FillFlat, Edge: EdgeDouble,
		Shadow: 0.8, Motion: "classic", Wide: 60, Wings: 52, Ink: 0x18181B},
	{ID: "mono", Name: "Mono", Desc: "Greys only: album art never colours it.",
		Layout: LayoutCompact, BarW: 48, BarH: 6, TextH: 26, Round: 1, Margin: 8, Rad: 18, Fill: FillFlat, Edge: EdgeHairline,
		Shadow: 1, Mono: true, Motion: "swell", Wings: 48, Ink: 0x171717},
	{ID: "neon", Name: "Neon", Desc: "Black with a bright accent outline and a faint glow.",
		Layout: LayoutMinimal, BarW: 56, BarH: 8, TextH: 26, Round: 1, BarAccent: true, Margin: 10, Rad: 20, Theme: "dark",
		Fill: FillSolid, Body: 0x050507, Edge: EdgeRing, EdgeW: 2, Glow: 0.35, Motion: "bouncy", Wide: 60, Wings: 52,
		Ink: 0x050507},
}

// IslandDesigns are the designs, in the order the settings show them (a copy).
func IslandDesigns() []IslandDesign { return slices.Clone(islandDesigns) }

// IslandDesignIDs are their ids (island.design's values).
func IslandDesignIDs() []string {
	ids := make([]string, len(islandDesigns))
	for i, d := range islandDesigns {
		ids[i] = d.ID
	}
	return ids
}

// DefaultIslandDesign is the design a missing or unknown island.design means: the notch on the Mac, Minimal (the
// look before designs) elsewhere.
var DefaultIslandDesign = defaultDesignFor(runtime.GOOS)

func defaultDesignFor(goos string) string {
	if goos == "darwin" {
		return "notch"
	}
	return LayoutMinimal
}

// ValidIslandDesign: id is one of the designs.
func ValidIslandDesign(id string) bool {
	return slices.ContainsFunc(islandDesigns, func(d IslandDesign) bool { return d.ID == id })
}

// islandDesignOf is the design called id (a missing or unknown one: the default).
func islandDesignOf(id string) IslandDesign {
	for _, d := range islandDesigns {
		if d.ID == id {
			return d
		}
	}
	for _, d := range islandDesigns {
		if d.ID == DefaultIslandDesign {
			return d
		}
	}
	return islandDesigns[0]
}

// IslandDesignLayout is the Windows layout design id builds on (IslandLayouts).
func IslandDesignLayout(id string) string { return islandDesignOf(id).Layout }

// IslandDesignMotion is the opening style (Openings) design id moves on: the Mac's island.opening follows it when
// the design is picked.
func IslandDesignMotion(id string) string { return islandDesignOf(id).Motion }

// dark: the design draws dark, given the system's theme.
func (d IslandDesign) dark(system bool) bool {
	switch d.Theme {
	case "dark":
		return true
	case "light":
		return false
	}
	return system
}

// barRad is the corner radius of a shape h high in the design (the bar, a small pill): Round of half its height.
func (d IslandDesign) barRad(h float64) float64 { return h / 2 * min(max(d.Round, 0), 1) }

// shapeRad is the corner radius (device px) of the island's shape h px high at scale rad (the design's Rad in
// device px): a small pill's ends, never more than the design's corners.
func (d IslandDesign) shapeRad(h, rad float64) float64 { return min(d.barRad(h), rad) }

// openW is the open island's width (logical px / points) for island.width width; mac: the Mac's, which a design
// only ever makes narrower (its notch panel never outgrows island.width).
func (d IslandDesign) openW(width string, mac bool) int32 {
	w := islandWidthPx(width)
	if mac {
		return w + min(d.Wide, 0)
	}
	return w + d.Wide
}

// The bar while it holds text (the time): this much either side of the text (logical px / points), at least.
const barTextPad = 10

// textBar is the bar's size holding text textW wide (logical px; 0 = no text: the plain bar).
func (d IslandDesign) textBar(textW int32) (w, h int32) {
	if textW <= 0 {
		return d.BarW, d.BarH
	}
	pad := max(int32(barTextPad), d.TextH/2-2)
	return max(d.BarW, textW+2*pad), d.TextH
}

// clockStyle is how the user's clock shows the time: 12- or 24-hour, the hour with or without a leading zero, what
// goes between hours and minutes ("" = ":"), and AM / PM (12-hour formats that name it) after the time or before it.
type clockStyle struct {
	h12, pad, ampm, ampmFirst bool
	sep                       string
}

// clockStyleOf reads a Windows time format (Control Panel → Region, "sShortTime": "HH:mm", "H.mm", "h:mm tt",
// "tt hh:mm", "HH 'h' mm"). Text in single quotes is literal. "" or no hour in it: the 24-hour clock, "09:05".
func clockStyleOf(f string) clockStyle {
	// text is f without the quotes; code is the same with quoted text masked, so the indexes match
	var text, code strings.Builder
	lit := false
	for _, r := range f {
		switch {
		case r == '\'':
			lit = !lit
		case lit:
			text.WriteRune(r)
			code.WriteString(strings.Repeat("_", len(string(r))))
		default:
			text.WriteRune(r)
			code.WriteRune(r)
		}
	}
	cs := code.String()
	i := strings.IndexAny(cs, "hH")
	if i < 0 {
		return clockStyle{pad: true}
	}
	t, j := strings.IndexByte(cs, 't'), i
	for j < len(cs) && cs[j] == cs[i] {
		j++
	}
	h12 := cs[i] == 'h'
	c := clockStyle{h12: h12, pad: j-i > 1, ampm: h12 && t >= 0, ampmFirst: h12 && t >= 0 && t < i}
	if m := strings.IndexByte(cs[j:], 'm'); m > 0 && m <= 8 {
		c.sep = text.String()[j : j+m]
	}
	return c
}

// islandClock is the time the bar shows (island.showTime), in the user's clock style: "14:05", "9:05", "2:05 PM".
func islandClock(now time.Time, c clockStyle) string {
	now = now.Local()
	h := now.Hour()
	if c.h12 {
		h = (h+11)%12 + 1
	}
	s := strconv.Itoa(h)
	if c.pad && h < 10 {
		s = "0" + s
	}
	sep := c.sep
	if sep == "" {
		sep = ":"
	}
	s += sep + now.Format("04")
	if !c.ampm {
		return s
	}
	ap := now.Format("PM")
	if c.ampmFirst {
		return ap + " " + s
	}
	return s + " " + ap
}

// clockSamples are the widest times the bar shows in style c ("00:00", "00:00 AM" and "00:00 PM"), so its width
// never changes with the minutes.
func clockSamples(c clockStyle) []string {
	c.pad = true
	zero := func(r rune) rune {
		if r >= '0' && r <= '9' {
			return '0'
		}
		return r
	}
	am, pm := time.Date(2000, 1, 1, 10, 0, 0, 0, time.Local), time.Date(2000, 1, 1, 22, 0, 0, 0, time.Local)
	if !c.ampm {
		return []string{strings.Map(zero, islandClock(am, c))}
	}
	return []string{strings.Map(zero, islandClock(am, c)), strings.Map(zero, islandClock(pm, c))}
}

// clockNextTick is how long until the bar's time changes (the next minute).
func clockNextTick(now time.Time) time.Duration {
	return now.Truncate(time.Minute).Add(time.Minute).Sub(now) + 5*time.Millisecond
}

// winMotion is how the Windows island moves for a design's Motion: its open spring (response s, damping ratio) and
// its close (an ease-out this long). Classic is the Windows island's motion before designs.
type winMotion struct {
	Resp, Damp float64
	Close      time.Duration
}

var winMotions = map[string]winMotion{
	"classic": {Resp: 0.38, Damp: 0.75, Close: 180 * time.Millisecond},
	"swell":   {Resp: 0.30, Damp: 0.70, Close: 170 * time.Millisecond},
	"bouncy":  {Resp: 0.34, Damp: 0.55, Close: 200 * time.Millisecond},
	"snappy":  {Resp: 0.20, Damp: 1.0, Close: 120 * time.Millisecond},
}

// winMotionOf is a design's Windows motion (unknown: Classic's).
func winMotionOf(d IslandDesign) winMotion {
	if m, ok := winMotions[d.Motion]; ok {
		return m
	}
	return winMotions["classic"]
}

// springAt is a damped spring's position at t s (0 → 1; overshooting a little when damp < 1).
func springAt(t, damp, resp float64) float64 {
	if t <= 0 {
		return 0
	}
	omega := 2 * math.Pi / resp
	if damp >= 1 {
		x, _ := critSpring(-1, 0, omega, t)
		return 1 + x
	}
	wd := omega * math.Sqrt(1-damp*damp)
	return 1 - math.Exp(-damp*omega*t)*(math.Cos(wd*t)+damp*omega/wd*math.Sin(wd*t))
}
