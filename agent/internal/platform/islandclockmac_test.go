// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"testing"
	"time"
)

func TestClockStyleICU(t *testing.T) {
	at := time.Date(2026, 12, 8, 21, 5, 0, 0, time.Local)
	for _, c := range []struct{ f, want string }{
		{"HH:mm", "21:05"},
		{"H:mm", "21:05"},
		{"h:mm a", "9:05 PM"},
		{"hh:mm a", "09:05 PM"},
		{"a h:mm", "PM 9:05"},    // Korean, Chinese
		{"H.mm", "21.05"},        // Finnish
		{"HH 'h' mm", "21 h 05"}, // French Canadian
		{"K:mm a", "9:05 PM"},
		{"h:mm B", "9:05 PM"},  // a day period, shown as AM / PM
		{"'t' HH:mm", "21:05"}, // a quoted t is no day period
		{"", "21:05"},
	} {
		if got := islandClock(at, clockStyleICU(c.f)); got != c.want {
			t.Errorf("%q: %q, want %q", c.f, got, c.want)
		}
	}
}

func TestMacClockShape(t *testing.T) {
	notch := mxTuck{Area: iRect{700, 0, 900, 32}, Bounds: iRect{0, 0, 1600, 1000}}
	pill := mxTuck{Area: iRect{710, 0, 890, 24}, Pill: true, Bounds: iRect{0, 0, 1600, 900}}
	for _, c := range []clockStyle{clockStyleICU("HH:mm"), clockStyleICU("h:mm a")} {
		r := mxClockRect(notch, c, 0)
		if r.T != 0 || r.B != 32 || r.cx() != notch.Area.cx() {
			t.Errorf("notch clock %+v: not the notch's height, flush and centred", r)
		}
		if room := (r.w() - notch.Area.w()) / 2; room != mxClockRoom(c) {
			t.Errorf("notch clock: %d either side, want %d", room, mxClockRoom(c))
		}
		x, w, centred := mxClockLabel(notch, r.w())
		if centred || x < r.w()-mxClockRoom(c) || x+w > r.w()-mxWingsPad {
			t.Errorf("notch clock's time at %d+%d of %d: not in the right wing", x, w, r.w())
		}
		p := mxClockRect(pill, c, 0)
		if p.T != 0 || p.B != 24 || p.cx() != pill.Area.cx() || p.w() >= mxWingsWidth(pill, mxClockRoom(c)) {
			t.Errorf("pill clock %+v: not a small pill at the menu bar's height", p)
		}
		if x, w, centred := mxClockLabel(pill, p.w()); !centred || x < 0 || x+w > p.w() {
			t.Errorf("pill clock's time at %d+%d of %d", x, w, p.w())
		}
	}
	if mxClockRoom(clockStyleICU("h:mm a")) <= mxClockRoom(clockStyleICU("HH:mm")) {
		t.Error("AM / PM needs more room")
	}
}
