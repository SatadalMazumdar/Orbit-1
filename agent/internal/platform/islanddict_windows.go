// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"strings"
	"time"
)

// The dictation panel on Windows (islanddict.go): it hangs from the status pill, under it (over it when the island
// sits at the screen's bottom), on the island's right; the pill's rule puts it left of the island (outside the
// shortcuts) when the screen's right edge is too near for it. The pill's material, radius and shadow, the answer
// card's type and buttons. Drawn into the island's own layered window, like the pill: it never takes the focus.
//
//	((🎙))                           a click on the dictation's sign opens it, a second click closes it
//	╭──────────────────────────────╮
//	│ Hello world.                  │  dim: earlier dictations still to be typed
//	│ And send it on friday and the │  the dictation being spoken, all of it, the newest 8 lines in view
//	│ (Stop) (Cancel)      English  │  hands-free; the language chip when there is a choice
//	╰──────────────────────────────╯
//
// It closes on a click anywhere else (on the island or off it: the left button is read while it is open) and by
// itself once the agent has nothing more to show (the last text typed).

const (
	mDictW    = 300 // the panel's width
	mDictPad  = 14  // around its text
	mDictGap  = 8   // between the pill and the panel
	mDictRowY = 10  // between the text and the buttons
	mDictPoll = 50 * time.Millisecond
)

// dictRefresh shows a change at once (a variable: tests draw off screen, with no island to refresh).
var dictRefresh = mediaRefresh

// actDict prefixes the panel's targets' acts (DictActStop, DictActCancel, DictActLang follow).
const actDict = "dict:"

// dp is the dictation panel's window-thread state.
var dp struct {
	p     *IslandDictPanel // what it shows (nil: no dictation)
	on    func(string)
	open  bool // the sign was clicked
	r     rect // the panel, relative to the card's corner (empty = none)
	lines []dictLine
	key   dictKey // what lines was laid out for
	c     pillCanvas
	out   pillCanvas
}

type dictKey struct {
	p   string
	w   int32
	dpi uint32
}

// dictFeed takes the panel's contents (mediaStatusFeed): no dictation closes it; a left click off the panel and the
// pill closes it too.
func dictFeed() {
	defer dictFixGone() // a text being fixed: the fix ends with the panel, or with its dictation (islanddictfix_windows.go)
	dp.p, dp.on = currentIslandDict()
	if dp.p == nil || !statusBeside(mw.prefs) {
		dp.open = false
		return
	}
	if dp.open && dictClickedOff() {
		dp.open = false
	}
}

// dictClickedOff: the left button is down off the panel and off the pill (another window, or the island itself).
func dictClickedOff() bool {
	if k, _, _ := procGetAsyncKeyState.Call(vkLButton); k&0x8000 == 0 {
		return false
	}
	pt := cursorPos()
	x, y := pt.X-mw.x, pt.Y-mw.y
	a, _ := dictAnchor()
	return !(dp.r.Right > dp.r.Left && inRect(dp.r, x, y)) && !(a.Right > a.Left && inRect(a, x, y))
}

// dictAnchor is what the panel hangs from: the pill beside the open island, else the closed bar's sign (closed).
func dictAnchor() (a rect, closed bool) {
	if stp.r.Right > stp.r.Left {
		return stp.r, false
	}
	return sg.zone, sg.zone.Right > sg.zone.Left
}

// dictTick: while the panel is open, the left button is read this often.
func dictTick() time.Duration {
	if dp.open && dp.p != nil {
		return mDictPoll
	}
	return 0
}

