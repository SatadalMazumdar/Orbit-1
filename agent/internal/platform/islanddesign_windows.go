// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// The Windows island in its design (island.design, islanddesign.go): its theme, the tucked-away bar's size and
// text, and the shape — its corners, edge, band, opacity, shadow or glow — that mediaRender fills and puts the
// content on.

// mediaDesign is the island's design now.
func mediaDesign() IslandDesign { return islandDesignOf(mw.prefs.Design) }

// mediaApplyTheme sets the island's dark flag: the design's theme, else the system's (mw.sysDark).
func mediaApplyTheme() { mw.dark = mediaDesign().dark(mw.sysDark) }

// mediaBarTime is the time the tucked-away bar shows ("" = none): with island.showTime, while nothing else is on
// it (a minimal-type bar shows what plays or a waiting card instead); with island.showDate the date before it.
func mediaBarTime(now time.Time) string {
	if !mw.prefs.ShowTime || mediaLayout() == LayoutMinimal && (mw.item != nil || len(mw.cards) > 0) {
		return ""
	}
	if mw.prefs.ShowDate {
		return islandDateTime(now, mediaClockStyle(now), mediaDateStyle(now))
	}
	return islandClock(now, mediaClockStyle(now))
}

// userClock caches the user's clock style; the bar reads it on every layout, the registry at most once a minute.
var userClock struct {
	at    time.Time
	style clockStyle
}

// mediaClockStyle is the user's Windows time format (Settings → Time & language → Region: 12- or 24-hour), from
// the short time format Windows keeps under HKCU\Control Panel\International; unreadable = the 24-hour clock.
func mediaClockStyle(now time.Time) clockStyle {
	if !userClock.at.IsZero() && now.Sub(userClock.at) < time.Minute && now.After(userClock.at) {
		return userClock.style
	}
	f := ""
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE); err == nil {
		f, _, _ = k.GetStringValue("sShortTime")
		k.Close()
	}
	userClock.at, userClock.style = now, clockStyleOf(f)
	return userClock.style
}

// mediaBarTextW is the logical width the bar's time needs: its widest ("00:00", "00:00 PM", with the date its
// widest names), so the bar never jumps as the minutes or the days change.
func mediaBarTextW() int32 {
	var w int32
	now := time.Now()
	date := ""
	if mw.prefs.ShowDate {
		mediaDateStyle(now)
		date = userDate.widest + dateSep
	}
	for _, s := range clockSamples(mediaClockStyle(now)) {
		w = max(w, mediaTextWidth(mfChip, date+s))
	}
	return int32((int64(w)*96 + int64(max(mw.dpi, 1)) - 1) / int64(max(mw.dpi, 1)))
}

// mediaRingRoom is what the battery ring adds to a bar holding text (logical px): the ring and a gap.
const mediaRingRoom = mSlimBarH - 8 + 10

// mediaShapeRect is the shape of a w×h island in its frame: hanging from its edge, the side at the edge reaches
// past the frame by the corner radius, so those corners are square (cut off by the frame).
func mediaShapeRect(w, h int32, rad float64, hang bool) rect {
	r := rect{0, 0, w, h}
	if hang {
		ext := int32(math.Ceil(rad)) + 1
		if mediaTop() {
			r.Top -= ext
		} else {
			r.Bottom += ext
		}
	}
	return r
}

// mediaInset is r e px smaller, except on the side it hangs from (off the frame anyway).
func mediaInset(r rect, e int32, hang bool) rect {
	in := rect{r.Left + e, r.Top + e, r.Right - e, r.Bottom - e}
	if hang {
		if mediaTop() {
			in.Top = r.Top
		} else {
			in.Bottom = r.Bottom
		}
	}
	return in
}

// mediaShape fills the island's shape W×H at radius rad in the design: its edge, then the body inside it (body
// gives the colour at a pixel), blended k of the way from the bar's colour (bar) as the shape grows out of it.
func mediaShape(px []uint32, W, H int32, rad float64, k float64, bar uint32, lk islandLook, body func(x, y int32) uint32) {
	d := mediaDesign()
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	fh := float64(H)
	hang := d.Hang
	r := mediaShapeRect(W, H, rad, hang)
	edgeAt := func(x, y int32) uint32 { return mix(lk.edge0, lk.edge1, float64(y)/fh) }
	e := int32(1)
	switch d.Edge {
	case EdgeNone:
		edgeAt, e = body, 0
	case EdgeRing:
		edgeAt = func(x, y int32) uint32 { return lk.accent }
		e = max(s(max(d.EdgeW, 1)), 1)
	case EdgeLine:
		edgeAt = func(x, y int32) uint32 { return mix(lk.fg, mix(lk.body0, lk.body1, 0.5), 0.35) }
	}
	mw.fillRoundShade(px, r, rad, func(x, y int32) uint32 { return mix(bar, edgeAt(x, y), k) }, 0, true)
	if k <= 0 {
		return
	}
	if e > 0 && H > 2*e && W > 2*e {
		mw.fillRoundShade(px, mediaInset(r, e, hang), max(rad-float64(e), 0), func(x, y int32) uint32 { return mix(bar, body(x, y), k) }, 0, false)
	}
	if d.Edge == EdgeDouble && H > s(20) { // a second hairline a little inside the first
		g := e + s(2)
		in := mediaInset(r, g, hang)
		mw.fillRoundShade(px, in, max(rad-float64(g), 0), func(x, y int32) uint32 { return mix(bar, edgeAt(x, y), k*0.8) }, 0, false)
		mw.fillRoundShade(px, mediaInset(r, g+1, hang), max(rad-float64(g+1), 0), func(x, y int32) uint32 { return mix(bar, body(x, y), k) }, 0, false)
	}
}

