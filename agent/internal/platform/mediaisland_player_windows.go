// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"math"
	"strconv"
	"strings"
	"time"

	"orbit/internal/model"
)

// The open island's media part on Windows, in the player layout the user chose (island.player): where the art, the
// text, the progress and ⏮ ⏯ ⏭ go is playerLayout's (islanddesign.go), the same geometry the Mac Island and the
// dashboard's previews use; this file puts it on the window: the targets, the art, the text and the progress.

// labelSpy, when set (the render tests), sees each frame's labels with the pixels and the shape under them before
// the text goes on.
var labelSpy func(c *pillCanvas, px []uint32, labels []label)

// mediaClock is the time a frame is drawn at (the render tests pin it to the longest date).
var mediaClock = time.Now

// mediaGeom is the player's layout for an island W device px wide (in logical px).
func mediaGeom(W int32) playerGeom {
	it := mw.item
	lw := int32((int64(W)*96 + int64(max(mw.dpi, 1))/2) / int64(max(mw.dpi, 1)))
	return playerLayout(mediaStyle().Player, lw, it != nil, it != nil && it.CanPrev, it != nil && it.CanNext, mediaRingOn())
}

// mediaPlayerH is the media part's logical height in the player layout.
func mediaPlayerH() int32 {
	return playerLayout(mediaStyle().Player, islandWidthPx(""), true, true, true, false).H
}

// dv is r in device px, oy px down.
func dv(r pRect, oy int32) rect {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	return rect{s(r.X), s(r.Y) + oy, s(r.X + r.W), s(r.Y+r.H) + oy}
}

// mediaPlayerLayout lays the media part out from oy (under an island card): ⚙, the battery ring, ⏮ ⏯ ⏭ and the art
// and text (which open the device) as targets. It returns the layout, for mediaPlayerDraw.
func mediaPlayerLayout(W, oy int32) playerGeom {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	g := mediaGeom(W)
	it := mw.item
	gear := dv(g.Gear, oy)
	mw.targets = append(mw.targets, miTarget{r: gear, hit: grow(gear, s(2), s(4)), act: actSettings, icon: mglyphGear, kind: tkQuiet})
	if !g.Ring.none() {
		r := dv(g.Ring, oy)
		mw.targets = append(mw.targets, miTarget{r: r, hit: grow(r, s(3), s(6)), act: actBattery, kind: tkOpen})
	}
	add := func(pr pRect, act, icon string, kind tKind) {
		if pr.none() {
			return
		}
		r := dv(pr, oy)
		mw.targets = append(mw.targets, miTarget{r: r, hit: grow(r, s(1), max(s(16)-(r.Bottom-r.Top)/2, 0)), act: act, icon: icon, kind: kind})
	}
	if it != nil {
		add(g.Next, model.MediaNext, mglyphNext, tkControl)
		add(g.Play, model.MediaPlayPause, playGlyph(it), tkPlay)
		add(g.Prev, model.MediaPrevious, mglyphPrev, tkControl)
		art, text := dv(g.Art, oy), dv(g.Title, oy)
		bottom := text.Bottom
		if !g.Sub.none() {
			bottom = dv(g.Sub, oy).Bottom
		}
		mw.targets = append(mw.targets, miTarget{r: rect{art.Left, min(art.Top, text.Top), max(text.Right, art.Right), max(art.Bottom, bottom)}, act: actOpen})
	}
	return g
}

