// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"strings"
	"time"
)

// The Windows island's shortcuts area (inside the open island, or the floating shortcuts' pill): Home's shortcuts in
// two rows of islandRowMax (⋯ only once both are full), and the Listen and Record group (islandlisten.go) as a
// column at its right end, one slot wide:
//
//	( (🔒) (☾) (🔔) (▢) (⚡) (◐)   Lock all     (🎙) )   idle: Listen (a click dictates, a double click records)
//	( (⌂) (♪) (⋯)                All PCs      (  ) )
//
//	( (🔒) (☾) (🔔)               Shortcuts    (⏸) )   a meeting: Pause (Resume) above Stop
//	(                                           (⏹) )
//
// The area is as many rows high as the shortcuts need, and at least as high as the group's column.

const (
	islandRowsWin = 2 // rows of shortcuts on the Windows island
	mScRowGap     = 6 // between two rows of round buttons (logical px)
	scTileRowGap  = 4 // … of tiles
	mListenSep    = 12
	idListen      = 3 // the timer a click on Listen waits on (a second click makes it a double click)
)

// The group's glyphs (Segoe Fluent Icons / MDL2 Assets).
const (
	mglyphMic  = ""
	mglyphStop = ""
)

const actListen = "listen:" // + a Listen* act: the Listen and Record group's button

var procGetDoubleClickTime = user32.NewProc("GetDoubleClickTime")

// doubleClickTime is the system's double-click time (Settings → Mouse), 500 ms when it can't be read.
func doubleClickTime() time.Duration {
	if ms, _, _ := procGetDoubleClickTime.Call(); ms > 0 && ms <= 5000 {
		return time.Duration(ms) * time.Millisecond
	}
	return 500 * time.Millisecond
}

// mediaListenSlots are the group's buttons now, top to bottom (nil: no group — island.listenButtons is off, or
// voice can't listen here). The shortcuts being off doesn't hide it.
func mediaListenSlots() []string {
	if !mw.prefs.Listen {
		return nil
	}
	return mw.listen.slots()
}

// mediaScN is the shortcut buttons: Home's in the rows, and ⋯.
func mediaScN() int {
	n := len(mw.row)
	if len(mw.more) > 0 {
		n++
	}
	return n
}

// mediaScCols is the columns the shortcuts take (the first row's buttons).
func mediaScCols() int { return scCols(mediaScN()) }

// scCols is how many of n shortcuts go in a row: up to islandRowMax, the rows balanced (7 → 4 + 3, not 6 + 1).
func scCols(n int) int {
	if n <= islandRowMax {
		return n
	}
	rows := (n + islandRowMax - 1) / islandRowMax
	return (n + rows - 1) / rows
}

// mediaScRows is the shortcuts area's rows: the shortcuts' (islandRowMax a row), and at least the group's column.
func mediaScRows() int {
	return max((mediaScN()+islandRowMax-1)/islandRowMax, len(mediaListenSlots()), 1)
}

// mediaScGrid adds the area's targets: the shortcuts (Home's, then ⋯) in rows of islandRowMax from (x0, y0), each
// w×h, gx apart across and gy down, and the group's buttons as a column with its left edge at gx0; hy is how far a
// button's hit area reaches above and below it.
func mediaScGrid(x0, y0, w, h, gx, gy, gx0, hy int32, side, tiles bool) {
	cols := max(mediaScCols(), 1)
	for i := range mediaScN() {
		x := x0 + int32(i%cols)*(w+gx)
		y := y0 + int32(i/cols)*(h+gy)
		r := rect{x, y, x + w, y + h}
		t := miTarget{r: r, hit: grow(r, gx/2, hy), kind: tkShortcut, act: actMore, icon: mglyphMore, side: side, tile: tiles}
		if i < len(mw.row) {
			sc := mw.row[i]
			t.act, t.icon, t.text = actSc+sc.ID, islandGlyph(sc.Icon), scLabel(sc)
		}
		mw.targets = append(mw.targets, t)
	}
	for i, act := range mediaListenSlots() {
		y := y0 + int32(i)*(h+gy)
		r := rect{gx0, y, gx0 + w, y + h}
		mw.targets = append(mw.targets, miTarget{r: r, hit: grow(r, gx/2, hy), kind: tkListen, act: actListen + act,
			icon: listenGlyph(act), text: listenName(act), side: side, tile: tiles})
	}
}

