// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"testing"
	"time"
	"unicode/utf8"
)

func TestDateParts(t *testing.T) {
	at := time.Date(2026, 12, 8, 21, 15, 0, 0, time.Local) // a Tuesday
	en := dateNamesEnglish
	for _, c := range []struct {
		f    string
		icu  bool
		want string
	}{
		// Windows' long date formats
		{"dddd, MMMM d, yyyy", false, "Tue, Dec 8"},  // en-US
		{"dd MMMM yyyy", false, "Tue 8 Dec"},         // en-GB: no weekday, so it goes in front
		{"dddd, d. MMMM yyyy", false, "Tue, 8. Dec"}, // de-DE
		{"dddd d MMMM yyyy", false, "Tue 8 Dec"},     // fr-FR
		{"yyyy'年'M'月'd'日'", false, "Tue 12月8日"},      // ja-JP: the year and its 年 go
		{"d' de 'MMMM' de 'yyyy", false, "Tue 8 de Dec"},
		{"yyyy. MMMM d., dddd", false, "Dec 8., Tue"}, // hu-HU
		{"gg yyyy/M/d", false, "Tue 12/8"},
		{"", false, "Tue 8 Dec"},
		{"yyyy", false, "Tue 8 Dec"},
		// macOS' patterns for the template EEEdMMM
		{"EEE d MMM", true, "Tue 8 Dec"},
		{"EEE, MMM d", true, "Tue, Dec 8"},
		{"EEE d. MMM", true, "Tue 8. Dec"},
		{"M月d日(EEE)", true, "12月8日(Tue)"},
		{"EEE d 'de' MMM", true, "Tue 8 de Dec"},
		{"d MMM y, EEE", true, "8 Dec, Tue"},
		{"LLL d, EEE", true, "Dec 8, Tue"},
		{"", true, "Tue 8 Dec"},
	} {
		s := en
		s.parts = dateParts(c.f, c.icu)
		if got := islandDate(at, s); got != c.want {
			t.Errorf("%q (icu %v): %q, want %q", c.f, c.icu, got, c.want)
		}
	}
}

func TestIslandDateTime(t *testing.T) {
	at := time.Date(2026, 12, 8, 21, 15, 0, 0, time.Local)
	s := dateNamesEnglish
	s.parts = dateParts("EEE d MMM", true)
	if got := islandDateTime(at, clockStyleOf("HH:mm"), s); got != "Tue 8 Dec · 21:15" {
		t.Errorf("24-hour: %q", got)
	}
	if got := islandDateTime(at, clockStyleOf("h:mm tt"), s); got != "Tue 8 Dec · 9:15 PM" {
		t.Errorf("12-hour: %q", got)
	}
	if got := islandDateTime(at, clockStyleOf("HH:mm"), dateStyle{}); got != "21:15" {
		t.Errorf("no date style: %q", got)
	}
	// the date changes at midnight
	if a, b := islandDate(time.Date(2026, 12, 8, 23, 59, 0, 0, time.Local), s), islandDate(time.Date(2026, 12, 9, 0, 0, 0, 0, time.Local), s); a == b {
		t.Errorf("midnight: %q both days", a)
	}
}

func TestDateWidest(t *testing.T) {
	s := dateStyle{parts: dateParts("EEE d MMM", true),
		days:   [7]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."},
		months: [12]string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}}
	runes := func(t string) int32 { return int32(utf8.RuneCountInString(t)) }
	w := dateWidest(s, runes)
	if w != "dim. 28 janv." {
		t.Errorf("widest %q", w)
	}
	for d := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local); d.Year() == 2026; d = d.AddDate(0, 0, 1) {
		if got := islandDate(d, s); runes(got) > runes(w) {
			t.Fatalf("%v: %q is wider than the widest %q", d, got, w)
		}
	}
	if got := dateNamesOr(dateStyle{}); got.days[1] != "Mon" || got.months[11] != "Dec" {
		t.Errorf("no names from the OS: %v %v", got.days, got.months)
	}
}

func TestMacDateShape(t *testing.T) {
	notch := mxTuck{Area: iRect{700, 0, 900, 32}, Bounds: iRect{0, 0, 1600, 1000}}
	pill := mxTuck{Area: iRect{710, 0, 890, 24}, Pill: true, Bounds: iRect{0, 0, 1600, 900}}
	const dateW = 78 // about "mer. 28 sept." in 11-point semibold
	for _, c := range []clockStyle{clockStyleICU("HH:mm"), clockStyleICU("h:mm a")} {
		r := mxClockRect(notch, c, dateW)
		if r.T != 0 || r.B != 32 || r.cx() != notch.Area.cx() {
			t.Errorf("notch date %+v: not the notch's height, flush and centred", r)
		}
		x, w := mxDateLabel(notch, r.w())
		if x < mxWingsPad || w < dateW || x+w > (r.w()-notch.Area.w())/2 {
			t.Errorf("notch date at %d+%d of %d: cut off or under the notch", x, w, r.w())
		}
		tx, tw, centred := mxClockLabel(notch, r.w())
		if centred || tx < r.w()-(r.w()-notch.Area.w())/2 || tx+tw > r.w()-mxWingsPad || tw < mxClockRoom(c)-2-mxWingsPad-2 {
			t.Errorf("notch date: the time at %d+%d of %d", tx, tw, r.w())
		}
		if no := mxClockRect(notch, c, 0); r.w() <= no.w() {
			t.Errorf("notch date: the wings don't grow for it (%d, %d without)", r.w(), no.w())
		}
		p := mxClockRect(pill, c, dateW)
		if p.T != 0 || p.B != 24 || p.cx() != pill.Area.cx() {
			t.Errorf("pill date %+v: not a small pill at the menu bar's height", p)
		}
		px, pw, centred := mxClockLabel(pill, p.w())
		if !centred || px < 0 || px+pw > p.w() || pw < dateW+mxDateSepW+mxClockRoom(c)-2-mxWingsPad-2 {
			t.Errorf("pill date: the label %d+%d of %d is too narrow for the date and the time", px, pw, p.w())
		}
	}
}