// mediaPlayerDraw draws the media part laid out as g from oy: the art (or a tile with a note), the title and the
// artist (or the idle text), the progress and the times. The text column shows the batteries while the mouse is on
// the ring, and a shortcut's name or how its run went while they float beside the island or are tiles (the row has
// no caption of its own then). It returns the labels to draw.
func mediaPlayerDraw(px []uint32, W, oy int32, g playerGeom, hoverAct string, lk islandLook, now time.Time) []label {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	it := mw.item
	var labels []label
	// the art: rounded, or (Cover) square and flush with the island's left, cut by its corners
	art := dv(g.Art, oy)
	artRad := float64(s(g.ArtRad))
	if g.ArtFlush {
		artRad = 0
	}
	n := int(art.Right - art.Left)
	if it != nil && mw.artImg != nil && n > 0 {
		if mw.artN != n || mw.artPx == nil {
			mw.artPx, mw.artN = artPixels(mw.artImg, n), n
		}
		mw.blitRound(px, mw.artPx, n, art, artRad)
	} else {
		col, fg := lk.btn, lk.quiet
		if it != nil {
			c := mediaTileColor(it)
			col = mix(c, 0x000000, 0.08)
			if !mw.dark {
				col = mix(c, 0xFFFFFF, 0.08)
			}
			fg = tileInk(col)
		}
		mw.fillRound(px, art, artRad, col, false)
		font := mfIcon
		if g.Art.W >= 56 {
			font = mfIconArt
		}
		labels = append(labels, label{font, fg, mglyphMusic, art, dtText | dtCenter})
	}

	// the progress: a line (with the times on Card), or a ring round ⏯ (Compact)
	if p, ok := mediaProgress(it, now); ok {
		switch {
		case g.ProgRing && !g.Play.none():
			r := dv(g.Play, oy)
			cx, cy := float64(r.Left+r.Right)/2, float64(r.Top+r.Bottom)/2
			rad, wd := float64(r.Right-r.Left)/2+float64(s(3)), max(float64(s(2)), 1.5)
			mw.fillArc(px, cx, cy, rad, wd, 0, 2*math.Pi, lk.track)
			if p > 0.005 {
				mw.fillArc(px, cx, cy, rad, wd, 0, 2*math.Pi*p, lk.accent)
			}
		case !g.Prog.none():
			r := dv(g.Prog, oy)
			th := float64(max(r.Bottom-r.Top, 2))
			cy := float64(r.Top+r.Bottom) / 2
			x0, x1 := float64(r.Left), float64(r.Right)
			mw.fillBar(px, x0, x1, cy, th, lk.track)
			mw.fillBar(px, x0, x0+(x1-x0)*p, cy, th, lk.accent)
		}
		if !g.TimeL.none() {
			pos := mediaPos(it, now)
			labels = append(labels, label{mfSmall, lk.sub, songTime(pos), dv(g.TimeL, oy), dtText},
				label{mfSmall, lk.sub, "-" + songTime(it.DurationMs-pos), dv(g.TimeR, oy), dtText | dtRight})
		}
	}

	// the text
	idle := currentIslandIdle(now) // nothing plays: the date, the next meeting, a phone's battery (islandidle.go)
	title, sub, subCol := idle.Title, idle.Sub, lk.sub
	if it != nil {
		title, sub = mediaName(it), mediaSub(it)
		if mw.err != "" {
			sub, subCol = mw.err, lk.bad
		}
	}
	if mediaFloatOn() || mediaTilesOn() { // a shortcut's name, "Click again to run", or how its run went
		hover := ""
		if id, ok := strings.CutPrefix(hoverAct, actSc); ok {
			hover = id
		}
		list := append(append([]IslandShortcut(nil), mw.row...), mw.more...)
		t, sb, look := mw.sc.caption(now, list, hover)
		if lt, lsb, ok := mediaListenHover(hoverAct); ok {
			t, sb, look = lt, lsb, scIdle
		}
		if t == "" && hoverAct == actMore {
			t, sb = strconv.Itoa(len(mw.more))+" more", "Click to pick one"
		}
		if t != "" {
			title, sub, subCol = t, sb, lk.sub
			switch look {
			case scArmed, scFailed:
				subCol = lk.bad
			case scOK:
				subCol = lk.ok
			}
		}
	}
	tr := dv(g.Title, oy)
	if hoverAct == actBattery && len(mw.batts) > 0 { // a column per device: its name, and its level in its colour
		col := rect{tr.Left, oy, tr.Right, oy + s(min(g.H, 64))}
		return append(labels, mediaBatteryText(col, lk)...)
	}
	if g.Sub.none() { // Wide: "Title · Artist" on one line, the artist in the quieter colour
		line := rect{tr.Left, oy, tr.Right, oy + s(g.H) - s(2)}
		if sub == "" {
			return append(labels, label{mfTitle, lk.fg, title, line, dtText})
		}
		tw := min(mediaTextWidth(mfTitle, title), (line.Right-line.Left)*2/3)
		sep := s(6)
		return append(labels, label{mfTitle, lk.fg, title, rect{line.Left, line.Top, line.Left + tw + s(2), line.Bottom}, dtText},
			label{mfSub, subCol, "· " + sub, rect{line.Left + tw + sep, line.Top, line.Right, line.Bottom}, dtText})
	}
	sr := dv(g.Sub, oy)
	if sub == "" {
		return append(labels, label{mfTitle, lk.fg, title, rect{tr.Left, tr.Top, tr.Right, sr.Bottom}, dtText})
	}
	return append(labels, label{mfTitle, lk.fg, title, tr, dtText}, label{mfSub, subCol, sub, sr, dtText})
}