// listenGlyph is a group button's glyph.
func listenGlyph(act string) string {
	switch act {
	case ListenPause:
		return mglyphPause
	case ListenResume:
		return mglyphPlay
	case ListenStop:
		return mglyphStop
	}
	return mglyphMic
}

// listenName is a group button's name on a tile.
func listenName(act string) string {
	switch act {
	case ListenPause:
		return "Pause"
	case ListenResume:
		return "Resume"
	case ListenStop:
		return "Stop"
	}
	return "Listen"
}

// listenColors are a group button's background and glyph colours (side: in the floating pill, where round buttons
// show only their glyph until hovered): Listen lit with the accent while a dictation is spoken, Resume with the
// accent, Stop red while recording.
func listenColors(act string, side, tile, hot bool, lk islandLook) (bg, fg uint32) {
	bg, fg = lk.btn, lk.fg
	if side && !tile {
		bg = 0
	}
	if hot {
		bg = lk.btnHot
	}
	switch {
	case act == ListenDictate && mw.listen.Dict, act == ListenResume:
		bg = lk.accent
		if hot {
			bg = mix(bg, lk.fg, 0.12)
		}
		fg = readableOn(bg)
	case act == ListenStop && mw.listen.Rec:
		fg = lk.bad
	}
	return bg, fg
}

// mediaListenHover is what the island says about the group's button under the mouse (ok: hoverAct is one).
func mediaListenHover(hoverAct string) (title, sub string, ok bool) {
	act, ok := strings.CutPrefix(hoverAct, actListen)
	if !ok {
		return "", "", false
	}
	title, sub = mw.listen.caption(act)
	return title, sub, title != ""
}

// mediaListenClick is a click on the group's button act. Pause, Resume and Stop run at once; a click on Listen
// waits the double-click time: a second click within it records the meeting, else the first starts dictation.
func mediaListenClick(host *MediaIslandHost, act string) {
	if act != ListenDictate {
		mediaListenRun(host, act)
		return
	}
	now, dbl := time.Now(), doubleClickTime()
	if a := mw.lc.press(now, dbl); a != "" {
		procKillTimer.Call(mw.hwnd, idListen)
		mediaListenRun(host, a)
		if a == ListenDictate { // the late click ran; this one waits
			mediaListenArm(now, dbl)
		}
		return
	}
	mediaListenArm(now, dbl)
}

// mediaListenArm (re)arms the timer for the click that waits.
func mediaListenArm(now time.Time, dbl time.Duration) {
	if w := mw.lc.wait(now, dbl); w > 0 {
		procSetTimer.Call(mw.hwnd, idListen, uintptr(w/time.Millisecond)+1, 0)
	}
}

// mediaListenDue: the timer of a waiting click on Listen ran out (wmTimer).
func mediaListenDue() {
	procKillTimer.Call(mw.hwnd, idListen)
	mi.Lock()
	host := mi.host
	mi.Unlock()
	now, dbl := time.Now(), doubleClickTime()
	if a := mw.lc.due(now, dbl); a != "" {
		mediaListenRun(host, a)
		return
	}
	mediaListenArm(now, dbl) // early: wait the rest
}

// mediaListenRun hands act to the agent on a goroutine of its own (starting or stopping takes a moment).
func mediaListenRun(host *MediaIslandHost, act string) {
	if host == nil || host.Listen == nil {
		return
	}
	go host.Listen(act)
}
