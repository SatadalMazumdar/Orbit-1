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
// draws what's playing and the bars about 30 times a second, and stops that while it's covered, a
// full-screen app is in front, or battery saver is on.

// DeskClockOptions is how the desktop clock shows.
type DeskClockOptions struct {
	Monitor string // "" the main display, "all" every display, else a display's device name ("\\.\DISPLAY2")
	Place   string // full (the whole desktop) or a corner: top-left, top-right, bottom-left, bottom-right
	Size    string // a corner's size: small, medium, large
	Seconds bool   // the clock shows seconds (it then paints every second)
	Hour12  *bool  // nil: as this PC's region has it
	Music   bool   // the music mode: what's playing and bars while music plays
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
	Error    string   `json:"error,omitempty"`  // why it isn't on the desktop
}

// ---- where on the desktop -----------------------------------------------------------------------------------

// deskTarget is how the clock's windows are placed ("bottom": top-level, at the bottom of the windows).
type deskTarget struct {
	layer string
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
	kind       string // clock, nowplaying, bars
	X, Y, W, H int
	align      string // left or center
	compact    bool   // a corner panel's: one line, no extras
}

// deskLayout places the regions of a w×h window. Clock only: the clock fills it (a corner) or sits in the middle
// (the whole desktop). Music, on the whole desktop, by the display's roles (none given: all of them): a small clock
// top left, then now playing; the bars across the middle; a display with one role gives it most of the screen. A
// corner panel with music: the clock and now playing on top, then a row of bars.
func deskLayout(w, h int, corner, playing bool, roles []string) []deskBox {
	pct := func(v int, p float64) int { return int(float64(v) * p) }
	if corner {
		if !playing {
			return []deskBox{{kind: "clock", X: pct(w, 0.06), Y: pct(h, 0.08), W: pct(w, 0.88), H: pct(h, 0.84), align: "center"}}
		}
		return []deskBox{
			{kind: "clock", X: pct(w, 0.06), Y: pct(h, 0.06), W: pct(w, 0.4), H: pct(h, 0.26), align: "left", compact: true},
			{kind: "nowplaying", X: pct(w, 0.46), Y: pct(h, 0.06), W: pct(w, 0.5), H: pct(h, 0.26), align: "left", compact: true},
			{kind: "bars", X: pct(w, 0.06), Y: pct(h, 0.4), W: pct(w, 0.88), H: pct(h, 0.54), compact: true},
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
		has = map[string]bool{music.RoleVisualizer: true, music.RoleNowPlaying: true}
	}
	m := max(pct(h, 0.04), 16)
	out := []deskBox{{kind: "clock", X: m, Y: m, W: pct(w, 0.28), H: pct(h, 0.09), align: "left", compact: true}}
	switch {
	case len(has) == 1 && has[music.RoleNowPlaying]:
		out = append(out, deskBox{kind: "nowplaying", X: pct(w, 0.08), Y: pct(h, 0.32), W: pct(w, 0.84), H: pct(h, 0.3), align: "center"})
	case len(has) == 1 && has[music.RoleVisualizer]:
		out = append(out, deskBox{kind: "bars", X: pct(w, 0.06), Y: pct(h, 0.22), W: pct(w, 0.88), H: pct(h, 0.62)})
	default:
		out = append(out, deskBox{kind: "nowplaying", X: m, Y: m + pct(h, 0.1), W: pct(w, 0.5), H: pct(h, 0.09), align: "left"},
			deskBox{kind: "bars", X: pct(w, 0.08), Y: pct(h, 0.32), W: pct(w, 0.84), H: pct(h, 0.56)})
	}
	return out
}
