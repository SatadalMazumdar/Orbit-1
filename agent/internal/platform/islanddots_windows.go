// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"math"
	"time"
)

// The closed island's sign on Windows (islanddots.go): four small dots at the right end of the bar itself — the slim
// bar, the time's bar, the battery ring's small round, the compact pill, the timer pill — never a second shape beside
// it. While a sign is on the shape is wider by its room (the morph eases it out and back); the plain line or the rest
// pill becomes a small round holding just the dots. Drawn into the bar's own canvas, so it moves with the bar.
//
//	( ♫ The Long and Winding…  ◔  ····)      the slim bar (Minimal): the dots after the ring
//	( ◔ ····)                                 the ring's round (Classic, Compact): the round grows by the dots
//	( ····)                                   the line or the rest pill: a small round of its own
//	( ● 12:04 )   ( ● ···)                    a meeting alone, and with a dictation over it
//
// Pointing at the sign says what it is in a small tip under the bar's right end (the island stays tucked away); a
// click opens the dictation panel there during a dictation or Fix, else the island with that thing's controls.

// The sign's size, logical px.
const (
	signDot   = 5.0 // a dot's diameter
	signGap   = 3.5 // between two dots
	signLeadK = 1.25
	signRec   = 8 // the meeting's dot alone (with its time)
	signRecT  = 5 // … between it and the time
	signInL   = 4 // between the bar's other content and the sign (that content keeps its own padding)
	signInR   = 11
	signTipH  = 24
	signTipY  = 6 // between the bar and the tip
)

// sg is the sign's window-thread state.
var sg struct {
	cur    barSign   // what shows (the last one while it fades out)
	key    string    // its sign: another one restarts the motion
	inAt   time.Time // the sign came (its fade in)
	since  time.Time // the current sign began (its motion's clock)
	gone   time.Time // it ended (fading out; zero: on)
	level  float64   // the voice's level, smoothed
	lvlAt  time.Time
	zone   rect // where it is in the bar, relative to the card's corner (empty: not drawn now)
	target int  // its target in mw.targets (-1: none)
	tip    rect // the words when pointed at (empty: none)
	tipC   pillCanvas
	tipOut pillCanvas
}

// signFeed takes what is on (mediaStatusFeed): the sign starts, changes, or starts fading out.
func signFeed(list []IslandStatus, beside bool, now time.Time) {
	b := barSign{}
	if beside {
		b = barSignOf(list)
	}
	switch {
	case b.on():
		key := b.Top.ID + "\x00" + b.Top.Sign
		switch {
		case !sg.cur.on() || !sg.gone.IsZero() && now.Sub(sg.gone).Seconds() >= signFade:
			sg.inAt, sg.since = now, now
		case !sg.gone.IsZero(): // back while fading out: in again from about where it was
			sg.inAt = now.Add(-time.Duration(signOut(now) * signFade * float64(time.Second)))
			if key != sg.key {
				sg.since = now
			}
		case key != sg.key:
			sg.since = now
		}
		sg.cur, sg.key, sg.gone = b, key, time.Time{}
	case !beside || !mw.anim || !sg.cur.on():
		sg.cur, sg.key, sg.gone = barSign{}, "", time.Time{}
	case sg.gone.IsZero():
		sg.gone = now // it fades out in its room, then the shape eases back
	case now.Sub(sg.gone).Seconds() >= signFade:
		sg.cur, sg.key, sg.gone = barSign{}, "", time.Time{}
	}
}

// signOut is the fading-out sign's remaining opacity (1 while it is on).
func signOut(now time.Time) float64 {
	if sg.gone.IsZero() {
		return 1
	}
	return 1 - signIn(now.Sub(sg.gone).Seconds(), mw.anim)
}

// signOn: the closed island shows a sign (and reserves its room) in phase ph.
func signOn(ph islandPhase) bool {
	return sg.cur.on() && statusBeside(mw.prefs) && (ph == phaseBar || ph == phaseCompact || ph == phaseMini)
}

// signDPI is a logical length at the island's DPI, unrounded.
func signDPI(v float64) float64 { return v * float64(max(mw.dpi, 1)) / 96 }

