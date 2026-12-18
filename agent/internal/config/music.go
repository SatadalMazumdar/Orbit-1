// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "slices"

// Music is the music screen (PROTOCOL 58, Windows): while music plays, captions, a visualizer and a mood theme on
// the control screen and the desktop clock. Off until turned on. Never synced.
type Music struct {
	Enabled bool `json:"enabled,omitempty"`
	// Captions: "" (auto: a browser's Live Caption, else Windows Live Captions, else Orbit's own speech model),
	// "browser" or "windows" (only that source, then Orbit's own model), or "off". Speech "off" leaves Orbit's own model out of that chain.
	Captions string `json:"captions,omitempty"`
	Speech   string `json:"speech,omitempty"`
	// StartLiveCaptions: Orbit opens Windows Live Captions when music starts (minimised) if it isn't open.
	StartLiveCaptions bool `json:"startLiveCaptions,omitempty"`
	// Mood: "" (guessed from the music) or one of calm, sad, upbeat, energetic (the user's choice).
	Mood string `json:"mood,omitempty"`
	// Control: "" the control screen's music mode takes over while music plays; "off" it doesn't.
	Control string `json:"control,omitempty"`
}

// MusicMoods are the moods Music.Mood may name.
var MusicMoods = []string{"calm", "sad", "upbeat", "energetic"}

func (m *Music) fix() (changed bool) {
	if m.Captions != "" && !slices.Contains([]string{"off", "browser", "windows"}, m.Captions) {
		m.Captions, changed = "", true
	}
	if m.Speech != "" && m.Speech != "off" {
		m.Speech, changed = "", true
	}
	if m.Control != "" && m.Control != "off" {
		m.Control, changed = "", true
	}
	if m.Mood != "" && !slices.Contains(MusicMoods, m.Mood) {
		m.Mood, changed = "", true
	}
	return changed
}

// DeskClock is the desktop clock (PROTOCOL 58.6, Windows): the desk clock on the desktop itself, behind the windows.
// Off until turned on. Never synced.
type DeskClock struct {
	Enabled bool   `json:"enabled,omitempty"`
	Monitor string `json:"monitor,omitempty"` // "" the main display, "all", or a display's device name
	Place   string `json:"place,omitempty"`   // "" (top-right), full, top-left, top-right, bottom-left, bottom-right
	Size    string `json:"size,omitempty"`    // "" (medium), small, large
	Seconds bool   `json:"seconds,omitempty"`
	Hour12  *bool  `json:"hour12,omitempty"`
	NoMusic bool   `json:"noMusic,omitempty"` // the music mode stays off on the desktop
}

// DeskPlaces and DeskSizes are the values DeskClock takes.
var (
	DeskPlaces = []string{"full", "top-left", "top-right", "bottom-left", "bottom-right"}
	DeskSizes  = []string{"small", "medium", "large"}
)

func (d *DeskClock) fix() (changed bool) {
	if !ValidControlMonitor(d.Monitor) {
		d.Monitor, changed = "", true
	}
	if d.Place != "" && !slices.Contains(DeskPlaces, d.Place) {
		d.Place, changed = "", true
	}
	if d.Size != "" && !slices.Contains(DeskSizes, d.Size) {
		d.Size, changed = "", true
	}
	return changed
}

// PlaceOr is the place, its default filled in.
func (d DeskClock) PlaceOr() string {
	if d.Place == "" {
		return "top-right"
	}
	return d.Place
}

// SizeOr is the size, its default filled in.
func (d DeskClock) SizeOr() string {
	if d.Size == "" {
		return "medium"
	}
	return d.Size
}
