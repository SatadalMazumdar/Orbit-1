// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"strings"

	"orbit/internal/music"
)

// The desktop clock (PROTOCOL 58.6): the desk clock drawn on the desktop itself, behind every window and above the
// wallpaper, for a PC without a spare screen. Native (deskclock_windows.go: GDI into a DIB, no WebView): it paints
// once a minute (a second with seconds on) and nothing in between; while music plays and the music mode is on, it
// draws what's playing, the captions and the bars about 30 times a second, and stops that while it's covered, a
// full-screen app is in front, or battery saver is on.

// DeskClockOptions is how the desktop clock shows.
type DeskClockOptions struct {
	Monitor string // "" the main display, "all" every display, else a display's device name ("\\.\DISPLAY2")
	Place   string // full (the whole desktop) or a corner: top-left, top-right, bottom-left, bottom-right
	Size    string // a corner's size: small, medium, large
	Seconds bool   // the clock shows seconds (it then paints every second)
	Hour12  *bool  // nil: as this PC's region has it
	Music   bool   // the music mode: what's playing, captions and bars while music plays
}

// Places and sizes the desktop clock takes.
var (
	DeskPlaces = []string{"full", "top-left", "top-right", "bottom-left", "bottom-right"}
	DeskSizes  = []string{"small", "medium", "large"}
)

// ValidDeskPlace / ValidDeskSize: values DeskClockOptions takes.
func ValidDeskPlace(p string) bool { return slices.Contains(DeskPlaces, p) }
func ValidDeskSize(s string) bool  { return slices.Contains(DeskSizes, s) }

// DeskMusic is what the music mode draws, pushed by the server about 30 times a second while music plays.
type DeskMusic struct {
	Title, Artist string
	Mood          string // music.Calm …; "" not known yet
	Lines         []music.Line
	Approx        bool // the captions come from Orbit's own speech model
	Bands         [music.NumBands]uint8
	Pulse         float64
	Roles         map[string][]string // a display's device name → its roles (music.Roles); absent: all
}

// DeskClockStat is how the desktop clock is doing, for Settings and the measurements.
type DeskClockStat struct {
	Shown    bool     `json:"shown"`
	Windows  int      `json:"windows"`          // one per display it's on
	Monitors []string `json:"monitors"`         // their device names
	Layer    string   `json:"layer,omitempty"`  // workerw (classic) or progman (Windows 11 24H2 and later)
	Animated bool     `json:"animated"`         // drawing the music mode now
	Paused   string   `json:"paused,omitempty"` // why the animation is paused: covered, fullscreen, saver
	Paints   uint64   `json:"paints"`           // frames drawn since it opened
	Rebuilds int      `json:"rebuilds"`         // times it found the desktop again (Explorer restarted, displays changed)
	Restacks int      `json:"restacks"`         // times the wallpaper came in front and the clock was put back above it
	Error    string   `json:"error,omitempty"`  // why it isn't on the desktop
}

// ---- where on the desktop -----------------------------------------------------------------------------------

// deskWindow is a top-level window as the desktop lookup sees it.
type deskWindow struct {
	hwnd     uintptr
	class    string
	children []deskWindow // only for Progman and WorkerW: their direct children, front to back
}

// deskTarget is where the clock's windows go: parent, and the sibling to put them just below (0: at the bottom).
type deskTarget struct {
	parent, below uintptr
	layer         string
}

// pickDeskLayer finds the desktop layer among the top-level windows (front to back) after Progman was sent 0x052C
// (which splits a WorkerW off behind the icons, as wallpaper apps do):
//   - Windows 11 24H2 and later: Progman holds SHELLDLL_DefView (the icons) and a WorkerW (the wallpaper) as
//     children; the clock goes in Progman just below the icons, so above the wallpaper.
//   - before: a top-level WorkerW holds SHELLDLL_DefView, and the next top-level WorkerW behind it is the
//     wallpaper's; the clock goes in that one.
//
// ok is false when neither shape is there (Explorer isn't running, or another shell).
func pickDeskLayer(tops []deskWindow) (t deskTarget, ok bool) {
	for _, w := range tops {
		if w.class != "Progman" {
			continue
		}
		var defView, worker uintptr
		for _, c := range w.children {
			switch c.class {
			case "SHELLDLL_DefView":
				defView = c.hwnd
			case "WorkerW":
				worker = c.hwnd
			}
		}
		if defView != 0 && worker != 0 {
			return deskTarget{parent: w.hwnd, below: defView, layer: "progman"}, true
		}
	}
	for i, w := range tops {
		if !strings.EqualFold(w.class, "WorkerW") && w.class != "Progman" {
			continue
		}
		if !slices.ContainsFunc(w.children, func(c deskWindow) bool { return c.class == "SHELLDLL_DefView" }) {
			continue
		}
		for _, next := range tops[i+1:] {
			if next.class == "WorkerW" {
				return deskTarget{parent: next.hwnd, layer: "workerw"}, true
			}
		}
	}
	return deskTarget{}, false
}