// signTimeCells is the meeting's time as the sign lays it out (each digit in its own cell: it never shifts), and
// the width it reserves: at least "00:00", so the room doesn't change before an hour.
func signTimeCells(now time.Time) (text string, cells []int32, w int32) {
	text = statusText(sg.cur.Top, now)
	if sg.cur.HasLead {
		text = statusText(sg.cur.Lead, now)
	}
	dw, cw := signDigitW()
	cells, w = statusShape(text, dw, cw)
	_, least := statusShape("00:00", dw, cw)
	return text, cells, max(w, least)
}

// signDigitW is the bar's small digits' cell widths: the widest digit, and the colon.
func signDigitW() (digit, colon int32) {
	for d := '0'; d <= '9'; d++ {
		digit = max(digit, mediaTextWidth(mfChip, string(d)))
	}
	return digit, mediaTextWidth(mfChip, ":")
}

// signW is the sign's width in device px: the four dots, or with a meeting on the wider of them and its dot and
// time (reserved while the meeting lasts, so nothing moves when a dictation takes over).
func signW(now time.Time) int32 {
	w := int32(math.Ceil(signDPI(4*signDot + 3*signGap)))
	if sg.cur.meeting() {
		_, _, tw := signTimeCells(now)
		w = max(w, pxAt(signRec, mw.dpi)+pxAt(signRecT, mw.dpi)+tw)
	}
	return w
}

// signRoom is what the sign adds at the right end of a shape holding something else (logical px; 0: none).
func signRoom() int32 {
	if !sg.cur.on() || !statusBeside(mw.prefs) {
		return 0
	}
	px := signW(mediaClock()) + pxAt(signInL, mw.dpi) + pxAt(signInR, mw.dpi)
	return logicalUp(px)
}

// signAlone is the small round holding only the sign (logical px), the line's or the rest pill's while one is on.
func signAlone() int32 {
	return logicalUp(signW(mediaClock()) + 2*pxAt(signInR, mw.dpi))
}

// signPx is the sign's room in device px while it shows in phase ph (0: none): what the bar's other content leaves.
func signPx(ph islandPhase) int32 {
	if !signOn(ph) {
		return 0
	}
	return pxAt(signRoom(), mw.dpi)
}

// signBare: the tucked-away bar holds nothing but the sign (the line or the rest pill without the time, the ring or
// what plays: mediaBarSize's last case).
func signBare() bool {
	return !(mediaStyle().BarText && (mw.item != nil || cardsWaiting(mw.cards))) && mediaBarTime(mediaClock()) == "" &&
		!mediaRingOn()
}

func logicalUp(px int32) int32 {
	return int32((int64(px)*96 + int64(max(mw.dpi, 1)) - 1) / int64(max(mw.dpi, 1)))
}