// dictPanelLayout lays the panel out under the pill (stp.r, already laid out beside a W-wide island in phase ph),
// or with the island closed under the bar's right end, where its sign is: dp.r and its targets (appended to
// mw.targets).
func dictPanelLayout(W int32) {
	dp.r = rect{}
	a, closed := dictAnchor()
	if !dp.open || dp.p == nil || a.Right <= a.Left {
		return
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	pw, pad := s(mDictW), s(mDictPad)
	lines := dictLayout(*dp.p, pw-2*pad)
	lh := s(mAnswerLine)
	fix := dictFixLayout(*dp.p, pw-2*pad) // the typed dictations with Fix, at the top (islanddictfix_windows.go)
	fixH := dictFixHeight(fix, len(lines) > 0)
	n := int32(len(lines))
	if fixH == 0 {
		n = max(n, 1)
	}
	h := pad + fixH + n*lh + pad
	row := dp.p.Buttons && dp.p.Listening || dp.p.Lang != ""
	if row {
		h += s(mDictRowY) + s(mCardBtn) - s(4)
	}
	// beside the pill on its side; the pill's rule (statusRight) for the panel's width when it is on the right; closed,
	// its right edge under the bar's right end (from the bar's left when the screen ends first)
	sep := s(mFloatSep)
	pillRight := !closed && stp.r.Left >= W
	left := a.Right - pw
	if closed {
		if r, _ := mediaRect(); left < 0 && r.L+left < monitorAt(mw.mons, r.cx(), r.cy()).Work.L {
			left = 0
		}
	}
	if pillRight {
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
	top := a.Bottom + s(mDictGap)
	if !mediaTop() {
		top = a.Top - s(mDictGap) - h
	}
	dp.r = rect{left, top, left + pw, top + h}
	dictFixTargets(fix, left+pad, top+pad, pw-2*pad)
	if !row {
		return
	}
	by := dp.r.Bottom - pad + s(4) - s(mCardBtn)
	x := left + pad
	if dp.p.Buttons && dp.p.Listening {
		for _, b := range []struct {
			act, label string
			primary    bool
		}{{DictActStop, "Stop", true}, {DictActCancel, "Cancel", false}} {
			bw := max(mediaTextWidth(mfChip, b.label)+2*s(16), s(64))
			r := rect{x, by, x + bw, by + s(mCardBtn)}
			mw.targets = append(mw.targets, miTarget{r: r, hit: grow(r, s(4), s(3)), act: actDict + b.act, text: b.label,
				sel: b.primary, kind: tkCardBtn})
			x += bw + s(8)
		}
	}
	if l := CleanDisplay(dp.p.Lang, 24); l != "" {
		cw := mediaTextWidth(mfChip, l) + 2*s(12)
		ch := s(mCardBtn) - s(6)
		r := rect{dp.r.Right - pad - cw, by + s(3), dp.r.Right - pad, by + s(3) + ch}
		mw.targets = append(mw.targets, miTarget{r: r, hit: grow(r, s(4), s(6)), act: actDict + DictActLang, text: l,
			kind: tkChip})
	}
}

// dictLayout is the panel's lines in a text width of w (kept while the words and the width stay).
func dictLayout(p IslandDictPanel, w int32) []dictLine {
	k := dictKey{strings.Join(p.Waiting, "\x00") + "\x01" + p.Text + map[bool]string{true: "\x02"}[p.Listening], w, mw.dpi}
	if k == dp.key && dp.lines != nil {
		return dp.lines
	}
	dp.lines = dictPanelText(p, w, func(t string) int32 { return mediaTextWidth(mfBody, t) })
	dp.key = k
	return dp.lines
}

// dictPanelRender draws the laid-out panel on its shadow (dp.out; false: none to draw). base is the index of its
// first target in mw.targets.
func dictPanelRender(lk islandLook, now time.Time, base int) bool {
	if dp.r.Right <= dp.r.Left || dp.p == nil {
		return false
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	pw, ph := dp.r.Right-dp.r.Left, dp.r.Bottom-dp.r.Top
	c := &dp.c
	if !c.ensure(pw, ph) {
		return false
	}
	px := c.begin()
	rad := float64(min(s(mFloatH), ph)) / 2 // the pill's radius
	fw, fh := float64(pw), float64(ph)
	c.fillRoundShade(px, rect{0, 0, pw, ph}, rad, func(x, y int32) uint32 {
		return mix(lk.edge0, lk.edge1, float64(y)/fh)
	}, 0, true)
	c.fillRoundShade(px, rect{1, 1, pw - 1, ph - 1}, rad-1, func(x, y int32) uint32 {
		t := min(max(0.78*float64(x)/fw+0.22*float64(y)/fh, 0), 1)
		return mix(lk.body0, lk.body1, t*t*(3-2*t))
	}, 0, false)
	var labels []label
	pad, lh := s(mDictPad), s(mAnswerLine)
	y := pad
	lines := dictLayout(*dp.p, pw-2*pad)
	fix := dictFixLayout(*dp.p, pw-2*pad)
	labels = append(labels, dictFixDraw(c, px, lk, fix, pad, y, pw-2*pad)...)
	y += dictFixHeight(fix, len(lines) > 0)
	for _, l := range lines {
		col := lk.fg
		if l.dim {
			col = lk.sub
		}
		labels = append(labels, label{mfBody, col, l.text, rect{pad, y, pw - pad + s(2), y + lh}, dtText})
		y += lh
	}
	for i := base; i < len(mw.targets); i++ {
		t := mw.targets[i]
		if !strings.HasPrefix(t.act, actDict) {
			continue
		}
		labels = append(labels, mediaTarget(c, px, t, i == mw.hover, lk, lk.accent, now, -dp.r.Left, -dp.r.Top)...)
	}
	if labelSpy != nil {
		labelSpy(c, px, labels)
	}
	procSetBkMode.Call(c.mem, 1) // TRANSPARENT
	old, _, _ := procSelectObject.Call(c.mem, mw.fonts[mfBody])
	for _, l := range labels {
		drawText(c.mem, mw.fonts[l.font], l.color, l.text, l.r, l.flags)
	}
	procSelectObject.Call(c.mem, old)
	c.finish(px)
	strength := 0.16
	if mw.dark {
		strength = 0.42
	}
	return c.shadowInto(&dp.out, mw.shM, rad, float64(s(3)), float64(s(5)), strength)
}

// dictClick is a click on the dictation's sign or on the panel (false: t is neither): the sign opens or closes the
// panel (the island stays as it is); a button or the chip goes to the agent.
func dictClick(t miTarget) bool {
	if strings.HasPrefix(t.act, actDict) {
		if dictFixClick(strings.TrimPrefix(t.act, actDict)) { // Fix, Save, Cancel (islanddictfix_windows.go)
			return true
		}
		if on := dp.on; on != nil {
			go on(strings.TrimPrefix(t.act, actDict))
		}
		return true
	}
	if t.kind == tkStatus {
		id := strings.TrimPrefix(t.act, actStatus)
		for _, st := range stp.list {
			if st.ID == id && st.Panel {
				dp.open = !dp.open && dp.p != nil
				dictRefresh()
				return true
			}
		}
	}
	dp.open = false // a click on anything else closes it
	return false
}

// dictOnPanel: (x, y), relative to the card's corner, is on the panel.
func dictOnPanel(x, y int32) bool { return dp.r.Right > dp.r.Left && inRect(dp.r, x, y) }

// dictFree: the window is gone.
func dictFree() {
	dictFixFree()
	dp.c.free()
	dp.out.free()
	dp.r, dp.open, dp.lines, dp.key = rect{}, false, nil, dictKey{}
}