// deskAboveWallpaper: in Progman's children (front to back), each of the clock's windows comes before the
// wallpaper's WorkerW. Explorer (or a wallpaper app) can bring that WorkerW forward when the wallpaper changes, which
// leaves the clock drawn but hidden behind it.
func deskAboveWallpaper(children []deskWindow, mine []uintptr) bool {
	left := len(mine)
	for _, c := range children {
		if slices.Contains(mine, c.hwnd) {
			left--
			continue
		}
		if c.class == "WorkerW" {
			return left == 0
		}
	}
	return true
}

// deskRect is where the clock goes on a display with rectangle d (virtual-screen pixels): all of it, or a corner
// panel a margin in from the edges, its width a share of the display's (small 18%, medium 24%, large 32%, at least
// 280 px) and its height 0.42 of that.
func deskRect(d ControlDisplay, place, size string) (x, y, w, h int) {
	if place == "full" || place == "" {
		return d.X, d.Y, d.W, d.H
	}
	share := map[string]float64{"small": 0.18, "medium": 0.24, "large": 0.32}[size]
	if share == 0 {
		share = 0.24
	}
	w = max(int(float64(d.W)*share), 280)
	w = min(w, d.W)
	h = min(int(float64(w)*0.42), d.H)
	m := max(d.H/40, 16) // the margin; the bottom one clears a taskbar
	x, y = d.X+m, d.Y+m
	if strings.HasSuffix(place, "right") {
		x = d.X + d.W - w - m
	}
	if strings.HasPrefix(place, "bottom") {
		y = d.Y + d.H - h - m - max(d.H/20, 48)
	}
	return x, y, w, h
}

// deskMonitors picks the displays the clock is on: the main one for "", all for "all", else the one named
// (none while it's away).
func deskMonitors(all []ControlDisplay, want string) []ControlDisplay {
	var out []ControlDisplay
	for _, d := range all {
		switch {
		case want == "all", want == "" && d.Primary, want == d.ID:
			out = append(out, d)
		}
	}
	return out
}

// deskTheme is the music mode's look for a mood (PROTOCOL 58.4): colours 0xRRGGBB, how much things bounce on the
// beat, and how heavy the featured captions are.
type deskTheme struct {
	bg, panel, text, muted, accent, accent2 uint32
	bounce                                  float64 // 0..1
	weight                                  int     // featured caption weight
}

var deskThemes = map[string]deskTheme{
	"":              {bg: 0x0B0D12, panel: 0x161A22, text: 0xF2F4F8, muted: 0x8A93A6, accent: 0x7AA2FF, accent2: 0xA78BFA, bounce: 0.3, weight: 600},
	music.Calm:      {bg: 0x0A1A1C, panel: 0x12262A, text: 0xE6F4F1, muted: 0x7FA39C, accent: 0x7FD6C2, accent2: 0xA7E3F0, bounce: 0.15, weight: 300},
	music.Sad:       {bg: 0x0C0F1E, panel: 0x161A30, text: 0xDCE0F5, muted: 0x7A80A8, accent: 0x8C9BFF, accent2: 0x5D6BC4, bounce: 0.1, weight: 300},
	music.Upbeat:    {bg: 0x1C0E16, panel: 0x2A1420, text: 0xFFF1E8, muted: 0xC49A8E, accent: 0xFF8A5B, accent2: 0xFFD166, bounce: 0.6, weight: 700},
	music.Energetic: {bg: 0x08040F, panel: 0x150C22, text: 0xFFFFFF, muted: 0x9A88B8, accent: 0xFF2E88, accent2: 0x00E5FF, bounce: 1, weight: 800},
}

func themeFor(mood string) deskTheme {
	if t, ok := deskThemes[mood]; ok {
		return t
	}
	return deskThemes[""]
}

// lerpTheme moves from a toward b by k (0..1): the 1.5 s cross-fade when the mood changes.
func lerpTheme(a, b deskTheme, k float64) deskTheme {
	k = max(0, min(1, k))
	return deskTheme{bg: mix(a.bg, b.bg, k), panel: mix(a.panel, b.panel, k), text: mix(a.text, b.text, k),
		muted: mix(a.muted, b.muted, k), accent: mix(a.accent, b.accent, k), accent2: mix(a.accent2, b.accent2, k),
		bounce: a.bounce + (b.bounce-a.bounce)*k, weight: b.weight}
}

// deskBox is a region of a desktop clock window (window pixels).
type deskBox struct {
	kind       string // clock, nowplaying, captions, bars
	X, Y, W, H int
	align      string // left or center
	compact    bool   // a corner panel's: one line, no extras
}