// mediaBand draws the design's band on the open island W×H (a line of its colour on one side, or the panel at the
// left): drawn as plain rectangles, the shape's coverage (finish) cuts them to its corners. a: how far the island
// is open (the band fades in with the content).
func mediaBand(px []uint32, W, H int32, lk islandLook, a float64) {
	d := mediaDesign()
	if d.Band == "" || a <= 0 {
		return
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	col := lk.accent
	if d.BandColor != 0 {
		col = d.BandColor
	}
	bw := max(s(d.BandW), 1)
	var r rect
	switch d.Band {
	case BandTop:
		r = rect{0, 0, W, bw}
		if !mediaTop() { // on the side away from the edge it hangs from
			r = rect{0, H - bw, W, H}
		}
	case BandBottom:
		r = rect{0, H - bw, W, H}
		if !mediaTop() {
			r = rect{0, 0, W, bw}
		}
	case BandLeft:
		r = rect{0, 0, bw, H}
	case BandPanel:
		r, col = rect{0, 0, min(bw, W/3), H}, mix(lk.body0, lk.body1, 0.5)
		if mw.dark {
			col = mix(col, 0x000000, 0.28)
		} else {
			col = mix(col, 0x000000, 0.06)
		}
	}
	for y := max(r.Top, 0); y < min(r.Bottom, mw.bh); y++ {
		for x := max(r.Left, 0); x < min(r.Right, mw.bw); x++ {
			i := y*mw.bw + x
			px[i] = mix(px[i]&0xFFFFFF, col, a)
		}
	}
}

// mediaSeeThrough makes the body see-through by the design's Alpha (its content with it).
func mediaSeeThrough() {
	a := mediaDesign().Alpha
	if a <= 0 || a >= 1 {
		return
	}
	for i, m := range mw.mask {
		mw.mask[i] = uint8(float64(m)*a + 0.5)
	}
}

// shadowTint is shadowInto with a colour (col: 0 = black, else a glow of that colour) and a shape that hangs from
// the frame's top (hangTop) or bottom (hangBot): its corners there are square, so the shadow has none either.
func (c *pillCanvas) shadowTint(out *pillCanvas, m int32, rad, dy, sigma, strength float64, col uint32, hangTop, hangBot bool) bool {
	if !out.ensure(c.bw+2*m, c.bh+2*m) {
		return false
	}
	procGdiFlush.Call()
	dst := unsafe.Slice((*uint32)(out.bits), int(out.bw)*int(out.bh))
	src := unsafe.Slice((*uint32)(c.bits), int(c.bw)*int(c.bh))
	top, bot := float64(m), float64(m+c.bh)
	if hangTop {
		top -= rad + 1
	}
	if hangBot {
		bot += rad + 1
	}
	cx, cy := float64(out.bw)/2, (top+bot)/2+dy
	hw, hh := float64(c.bw)/2, (bot-top)/2
	rad = min(rad, hw, hh)
	cr, cg, cb := float64(col>>16&0xFF), float64(col>>8&0xFF), float64(col&0xFF)
	for y := range out.bh {
		for x := range out.bw {
			var p uint32
			sx, sy := x-m, y-m
			if sx >= 0 && sy >= 0 && sx < c.bw && sy < c.bh {
				p = src[sy*c.bw+sx]
			}
			if p>>24 == 0xFF || strength <= 0 {
				dst[y*out.bw+x] = p
				continue
			}
			qx, qy := math.Abs(float64(x)+0.5-cx)-(hw-rad), math.Abs(float64(y)+0.5-cy)-(hh-rad)
			d := math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - rad
			a := strength
			if d > 0 {
				a *= math.Exp(-d * d / (2 * sigma * sigma))
			}
			if a < 5.0/255 {
				a = 0
			}
			pa := float64(p >> 24)
			k := a * (255 - pa) / 255 // the shadow's share under the pill's own alpha
			sa := uint32(k*255 + 0.5)
			ch := func(v float64, sh uint) uint32 { return min(uint32(v*k+0.5)+p>>sh&0xFF, 0xFF) << sh }
			dst[y*out.bw+x] = (p>>24+sa)<<24 | ch(cr, 16) | ch(cg, 8) | ch(cb, 0)
		}
	}
	return true
}