// mediaSignDraw draws the sign at the right end of the W×H shape in phase ph (into px) and adds its target; it
// returns the time's labels.
func mediaSignDraw(c *pillCanvas, px []uint32, W, H int32, ph islandPhase, lk islandLook, now time.Time) []label {
	sg.zone, sg.target = rect{}, -1
	if !signOn(ph) {
		return nil
	}
	sw := signW(now)
	x1 := W - pxAt(signInR, mw.dpi)
	x0 := x1 - sw
	if ph == phaseBar && signBare() { // the bar holds nothing else: the sign in its middle
		x0 = (W - sw) / 2
		x1 = x0 + sw
	}
	sg.zone = rect{max(x0-pxAt(signInL, mw.dpi), 0), 0, W, H}
	words := signWords(sg.cur, now)
	sg.target = len(mw.targets)
	mw.targets = append(mw.targets, miTarget{r: sg.zone, kind: tkStatus, act: actStatus + sg.cur.Top.ID,
		card: sg.cur.Top.Card, text: words})
	fade := signIn(now.Sub(sg.inAt).Seconds(), mw.anim) * signOut(now)
	if fade <= 0 {
		return nil
	}
	if dt := now.Sub(sg.lvlAt).Seconds(); dt > 0 { // the level rises fast and falls slowly: speech, not noise
		target := islandLevelAt(now)
		k := 1 - math.Exp(-dt/0.25)
		if target > sg.level {
			k = 1 - math.Exp(-dt/0.05)
		}
		sg.level += (target - sg.level) * min(max(k, 0), 1)
		sg.lvlAt = now
	} else if sg.lvlAt.IsZero() {
		sg.lvlAt = now
	}
	t := now.Sub(sg.since).Seconds()
	cy := float64(H) / 2
	D, G := signDPI(signDot), signDPI(signGap)
	b := sg.cur
	if b.Top.ID == statusMeetID && b.Top.Sign != SignHeld { // the meeting alone: its dot breathing, then its time
		rd := float64(pxAt(signRec, mw.dpi))
		sc, al := signBreath(now.Sub(sg.inAt).Seconds(), mw.anim)
		c.fillDot(px, float64(x0)+rd/2, cy, rd/2*sc, signColor(b.Top.Sign, lk), al*fade)
		text, cells, _ := signTimeCells(now)
		var labels []label
		x := x0 + pxAt(signRec, mw.dpi) + pxAt(signRecT, mw.dpi)
		col := mix(mix(lk.body0, lk.body1, 0.5), lk.fg, fade)
		for i, ch := range []rune(text) {
			labels = append(labels, label{mfChip, col, string(ch), rect{x, 0, x + cells[i], H - pxAt(1, mw.dpi)}, dtText | dtCenter})
			x += cells[i]
		}
		return labels
	}
	// the dots from the sign's right end (a meeting's reserved width: its dot stays at the left, where it was alone)
	cx := func(i int) float64 { return float64(x1) - D/2 - float64(3-i)*(D+G) }
	first := 0
	if b.HasLead { // the meeting's dot stays the first of the four
		first = 1
		rd := D * signLeadK
		lx := float64(x0) + rd/2
		cx0 := cx
		cx = func(i int) float64 {
			if i == 0 {
				return lx
			}
			return cx0(i)
		}
		col := signColor(b.Lead.Sign, lk)
		if b.Lead.Sign == SignHeld {
			c.ringDot(px, cx(0), cy, rd/2, max(signDPI(1.2), 1), col, fade)
		} else {
			sc, al := signBreath(now.Sub(sg.inAt).Seconds(), mw.anim)
			c.fillDot(px, cx(0), cy, rd/2*sc, col, al*fade)
		}
	}
	col := signColor(b.Top.Sign, lk)
	switch b.Top.Sign {
	case SignHeld: // still, hollow
		for i := first; i < 4; i++ {
			c.ringDot(px, cx(i), cy, D/2, max(signDPI(1.2), 1), col, fade)
		}
	case SignDone: // the dots settle into a check
		move, stroke := signSettle(t, mw.anim)
		left, right := cx(first)-D/2, cx(3)+D/2
		pts := signCheck((left+right)/2, cy, D)
		goal := pts
		if first == 1 {
			goal = [4][2]float64{pts[0], pts[1], pts[3], pts[3]}
		}
		w := D * 0.62
		for i := first; i < 4; i++ {
			g := goal[i-first]
			x, y := cx(i)+(g[0]-cx(i))*move, cy+(g[1]-cy)*move
			r := D / 2 * (1 - (1-0.62)*move)
			c.fillDot(px, x, y, r, col, fade*(1-stroke))
		}
		if stroke > 0 {
			c.strokePoly(px, pts[:], w, stroke, col, fade)
		}
	default:
		poses := signDots(b.Top.Sign, t, sg.level, mw.anim)
		for i := first; i < 4; i++ {
			p := poses[i]
			c.fillDot(px, cx(i), cy-p.Y*D, D/2*p.Scale, col, p.Alpha*fade)
		}
	}
	return nil
}

// signCheck is the check the dots settle into, centred on (cx, cy) for dots D px wide: its start, its corner, a
// point along its long arm, its end.
func signCheck(cx, cy, D float64) [4][2]float64 {
	a := [2]float64{cx - 1.35*D, cy + 0.05*D}
	b := [2]float64{cx - 0.45*D, cy + 0.9*D}
	e := [2]float64{cx + 1.35*D, cy - 0.95*D}
	m := [2]float64{(b[0] + e[0]) / 2, (b[1] + e[1]) / 2}
	return [4][2]float64{a, b, m, e}
}