// deskLayout places the regions of a w×h window. Clock only: the clock fills it (a corner) or sits in the middle
// (the whole desktop). Music, on the whole desktop, by the display's roles (none given: all of them): a small clock
// top left, then now playing; the captions in the middle; the bars across the bottom; a display with one role gives
// it most of the screen. A corner panel with music: the clock and now playing on top, a caption line, then a row of
// bars.
func deskLayout(w, h int, corner, playing bool, roles []string) []deskBox {
	pct := func(v int, p float64) int { return int(float64(v) * p) }
	if corner {
		if !playing {
			return []deskBox{{kind: "clock", X: pct(w, 0.06), Y: pct(h, 0.08), W: pct(w, 0.88), H: pct(h, 0.84), align: "center"}}
		}
		return []deskBox{
			{kind: "clock", X: pct(w, 0.06), Y: pct(h, 0.06), W: pct(w, 0.4), H: pct(h, 0.26), align: "left", compact: true},
			{kind: "nowplaying", X: pct(w, 0.46), Y: pct(h, 0.06), W: pct(w, 0.5), H: pct(h, 0.26), align: "left", compact: true},
			{kind: "captions", X: pct(w, 0.04), Y: pct(h, 0.36), W: pct(w, 0.92), H: pct(h, 0.3), compact: true},
			{kind: "bars", X: pct(w, 0.06), Y: pct(h, 0.7), W: pct(w, 0.88), H: pct(h, 0.24), compact: true},
		}
	}
	if !playing {
		return []deskBox{{kind: "clock", X: pct(w, 0.15), Y: pct(h, 0.3), W: pct(w, 0.7), H: pct(h, 0.36), align: "center"}}
	}
	has := map[string]bool{}
	for _, r := range roles {
		has[r] = true
	}
	if len(has) == 0 {
		has = map[string]bool{music.RoleCaptions: true, music.RoleVisualizer: true, music.RoleNowPlaying: true}
	}
	m := max(pct(h, 0.04), 16)
	out := []deskBox{{kind: "clock", X: m, Y: m, W: pct(w, 0.28), H: pct(h, 0.09), align: "left", compact: true}}
	switch {
	case len(has) == 1 && has[music.RoleNowPlaying]:
		out = append(out, deskBox{kind: "nowplaying", X: pct(w, 0.08), Y: pct(h, 0.32), W: pct(w, 0.84), H: pct(h, 0.3), align: "center"})
	case len(has) == 1 && has[music.RoleVisualizer]:
		out = append(out, deskBox{kind: "bars", X: pct(w, 0.06), Y: pct(h, 0.22), W: pct(w, 0.88), H: pct(h, 0.62)})
	case len(has) == 1 && has[music.RoleCaptions]:
		out = append(out, deskBox{kind: "captions", X: pct(w, 0.05), Y: pct(h, 0.22), W: pct(w, 0.9), H: pct(h, 0.56)})
	default:
		if has[music.RoleNowPlaying] {
			out = append(out, deskBox{kind: "nowplaying", X: m, Y: m + pct(h, 0.1), W: pct(w, 0.5), H: pct(h, 0.09), align: "left"})
		}
		capY, capH := pct(h, 0.3), pct(h, 0.36)
		if !has[music.RoleVisualizer] {
			capY, capH = pct(h, 0.3), pct(h, 0.5)
		}
		if has[music.RoleCaptions] {
			out = append(out, deskBox{kind: "captions", X: pct(w, 0.05), Y: capY, W: pct(w, 0.9), H: capH})
		}
		if has[music.RoleVisualizer] {
			y := pct(h, 0.7)
			if !has[music.RoleCaptions] {
				y = pct(h, 0.35)
			}
			out = append(out, deskBox{kind: "bars", X: pct(w, 0.08), Y: y, W: pct(w, 0.84), H: pct(h, 0.24)})
		}
	}
	return out
}

// captionPair is what the captions region shows: the current line (the last with words) and the one before it (the
// last with words before that), nil when there is none.
func captionPair(lines []music.Line) (cur, prev *music.Line) {
	for i := len(lines) - 1; i >= 0; i-- {
		if len(lines[i].Words) == 0 {
			continue
		}
		if cur == nil {
			cur = &lines[i]
		} else {
			prev = &lines[i]
			break
		}
	}
	return cur, prev
}

// wrapWords breaks words of the given widths into rows no wider than maxW (a gap between words), greedily; a word
// wider than maxW gets a row of its own. Each row is [first, end) word indices.
func wrapWords(widths []int, gap, maxW int) [][2]int {
	var rows [][2]int
	start, w := 0, 0
	for i, ww := range widths {
		if i > start && w+gap+ww > maxW {
			rows = append(rows, [2]int{start, i})
			start, w = i, 0
		}
		if i > start {
			w += gap
		}
		w += ww
	}
	if len(widths) > start {
		rows = append(rows, [2]int{start, len(widths)})
	}
	return rows
}

// rowWidth is the width of words [a, b) laid out on one row.
func rowWidth(widths []int, gap int, r [2]int) int {
	w := 0
	for i := r[0]; i < r[1]; i++ {
		if i > r[0] {
			w += gap
		}
		w += widths[i]
	}
	return w
}

// capEase is a cubic ease-out of k (the caption glide and fade) (0..1, clamped): fast at first, settling softly.
func capEase(k float64) float64 {
	k = max(0, min(1, k))
	return 1 - (1-k)*(1-k)*(1-k)
}
