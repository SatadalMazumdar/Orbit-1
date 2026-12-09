// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"math"
	"time"
	"unsafe"
)

// The status pill on Windows (islandstatus.go): beside the island on its right, the mirror of the floating
// shortcuts on its left — their height, padding, gap, material and shadow — in every phase the island shows (the bar,
// the timer pill, the voice pill, the open island), so what is on stays in sight when the island is tucked away:
//
//	(🔒 ☾ 🔔 ⋯)  ( the open island …                 )  ((🎙) (● 12:04) (✉))
//	             ( The Long and Winding… ◎ ) ((●12:04)(✉))      tucked away: as high as the pill beside it
//
// Icons only; pointing at one says what it is in words at the pill's far end ("Recording the meeting, 12:04"); a
// click opens its controls (a quiet card, IslandStatus.Card) at the top of the open island. It never takes the focus:
// it is drawn into the island's own layered window (no window of its own), its targets relative to the card's corner
// like the shortcuts'. On a screen edge it goes where the shortcuts' rule would put it, mirrored: left when the right
// edge is too near, outside the shortcuts when they are on the same side.

func init() { IslandStatusSupported = true }

const tkStatus tKind = 100 // a status icon: drawn in the status pill (r is relative to the card's corner)

// actStatus prefixes a status icon's target act (its IslandStatus.ID follows).
const actStatus = "status:"

const (
	mStatusDot   = 24  // an icon's tinted round, inside its mFloatBtn cell
	mStatusRec   = 5   // the record sign's radius
	mStatusWords = 260 // the words when pointed at, at most
)

// stp is the status pill's window-thread state.
var stp struct {
	list []IslandStatus // what is on (with the voice card's hearing), as drawn
	open string         // the quiet card a click opened (shown first while the island is open)
	r    rect           // the pill, relative to the card's corner (empty = none)
	base int            // the index of its first target in mw.targets
	c    pillCanvas     // the pill
	out  pillCanvas     // … on its shadow
	comp pillCanvas     // the frame that goes on screen with it
}

// mediaStatusFeed takes what is on (mediaRefresh) and returns the cards the open island lists: the quiet controls
// that an icon now opens are left out (unless it was clicked), with the status pill on.
func mediaStatusFeed(cards []IslandCard, voice IslandCard, hasVoice bool, phase islandPhase, prefs IslandPrefs) []IslandCard {
	if phase != phaseExpanded && phase != phaseSettings {
		stp.open = ""
	}
	defer dictFeed() // the dictation panel's contents (islanddict_windows.go)
	if !statusBeside(prefs) {
		stp.list = nil
		return cards
	}
	var vc *IslandCard
	if hasVoice {
		vc = &voice
	}
	stp.list = statusWith(currentIslandStatus(), vc)
	return statusFirst(statusCards(cards, stp.list, stp.open), stp.open)
}

// mediaStatusOn: the pill shows in phase ph.
func mediaStatusOn(ph islandPhase) bool {
	return len(stp.list) > 0 && statusBeside(mw.prefs) && ph != phaseHidden
}

// mediaStatusTick is how soon the pill must be drawn again (0 = not by itself): its time each second, a lively
// icon's ripple.
func mediaStatusTick(now time.Time) time.Duration {
	if !mediaStatusOn(mw.phase) {
		return 0
	}
	if d := dictTick(); d > 0 { // the dictation panel open: a click off it closes it
		return d
	}
	for _, s := range stp.list {
		if s.Live {
			return voiceTickMs - 15*time.Millisecond
		}
	}
	return statusNextTick(stp.list, now)
}

// statusItem is one icon laid out: its cell (round + time), relative to the pill.
type statusItem struct {
	s     IslandStatus
	cell  rect
	text  string
	cells []int32
}