// mediaBatteryText is the batteries in the text column r: a column per device, its name and its level in its
// colour (a bolt while charging).
func mediaBatteryText(r rect, lk islandLook) []label {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	var labels []label
	cw := (r.Right - r.Left) / int32(len(mw.batts))
	cy := (r.Top + r.Bottom) / 2
	for i, bt := range mw.batts {
		x := r.Left + int32(i)*cw
		lvl := strconv.Itoa(bt.Level) + "%"
		labels = append(labels, label{mfSmall, lk.sub, CleanDisplay(bt.Name, 16), rect{x, cy - s(18), x + cw - s(8), cy - s(2)}, dtText},
			label{mfTitle, batteryColor(bt, lk), lvl, rect{x, cy - s(2), x + cw - s(8), cy + s(18)}, dtText})
		if bt.Charging { // a bolt after the level
			lx := x + mediaTextWidth(mfTitle, lvl) + s(3)
			labels = append(labels, label{mfIcon, batteryColor(bt, lk), string(rune(islandGlyphDefault)), rect{lx, cy - s(1), lx + s(16), cy + s(18)}, dtText | dtCenter})
		}
	}
	return labels
}

// mediaTilesOn: the shortcuts are tiles with their names (island.shortcutStyle tiles).
func mediaTilesOn() bool { return mediaStyle().Tiles && mediaRowOn() }

// mediaRowH is the shortcuts area's logical height inside the island: a row of round icons (or the taller tiles),
// and a row more for each further row (mediaScRows: two when the shortcuts or the Listen and Record group need it).
func mediaRowH() int32 {
	more := int32(mediaScRows() - 1)
	if mediaStyle().Tiles {
		return scTileRowH + more*(scTileH+scTileRowGap)
	}
	return mRowH + more*(mScBtn+mScRowGap)
}

// mediaTile draws a shortcut tile into c at r: a rounded square, its glyph, and its name under it (spin: a running
// one's arc turns around the glyph). It returns the glyph's and the name's labels.
func mediaTile(c *pillCanvas, px []uint32, r rect, t miTarget, bg, fg uint32, glyph string, spin, hot bool, lk islandLook, now time.Time) []label {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	if bg != 0 {
		c.fillRound(px, r, float64(s(scTileRad)), bg, false)
	}
	g := rect{r.Left, r.Top + s(5), r.Right, r.Top + s(30)}
	if spin {
		cx, cy := float64(g.Left+g.Right)/2, float64(g.Top+g.Bottom)/2
		turn := float64(now.UnixMilli()%900) / 900 * 2 * math.Pi
		c.strokeArc(px, cx, cy, float64(s(11)), float64(s(2)), turn, 1.4*math.Pi, lk.accent, 1)
	}
	name := t.text
	if t.act == actMore {
		name = "More"
	} else if i := strings.IndexByte(name, '\n'); i >= 0 {
		name = name[:i]
	}
	nc := lk.sub
	if hot || fg != lk.fg {
		nc = fg
	}
	return []label{{mfIconBig, fg, glyph, g, dtText | dtCenter},
		{mfSmall, nc, scTileName(name), rect{r.Left + s(1), r.Bottom - s(19), r.Right - s(1), r.Bottom - s(4)}, dtText | dtCenter}}
}