// signColor is a sign's colour from the island's palette: hearing and a check in the live colour, writing in the
// text's, Claude in the island's accent, a recording red, a meeting listened to live, paused amber.
func signColor(sign string, lk islandLook) uint32 {
	switch sign {
	case SignHear, SignDone, SignListen:
		return cardAccent(IslandCard{Accent: "live"}, mw.dark, lk.accent)
	case SignThink:
		return lk.accent
	case SignRec:
		return cardAccent(IslandCard{Accent: "bad"}, mw.dark, lk.accent)
	case SignHeld:
		return cardAccent(IslandCard{Accent: "warn"}, mw.dark, lk.accent)
	}
	return lk.fg
}

// signTick is how soon the sign must be drawn again (0: not by itself): every display frame while its dots move
// (60 a second), half that while only the meeting's dot breathes, its time each second, the end of a fade.
func signTick(now time.Time) time.Duration {
	if !sg.cur.on() {
		return 0
	}
	var d time.Duration
	want := func(w time.Duration) {
		if w > 0 && (d == 0 || w < d) {
			d = w
		}
	}
	if !sg.gone.IsZero() { // fading out, then its room goes
		want(time.Millisecond)
		if left := sg.gone.Add(time.Duration(signFade * float64(time.Second))).Sub(now); left > 0 {
			want(left)
		}
	}
	if !signOn(mw.phase) {
		return d
	}
	if mw.anim {
		t := now.Sub(sg.since).Seconds()
		switch top := sg.cur.Top.Sign; {
		case now.Sub(sg.inAt).Seconds() < signFade, top == SignHear, top == SignWrite, top == SignThink,
			top == SignDone && t < signCheckIn:
			want(time.Millisecond) // mediaFrame adds its 15 ms: a frame every 16 ms
		case top == SignRec, top == SignListen, sg.cur.HasLead && sg.cur.Lead.Sign != SignHeld:
			want(18 * time.Millisecond)
		}
	}
	if sg.cur.meeting() {
		want(statusNextTick([]IslandStatus{sg.cur.Top, sg.cur.Lead}, now))
	}
	return d
}

// signOnZone: (x, y), relative to the card's corner, is on the closed bar's sign (it names itself there instead of
// opening the island).
func signOnZone(x, y int32) bool {
	return sg.zone.Right > sg.zone.Left && inRect(sg.zone, x, y) && mw.phase != phaseExpanded && mw.phase != phaseSettings
}

