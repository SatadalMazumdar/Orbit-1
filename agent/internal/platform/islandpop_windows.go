// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"slices"
	"strings"
	"time"
)

// A status icon's controls in a small panel of their own (IslandStatus.Pop: voice commands'), hanging from the pill
// beside the open island like the dictation panel (islanddict_windows.go), not a row in the island's list:
//
//	((🎙))
//	╭────────────────────────────────╮
//	│ (🎙) Voice commands            │
//	│      Listening for “Orbit”     │
//	│ (Pause) (Turn off)             │
//	╰────────────────────────────────╯
//
// It shows the quiet card the icon owns (IslandStatus.Card) as the agent shows it now; its buttons answer that card,
// exactly as the row in the island did. A second click on the icon, a click anywhere else, the island closing or
// the icon going (voice commands turned off) closes it. Drawn into the island's own window: it never takes the focus.

const (
	mPopW   = 280 // the panel's width
	mPopPad = 12
	mPopDot = 32 // the icon's round
	mPopTxt = 38 // the title and the text beside it
)

// pp is the panel's window-thread state.
var pp struct {
	open string      // the card a click opened (its icon's IslandStatus.Card; "" = closed)
	card *IslandCard // that card as the agent shows it now
	r    rect        // the panel, relative to the card's corner (empty = none)
	base int         // its first target in mw.targets
	c    pillCanvas
	out  pillCanvas
}

// popFeed takes what is on (mediaStatusFeed): the island closing, the icon or its card going, or a click off the
// panel and the pill closes it.
func popFeed(list []IslandStatus, cards []IslandCard, phase islandPhase) {
	pp.card = nil
	if pp.open == "" {
		return
	}
	i := slices.IndexFunc(cards, func(c IslandCard) bool { return c.ID == pp.open })
	owned := slices.ContainsFunc(list, func(s IslandStatus) bool { return s.Pop && s.Card == pp.open })
	if phase != phaseExpanded && phase != phaseSettings || !owned || i < 0 || popClickedOff() {
		pp.open = ""
		return
	}
	c := cards[i]
	pp.card = &c
}

// popClickedOff: the left button is down off the panel and off the pill.
func popClickedOff() bool {
	if k, _, _ := procGetAsyncKeyState.Call(vkLButton); k&0x8000 == 0 {
		return false
	}
	pt := cursorPos()
	x, y := pt.X-mw.x, pt.Y-mw.y
	return !(pp.r.Right > pp.r.Left && inRect(pp.r, x, y)) && !(stp.r.Right > stp.r.Left && inRect(stp.r, x, y))
}

// popTick: while the panel is open, the left button is read this often.
func popTick() time.Duration {
	if pp.open != "" {
		return mDictPoll
	}
	return 0
}

