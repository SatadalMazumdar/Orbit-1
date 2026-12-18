// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"strings"
)

// The desktop clock (PROTOCOL 58.6): the control screen's page (the dashboard's #control=1, PROTOCOL 55) on the
// desktop itself, behind every window and above the wallpaper, for a PC without a spare screen. Windows only
// (deskclock_windows.go): one borderless WebView2 window per display, at the bottom of the windows, like Rainmeter's
// "On desktop" skins; the page is the same one the control screen shows, so its clock, desk clock and music mode
// follow the control screen's layout (PROTOCOL 55.2).

// DeskClockOptions is where the desktop clock shows.
type DeskClockOptions struct {
	Monitor string // "" the main display, "all" every display, else a display's device name ("\\.\DISPLAY2")
	Place   string // full (the whole desktop) or a corner: top-left, top-right, bottom-left, bottom-right
	Size    string // a corner's size: small, medium, large
}

// Places and sizes the desktop clock takes.
var (
	DeskPlaces = []string{"full", "top-left", "top-right", "bottom-left", "bottom-right"}
	DeskSizes  = []string{"small", "medium", "large"}
)

// ValidDeskPlace / ValidDeskSize: values DeskClockOptions takes.
func ValidDeskPlace(p string) bool { return slices.Contains(DeskPlaces, p) }
func ValidDeskSize(s string) bool  { return slices.Contains(DeskSizes, s) }

// DeskClockStat is how the desktop clock is doing, for Settings and the measurements.
type DeskClockStat struct {
	Shown    bool     `json:"shown"`
	Windows  int      `json:"windows"`          // one per display it's on
	Monitors []string `json:"monitors"`         // their device names
	Layer    string   `json:"layer,omitempty"`  // "bottom": top-level windows at the bottom of the z-order
	Hidden   int      `json:"hidden"`           // windows whose page is hidden now (covered, or a full-screen app in front)
	Paused   string   `json:"paused,omitempty"` // why, when every window's is: covered or fullscreen
	Rebuilds int      `json:"rebuilds"`         // times it made its windows again (Explorer restarted, displays changed)
	Error    string   `json:"error,omitempty"`  // why it isn't on the desktop
}

// ---- where on the desktop -----------------------------------------------------------------------------------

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