// signTipLayout: pointing at the sign, its words in a small tip under the bar's right end (over it at the bottom of
// the screen); none while the dictation panel is open there.
func signTipLayout(W, H int32, now time.Time) string {
	sg.tip = rect{}
	if sg.target < 0 || mw.hover != sg.target || dp.open {
		return ""
	}
	words := signWords(sg.cur, now)
	if words == "" {
		return ""
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	w := min(mediaTextWidth(mfSub, words), s(mStatusWords)) + 2*s(12)
	h := s(signTipH)
	left := W - w
	if r, _ := mediaRect(); left < 0 { // never past the screen's left edge
		mon := monitorAt(mw.mons, r.cx(), r.cy())
		left = max(left, mon.Work.L-r.L)
	}
	top := H + s(signTipY)
	if !mediaTop() {
		top = -s(signTipY) - h
	}
	sg.tip = rect{left, top, left + w, top + h}
	return words
}

// signTipRender draws the tip on its shadow (sg.tipOut; false: none).
func signTipRender(lk islandLook, words string) bool {
	if sg.tip.Right <= sg.tip.Left {
		return false
	}
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	tw, th := sg.tip.Right-sg.tip.Left, sg.tip.Bottom-sg.tip.Top
	c := &sg.tipC
	if !c.ensure(tw, th) {
		return false
	}
	px := c.begin()
	rad := float64(th) / 2
	statusMaterial(c, px, tw, th, rad, lk)
	l := label{mfSub, lk.fg, words, rect{s(12), 0, tw - s(10), th}, dtText}
	if labelSpy != nil {
		labelSpy(c, px, []label{l})
	}
	procSetBkMode.Call(c.mem, 1) // TRANSPARENT
	old, _, _ := procSelectObject.Call(c.mem, mw.fonts[mfSub])
	drawText(c.mem, mw.fonts[l.font], l.color, l.text, l.r, l.flags)
	procSelectObject.Call(c.mem, old)
	c.finish(px)
	return c.shadowInto(&sg.tipOut, mw.shM, rad, float64(s(3)), float64(s(5)), statusShadow())
}

// signFree: the window is gone.
func signFree() {
	sg.tipC.free()
	sg.tipOut.free()
	sg.zone, sg.tip, sg.target = rect{}, rect{}, -1
}

// ---- drawing --------------------------------------------------------------------------------------------------

// fillDot blends an anti-aliased disc of radius r around (cx, cy) (sub-pixel: it moves smoothly) at opacity a.
func (c *pillCanvas) fillDot(px []uint32, cx, cy, r float64, col uint32, a float64) {
	if r <= 0 || a <= 0 {
		return
	}
	for y := max(int32(cy-r-1), 0); y < min(int32(cy+r+2), c.bh); y++ {
		for x := max(int32(cx-r-1), 0); x < min(int32(cx+r+2), c.bw); x++ {
			d := math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) - r
			if k := min(max(0.5-d, 0), 1) * min(a, 1); k > 0 {
				i := y*c.bw + x
				px[i] = mix(px[i]&0xFFFFFF, col, k)
			}
		}
	}
}

// ringDot is a hollow dot: a ring wd wide whose outside is r.
func (c *pillCanvas) ringDot(px []uint32, cx, cy, r, wd float64, col uint32, a float64) {
	c.strokeArc(px, cx, cy, r-wd/2, wd, 0, 2*math.Pi, col, min(a, 1))
}

// strokePoly blends an anti-aliased line wd wide with round ends and joins through pts, drawn from its start for
// frac of its length (0..1), at opacity a.
func (c *pillCanvas) strokePoly(px []uint32, pts [][2]float64, wd, frac float64, col uint32, a float64) {
	if len(pts) < 2 || frac <= 0 || a <= 0 {
		return
	}
	total := 0.0
	for i := 1; i < len(pts); i++ {
		total += math.Hypot(pts[i][0]-pts[i-1][0], pts[i][1]-pts[i-1][1])
	}
	left := total * min(frac, 1)
	var segs [][4]float64
	for i := 1; i < len(pts) && left > 0; i++ {
		x0, y0, x1, y1 := pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1]
		l := math.Hypot(x1-x0, y1-y0)
		if l > left {
			x1, y1 = x0+(x1-x0)*left/l, y0+(y1-y0)*left/l
		}
		segs = append(segs, [4]float64{x0, y0, x1, y1})
		left -= l
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, s := range segs {
		minX, maxX = min(minX, s[0], s[2]), max(maxX, s[0], s[2])
		minY, maxY = min(minY, s[1], s[3]), max(maxY, s[1], s[3])
	}
	h := wd / 2
	for y := max(int32(minY-h-1), 0); y < min(int32(maxY+h+2), c.bh); y++ {
		for x := max(int32(minX-h-1), 0); x < min(int32(maxX+h+2), c.bw); x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			d := math.Inf(1)
			for _, s := range segs {
				d = min(d, segDist(fx, fy, s))
			}
			if k := min(max(0.5-(d-h), 0), 1) * min(a, 1); k > 0 {
				i := y*c.bw + x
				px[i] = mix(px[i]&0xFFFFFF, col, k)
			}
		}
	}
}

// segDist is the distance from (x, y) to the segment s (x0, y0, x1, y1).
func segDist(x, y float64, s [4]float64) float64 {
	dx, dy := s[2]-s[0], s[3]-s[1]
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = min(max(((x-s[0])*dx+(y-s[1])*dy)/l2, 0), 1)
	}
	return math.Hypot(x-(s[0]+t*dx), y-(s[1]+t*dy))
}
