// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// The Mac Island's side of the look (islanddesign.go), without AppKit so it is tested on any OS: the resting shape on
// a display without a notch, the media part's height and places in the player layout, and the accent.

// mxRestShows: the look shows a resting shape (island.bar on and not Hidden).
func mxRestShows(p IslandPrefs) bool { return p.Bar && p.Look.Rest != RestHidden }

// mxRestLook is the resting shape on a display tucked as t in look st (shows: mxRestShows): behind a notch the
// notch's (the notch is the rest shape there); on a display without one the look's own shape: the Notch hangs from
// the top edge, the Pill and the Line sit in the middle of the menu bar. Else the invisible pill. rad: its corners'
// radius; flush: it sits on the top edge, only its bottom corners round; visible: it is drawn (not see-through).
func mxRestLook(t mxTuck, swell bool, st islandStyle, shows bool) (r iRect, rad float64, flush, visible bool) {
	if !t.Pill || !shows {
		return t.rest(swell), mxNotchRad, true, !t.Pill
	}
	x := t.Area.cx() - st.BarW/2
	y := t.Area.T
	if !st.Hang {
		y += max(t.Area.h()-st.BarH, 0) / 2
	}
	r = iRect{x, y, x + st.BarW, y + st.BarH}
	return r, st.barRad(float64(st.BarH)), st.Hang, true
}

// mxPlayerGeom is the media part's layout in the look's player layout, w points wide (the Mac has no battery ring
// in the card: its ring is in the menu bar).
func mxPlayerGeom(st islandStyle, w int32, it *MediaIslandItem) playerGeom {
	return playerLayout(st.Player, w, it != nil, it == nil || it.CanPrev, it == nil || it.CanNext, false)
}

// mxPlayerH is the media part's height in look st at the open width.
func mxPlayerH(st islandStyle) int32 { return mxPlayerGeom(st, mxMediaExpW, nil).H }

// mxLookAccent is the accent in look l on the Mac's dark or light island: the user's own colour made readable on it
// (legibleAccent), else fallback (the art's or the system's).
func mxLookAccent(l IslandLook, dark bool, fallback uint32) uint32 {
	if l.Accent == 0 {
		return fallback
	}
	body := uint32(0xF2F2F7)
	if dark {
		body = 0x1C1C1E
	}
	return legibleAccent(l.Accent, body, dark)
}