// mediaStatusLayout lays the pill out beside a W×H island in phase ph: stp.r and a target per icon (appended to
// mw.targets).
func mediaStatusLayout(W, H int32, ph islandPhase, now time.Time) []statusItem {
	stp.r, stp.base = rect{}, len(mw.targets)
	defer dictPanelLayout(W) // the dictation panel hangs from the pill (islanddict_windows.go)
	if !mediaStatusOn(ph) {
		return nil
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	// open, the shortcuts' pill's height; tucked away, the small island's beside it (a thin bar: the slim bar's)
	sh := s(mFloatH)
	if ph != phaseExpanded && ph != phaseSettings {
		sh = min(max(H, s(mSlimBarH)), sh)
	}
	btn := min(sh-s(4), s(mFloatBtn))
	pad, gap, sep := (sh-btn)/2, s(mFloatGap), s(mFloatSep)
	dw, cw := statusDigitW()
	items := make([]statusItem, 0, len(stp.list))
	w := pad
	for i, st := range stp.list {
		if i > 0 {
			w += gap
		}
		it := statusItem{s: st, text: statusText(st, now)}
		cellW := btn
		if it.text != "" {
			var tw int32
			it.cells, tw = statusShape(it.text, dw, cw)
			cellW += s(2) + tw + s(9)
		}
		it.cell = rect{w, pad, w + cellW, pad + btn}
		w += cellW
		items = append(items, it)
	}
	w += pad
	words := ""
	if h := mw.hover - stp.base; mw.hover >= 0 && h >= 0 && h < len(items) {
		words = statusWords(items[h].s, now)
	}
	wordsW := int32(0)
	if words != "" {
		wordsW = min(mediaTextWidth(mfSub, words), s(mStatusWords)) + s(4) + s(12)
	}
	// level with the island's first row while open (as the shortcuts), centred on a small pill; hanging from the same
	// edge as a bar lower than the pill
	band := H
	if ph == phaseExpanded {
		band = min(H, max(s(min(mediaPlayerH(), 64)), sh))
	}
	top := (band - sh) / 2
	switch {
	case band < sh && mediaTop():
		top = 0
	case band < sh:
		top = H - sh
	case !mediaTop():
		top = H - band + (band-sh)/2
	}
	sideOn := mw.sideR.Right > mw.sideR.Left
	scRight := sideOn && mw.sideR.Left >= W
	need := w + sep
	if scRight {
		need += mw.sideR.Right - W
	}
	r, _ := mediaRect()
	mon := monitorAt(mw.mons, r.cx(), r.cy())
	right := statusRight(r.L, r.R, need+pxAt(mShadow, mw.dpi), mon.Work.L, mon.Work.R)
	var left int32
	switch {
	case right && scRight:
		left = mw.sideR.Right + sep
	case right:
		left = W + sep
	case sideOn && !scRight:
		left = mw.sideR.Left - sep - w - wordsW
	default:
		left = -sep - w - wordsW
	}
	off := left // the icons' x in the pill: the words go at the far end (right of them on the right, left on the left)
	if !right {
		off = left + wordsW
	}
	stp.r = rect{left, top, left + w + wordsW, top + sh}
	for i := range items {
		c := items[i].cell
		ab := rect{off + c.Left, top + c.Top, off + c.Right, top + c.Bottom}
		mw.targets = append(mw.targets, miTarget{r: ab, hit: grow(ab, gap/2, pad), kind: tkStatus,
			act: actStatus + items[i].s.ID, card: items[i].s.Card, text: items[i].s.Words})
		items[i].cell = rect{ab.Left - left, ab.Top - top, ab.Right - left, ab.Bottom - top}
	}
	return items
}

// statusDigitW is the time's cell widths at the current DPI: the widest digit, and the colon.
func statusDigitW() (digit, colon int32) {
	for d := '0'; d <= '9'; d++ {
		digit = max(digit, mediaTextWidth(mfTitle, string(d)))
	}
	return digit, mediaTextWidth(mfTitle, ":")
}

// mediaStatusRender lays the pill out and draws it, and puts the frame on screen together: the card (with the
// floating shortcuts when they show, mediaSideRender) and the pill. ca fades it with the content.
func mediaStatusRender(lk islandLook, now time.Time, ph islandPhase, ca float64) {
	items := mediaStatusLayout(mw.curW, mw.curH, ph, now)
	sr := stp.r
	if sr.Right <= sr.Left || mw.out.bmp == 0 {
		return
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	sw, sh := sr.Right-sr.Left, sr.Bottom-sr.Top
	c := &stp.c
	if !c.ensure(sw, sh) {
		return
	}
	px := c.begin()
	rad := float64(sh) / 2
	fw, fh := float64(sw), float64(sh)
	c.fillRoundShade(px, rect{0, 0, sw, sh}, rad, func(x, y int32) uint32 {
		return mix(lk.edge0, lk.edge1, float64(y)/fh)
	}, 0, true)
	c.fillRoundShade(px, rect{1, 1, sw - 1, sh - 1}, rad-1, func(x, y int32) uint32 {
		t := min(max(0.78*float64(x)/fw+0.22*float64(y)/fh, 0), 1)
		return mix(lk.body0, lk.body1, t*t*(3-2*t))
	}, 0, false)
	mid := mix(lk.body0, lk.body1, 0.5)
	var labels []label
	hovered := mw.hover - stp.base
	for i, it := range items {
		acc := cardAccent(IslandCard{Accent: it.s.Accent}, mw.dark, lk.accent)
		btn := it.cell.Bottom - it.cell.Top
		d := min(s(mStatusDot), btn-s(2))
		dot := rect{it.cell.Left + (btn-d)/2, it.cell.Top + (btn-d)/2, it.cell.Left + (btn-d)/2 + d, it.cell.Top + (btn-d)/2 + d}
		cx, cy, r := float64(dot.Left+dot.Right)/2, float64(dot.Top+dot.Bottom)/2, float64(d)/2
		fill := 0.24
		if i == hovered {
			fill = 0.34
		}
		if it.s.Live { // it hears you, Claude writes: a ripple leaves the round, which breathes with it (as the mic card)
			ph := float64(now.UnixNano()%int64(voicePulse)) / float64(voicePulse)
			c.strokeArc(px, cx, cy, r+1+ph*float64(min(s(3), (sh-d)/2-1)), float64(s(2)), 0, 2*math.Pi, acc, 0.55*(1-ph)*(1-ph))
			fill += 0.08 * (0.5 + 0.5*math.Cos(2*math.Pi*ph))
		}
		bg := mix(mid, acc, fill)
		c.fillRound(px, dot, r, bg, false)
		if it.s.Icon == "record" { // the record sign: a solid round, as the timer pill draws it
			rr := s(mStatusRec)
			c.fillRound(px, rect{int32(cx) - rr, int32(cy) - rr, int32(cx) + rr, int32(cy) + rr}, float64(rr), acc, false)
		} else {
			labels = append(labels, label{mfIcon, legibleOn(acc, lk.fg, 4.5, bg), islandGlyph(it.s.Icon), dot, dtText | dtCenter}) // small glyphs: as legible as text
		}
		x := it.cell.Left + btn + s(2)
		for j, ch := range []rune(it.text) { // each character in its own cell: the digits never shift
			cw := it.cells[j]
			labels = append(labels, label{mfTitle, lk.fg, string(ch), rect{x, it.cell.Top, x + cw, it.cell.Bottom}, dtText | dtCenter})
			x += cw
		}
	}
	if hovered >= 0 && hovered < len(items) {
		if words := statusWords(items[hovered].s, now); words != "" {
			first, last := items[0].cell, items[len(items)-1].cell
			wr := rect{last.Right + s(4), 0, sw - s(12), sh}
			if first.Left > s(mFloatPad)+s(4) { // the pill is left of the island: the words at its left
				wr = rect{s(12), 0, first.Left - s(4), sh}
			}
			labels = append(labels, label{mfSub, lk.fg, words, wr, dtText})
		}
	}
	if labelSpy != nil {
		labelSpy(c, px, labels)
	}
	procSetBkMode.Call(c.mem, 1) // TRANSPARENT
	old, _, _ := procSelectObject.Call(c.mem, mw.fonts[mfTitle])
	for _, l := range labels {
		drawText(c.mem, mw.fonts[l.font], l.color, l.text, l.r, l.flags)
	}
	procSelectObject.Call(c.mem, old)
	c.finish(px)
	strength := 0.16
	if mw.dark {
		strength = 0.42
	}
	m := mw.shM
	if !c.shadowInto(&stp.out, m, rad, float64(s(3)), float64(s(5)), strength) {
		return
	}
	panel := dictPanelRender(lk, now, stp.base+len(items))
	// the frame so far (the card, with the shortcuts when they show) and the pill, in the card corner's coordinates
	base := mediaFinal()
	bx, by := -(m + mw.offX), -(m + mw.offY) // the frame's top left
	ox, oy := min(bx, sr.Left-m), min(by, sr.Top-m)
	ex, ey := max(bx+base.bw, sr.Right+m), max(by+base.bh, sr.Bottom+m)
	if panel { // … and the dictation panel
		ox, oy = min(ox, dp.r.Left-m), min(oy, dp.r.Top-m)
		ex, ey = max(ex, dp.r.Right+m), max(ey, dp.r.Bottom+m)
	}
	if !stp.comp.ensure(ex-ox, ey-oy) {
		return
	}
	procGdiFlush.Call()
	dst := unsafe.Slice((*uint32)(stp.comp.bits), int(stp.comp.bw)*int(stp.comp.bh))
	clear(dst)
	statusOver(dst, stp.comp.bw, base, bx-ox, by-oy, 1)
	statusOver(dst, stp.comp.bw, &stp.out, sr.Left-m-ox, sr.Top-m-oy, ca)
	if panel {
		statusOver(dst, stp.comp.bw, &dp.out, dp.r.Left-m-ox, dp.r.Top-m-oy, ca)
	}
	mw.offX, mw.offY = -ox-m, -oy-m
	mw.final = &stp.comp
}

// statusOver draws src (premultiplied) over dst (dw px wide) at x0, y0, faded by k.
func statusOver(dst []uint32, dw int32, src *pillCanvas, x0, y0 int32, k float64) {
	sp := unsafe.Slice((*uint32)(src.bits), int(src.bw)*int(src.bh))
	for y := range src.bh {
		row := (y+y0)*dw + x0
		for x := range src.bw {
			p := sp[y*src.bw+x]
			if p == 0 {
				continue
			}
			if k < 1 {
				p = scalePM(p, k)
			}
			a := p >> 24
			i := row + x
			if a == 0xFF || dst[i] == 0 {
				dst[i] = p
				continue
			}
			dst[i] = addPM(p, scalePM(dst[i], float64(255-a)/255))
		}
	}
}

// mediaOnStatus: (x, y), relative to the card's corner, is on the status pill.
func mediaOnStatus(x, y int32) bool {
	return stp.r.Right > stp.r.Left && inRect(stp.r, x, y) || dictOnPanel(x, y)
}

// mediaOnStatusOpen: the status pill counts as the island itself (the open island stays open while the mouse goes
// to it, as with the floating shortcuts). Tucked away, pointing at it names its icons without opening the island.
func mediaOnStatusOpen(x, y int32) bool {
	return (mw.phase == phaseExpanded || mw.phase == phaseSettings) && mediaOnStatus(x, y)
}

// mediaStatusClick is a click on a status icon (false: t isn't one): its controls at the top of the open island,
// opening it for a moment when it was tucked away.
func mediaStatusClick(t miTarget) bool {
	if dictClick(t) { // the dictation's sign and panel (islanddict_windows.go)
		return true
	}
	if t.kind != tkStatus {
		return false
	}
	now := time.Now()
	stp.open = t.card
	mi.Lock()
	if ph := mi.m.phase(now); ph != phaseExpanded && ph != phaseSettings {
		mi.m.peekStatus(now)
	}
	mi.Unlock()
	mediaRefresh()
	return true
}

// mediaStatusFree: the window is gone — its canvases go, and no mouse is on the island any more (a card waiting for
// the mouse to leave must not wait for good).
func mediaStatusFree() {
	stp.c.free()
	stp.out.free()
	stp.comp.free()
	stp.r, stp.open = rect{}, ""
	dictFree()
	mi.Lock()
	mi.m.pointer(time.Now(), false)
	mi.Unlock()
}
