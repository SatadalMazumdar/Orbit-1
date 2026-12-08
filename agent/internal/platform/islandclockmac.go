// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "strings"

// The Mac island's clock (island.showTime; islandclock_darwin.go draws it). Tucked away, the resting shape becomes
// wings with the time in the right one, beside a real notch; on a display without one (the invisible pill) a small
// pill the menu bar's height with the time in its middle. With island.showDate the date shows too: in the left wing,
// or before the time on the pill. Off, nothing shows while the island is idle, as before.
// What follows builds and is tested on every OS.

// clockStyleICU is the user's time style from a macOS time format (NSDateFormatter's short time style, which
// follows System Settings → General → Date & Time, "24-hour time"): Unicode patterns, "HH:mm", "h:mm a", "a h:mm",
// "H.mm", "HH 'h' mm". They differ from Windows' formats (clockStyleOf) only in the letters: a / b / B is the day
// period (Windows' tt), K is 0-11 (shown 1-12 here), k is 1-24 (shown 0-23). Quoted text stays literal.
func clockStyleICU(f string) clockStyle {
	var b strings.Builder
	lit := false
	for _, r := range f {
		switch {
		case r == '\'':
			lit = !lit
		case lit:
		case r == 'a' || r == 'b' || r == 'B':
			r = 't'
		case r == 'K':
			r = 'h'
		case r == 'k':
			r = 'H'
		case r == 't': // a letter Windows reads as the day period, which a Unicode pattern never has unquoted
			r = '_'
		}
		b.WriteRune(r)
	}
	return clockStyleOf(b.String())
}

// What the clock's wings show either side (points), as wide as its widest time in mxWingsText-point semibold
// digits ("00:00", "00:00 PM") and the wing's padding: the 24-hour clock and the 12-hour one.
const (
	mxClockRoom24 = 52
	mxClockRoom12 = 72
)

// mxClockRoom is how much the clock needs either side of the notch in style c.
func mxClockRoom(c clockStyle) int32 {
	if c.ampm {
		return mxClockRoom12
	}
	return mxClockRoom24
}

// mxDateSepW is what dateSep (" · ") takes between the date and the time on the pill: generous for mxWingsText-point
// semibold.
const mxDateSepW = 14

// mxDateRoom is what the date needs in the left wing beside a real notch for its widest, dateW points (the label's
// insets as mxMiniRoom's).
func mxDateRoom(dateW int32) int32 { return dateW + 2 + mxWingsPad + 2 }

// mxClockRect is where the tucked-away clock shows on a display tucked as t in style c: wings with room for the
// time beside a real notch; on the invisible pill a pill just wide enough for it (no gap in its middle: nothing
// hides there). dateW > 0: the date shows too, its widest dateW points: in the left wing beside a real notch (both
// wings as wide as the wider needs), before the time on the pill.
func mxClockRect(t mxTuck, c clockStyle, dateW int32) iRect {
	room := mxClockRoom(c)
	if t.Pill {
		if dateW > 0 {
			room += dateW + mxDateSepW
		}
		return mxWingsRect(t, room+mxWingsPad)
	}
	if dateW > 0 {
		room = max(room, mxDateRoom(dateW))
	}
	return mxWingsRect(t, mxWingsWidth(t, room))
}

// mxClockLabel is where the time sits in the clock's shape w×h (points, top-down: x, w): right-aligned in what
// shows of the right wing beside a real notch, centred on the pill.
func mxClockLabel(t mxTuck, w int32) (x, lw int32, centred bool) {
	if t.Pill {
		return mxWingsPad / 2, w - mxWingsPad, true
	}
	room := (w - t.Area.w()) / 2
	return w - room + 2, room - 2 - mxWingsPad, false
}

// mxDateLabel is where the date sits beside a real notch in the clock's shape w wide (points, x and w): left-aligned
// in the left wing, as the time is right-aligned in the right one.
func mxDateLabel(t mxTuck, w int32) (x, lw int32) {
	room := (w - t.Area.w()) / 2
	return mxWingsPad, room - 2 - mxWingsPad
}