// popLayout lays the panel out under the pill (stp.r, already laid out beside a W-wide island): pp.r and its
// buttons' targets (appended to mw.targets).
func popLayout(W int32) {
	pp.r, pp.base = rect{}, len(mw.targets)
	c := pp.card
	if pp.open == "" || c == nil || stp.r.Right <= stp.r.Left {
		return
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	pw, pad := s(mPopW), s(mPopPad)
	h := pad + s(mPopTxt)
	if len(c.Buttons) > 0 {
		h += s(8) + s(mCardBtn)
	}
	h += pad
	sep := s(mFloatSep)
	left := stp.r.Right - pw
	if stp.r.Left >= W { // the pill on the island's right: the panel from its left, unless the screen ends first
		left = stp.r.Left
		r, _ := mediaRect()
		mon := monitorAt(mw.mons, r.cx(), r.cy())
		if !statusRight(r.L, r.R, left-W+pw+pxAt(mShadow, mw.dpi), mon.Work.L, mon.Work.R) {
			left = -sep - pw
			if mw.sideR.Right > mw.sideR.Left && mw.sideR.Left < 0 { // the shortcuts on the left: outside them
				left = mw.sideR.Left - sep - pw
			}
		}
	}
	top := stp.r.Bottom + s(mDictGap)
	if !mediaTop() {
		top = stp.r.Top - s(mDictGap) - h
	}
	pp.r = rect{left, top, left + pw, top + h}
	x, by := left+pad, top+pad+s(mPopTxt)+s(8)
	for _, b := range c.Buttons {
		name := CleanDisplay(b.Label, 24)
		bw := max(mediaTextWidth(mfChip, name)+2*s(16), s(64))
		r := rect{x, by, x + bw, by + s(mCardBtn)}
		mw.targets = append(mw.targets, miTarget{r: r, hit: grow(r, s(4), s(3)), act: actCardBtn + b.ID, text: name,
			sel: b.Primary, kind: tkCardBtn, card: c.ID})
		x += bw + s(8)
	}
}

// popRender draws the laid-out panel on its shadow (pp.out; false: none).
func popRender(lk islandLook, now time.Time) bool {
	c := pp.card
	if pp.r.Right <= pp.r.Left || c == nil {
		return false
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	pw, ph := pp.r.Right-pp.r.Left, pp.r.Bottom-pp.r.Top
	cv := &pp.c
	if !cv.ensure(pw, ph) {
		return false
	}
	px := cv.begin()
	rad := float64(min(s(mFloatH), ph)) / 2 // the pill's radius
	statusMaterial(cv, px, pw, ph, rad, lk)
	acc := cardAccent(*c, mw.dark, lk.accent)
	mid := mix(lk.body0, lk.body1, 0.5)
	pad, d := s(mPopPad), s(mPopDot)
	ty := pad + (s(mPopTxt)-d)/2
	ic := rect{pad, ty, pad + d, ty + d}
	cv.fillRound(px, ic, float64(d)/2, mix(mid, acc, 0.24), false)
	labels := []label{{mfIcon, legibleOn(acc, lk.fg, 3, mix(mid, acc, 0.24)), islandGlyph(cardIcon(*c)), ic, dtText | dtCenter}}
	tx, my := ic.Right+s(10), pad+s(mPopTxt)/2
	if c.Text != "" {
		labels = append(labels, label{mfTitle, lk.fg, cardTitle(*c), rect{tx, my - s(19), pw - pad, my + s(1)}, dtText},
			label{mfSub, lk.sub, CleanDisplay(c.Text, 80), rect{tx, my + s(1), pw - pad, my + s(18)}, dtText})
	} else {
		labels = append(labels, label{mfTitle, lk.fg, cardTitle(*c), rect{tx, pad, pw - pad, pad + s(mPopTxt)}, dtText})
	}
	for i := pp.base; i < len(mw.targets); i++ {
		t := mw.targets[i]
		if t.kind != tkCardBtn || t.card != c.ID || !strings.HasPrefix(t.act, actCardBtn) {
			continue
		}
		labels = append(labels, mediaTarget(cv, px, t, i == mw.hover, lk, acc, now, -pp.r.Left, -pp.r.Top)...)
	}
	if labelSpy != nil {
		labelSpy(cv, px, labels)
	}
	procSetBkMode.Call(cv.mem, 1) // TRANSPARENT
	old, _, _ := procSelectObject.Call(cv.mem, mw.fonts[mfTitle])
	for _, l := range labels {
		drawText(cv.mem, mw.fonts[l.font], l.color, l.text, l.r, l.flags)
	}
	procSelectObject.Call(cv.mem, old)
	cv.finish(px)
	return cv.shadowInto(&pp.out, mw.shM, rad, float64(s(3)), float64(s(5)), statusShadow())
}

// popClick is a click on an icon whose controls pop up (it opens or closes the panel: true), or on anything else (it
// closes the panel unless it is one of its buttons, which go to the agent as the card's: false).
func popClick(t miTarget) bool {
	if t.kind == tkStatus {
		id := strings.TrimPrefix(t.act, actStatus)
		for _, st := range stp.list {
			if st.ID == id && st.Pop && st.Card != "" {
				if pp.open == st.Card {
					pp.open = ""
				} else {
					pp.open = st.Card
				}
				return true
			}
		}
	}
	if pp.open == "" || t.kind != tkCardBtn || t.card != pp.open {
		pp.open = ""
	}
	return false
}

// popOn: (x, y), relative to the card's corner, is on the panel.
func popOn(x, y int32) bool { return pp.r.Right > pp.r.Left && inRect(pp.r, x, y) }

// popFree: the window is gone.
func popFree() {
	pp.c.free()
	pp.out.free()
	pp.r, pp.open, pp.card = rect{}, "", nil
}
