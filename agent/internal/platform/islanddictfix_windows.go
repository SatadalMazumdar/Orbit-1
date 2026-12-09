// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// The Fix part of the dictation panel on Windows (islanddictfix.go): it sits at the panel's top, over the dictations
// still being spoken or written. Its rows are laid out with the panel (dictPanelLayout) and drawn with it
// (dictPanelRender). Fix brings the island's window to the front so the keys come to it (it never takes the focus
// otherwise); Enter, Esc, Save, Cancel, a click elsewhere or another window coming to the front end it, and the
// keyboard goes back to the window that had it.

// The keys read while a text is being fixed (WM_CHAR, virtual-key codes).
const (
	dfxChar   = 0x0102 // WM_CHAR
	dfxBack   = 0x08
	dfxEnter  = 0x0D
	dfxEsc    = 0x1B
	dfxEnd    = 0x23
	dfxHome   = 0x24
	dfxLeft   = 0x25
	dfxRight  = 0x27
	dfxDelete = 0x2E
	dfxV      = 0x56
)

// The panel's own acts while a text is fixed (never sent to the agent as they are).
const (
	dfxSave   = "fixsave"
	dfxCancel = "fixcancel"
)

// dfx is the Fix part's window-thread state.
var dfx struct {
	ed   *dictEditor // the text being fixed (nil: none)
	prev uintptr     // the window that had the keyboard before Fix
	rows []dictFixRow
	key  string // what rows was laid out for
}

// dictFixLayout is the Fix part's rows in a text width of w (kept while nothing changes).
func dictFixLayout(p IslandDictPanel, w int32) []dictFixRow {
	k := fmt.Sprintf("%v\x00%q\x00%v\x00%d\x00%d", p.Typed, p.Learned, p.Undo, w, mw.dpi)
	if ed := dfx.ed; ed != nil {
		k += fmt.Sprintf("\x00%d\x00%d\x00%s", ed.id, ed.at, string(ed.text))
	}
	if k == dfx.key && dfx.rows != nil {
		return dfx.rows
	}
	dfx.rows = dictFixRows(p, dfx.ed, w, func(t string) int32 { return mediaTextWidth(mfBody, t) })
	dfx.key = k
	return dfx.rows
}

// dictFixRowH is a row's height.
func dictFixRowH(r dictFixRow) int32 {
	if r.btns {
		return pxAt(mCardBtn, mw.dpi) + pxAt(6, mw.dpi)
	}
	return pxAt(mAnswerLine, mw.dpi)
}

// dictFixHeight is the Fix part's height (0: nothing typed to fix), with the gap under it when more follows.
func dictFixHeight(rows []dictFixRow, more bool) int32 {
	h := int32(0)
	for _, r := range rows {
		h += dictFixRowH(r)
	}
	if h > 0 && more {
		h += pxAt(mDictRowY, mw.dpi)
	}
	return h
}

// dictFixTargets adds the Fix part's buttons (its rows from (x, y), a text width of w) to mw.targets.
func dictFixTargets(rows []dictFixRow, x, y, w int32) {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	for _, r := range rows {
		if r.btns {
			by := y + s(3)
			btn := func(bx int32, act, label string, primary bool) int32 {
				bw := max(mediaTextWidth(mfChip, label)+2*s(14), s(56))
				rr := rect{bx, by, bx + bw, by + s(mCardBtn)}
				mw.targets = append(mw.targets, miTarget{r: rr, hit: grow(rr, s(4), s(3)), act: actDict + act, text: label,
					sel: primary, kind: tkCardBtn})
				return bw
			}
			switch {
			case r.learned:
				btn(x+w-max(mediaTextWidth(mfChip, "Undo")+2*s(14), s(56)), dictActWith(DictActUndo, 0, ""), "Undo", false)
			case r.editing:
				bx := x + btn(x, dictActWith(dfxSave, r.id, ""), "Save", true) + s(8)
				btn(bx, dictActWith(dfxCancel, r.id, ""), "Cancel", false)
			default:
				bx := x + btn(x, dictActWith(DictActFix, r.id, ""), "Fix", false) + s(8)
				if r.fixed {
					btn(bx, dictActWith(DictActCopy, r.id, ""), "Copy", false)
				}
			}
		}
		y += dictFixRowH(r)
	}
}

// dictFixDraw draws the Fix part's text from (x, y) in a text width of w on c, and gives its labels: the lines of the
// typed dictations, the caret in the one being fixed, the Learned line.
func dictFixDraw(c *pillCanvas, px []uint32, lk islandLook, rows []dictFixRow, x, y, w int32) []label {
	s := func(v int32) int32 { return pxAt(v, mw.dpi) }
	var out []label
	for _, r := range rows {
		h := dictFixRowH(r)
		switch {
		case r.learned:
			tw := w
			if r.btns {
				tw -= max(mediaTextWidth(mfChip, "Undo")+2*s(14), s(56)) + s(8)
			}
			out = append(out, label{mfBody, lk.sub, r.text, rect{x, y, x + tw, y + h}, dtText})
		case !r.btns:
			out = append(out, label{mfBody, lk.fg, r.text, rect{x, y, x + w + s(2), y + h}, dtText})
			if r.caret >= 0 { // the caret: a thin bar after the characters before it
				cx := x + mediaTextWidth(mfBody, string([]rune(r.text)[:min(r.caret, len([]rune(r.text)))]))
				c.fillRound(px, rect{cx, y + s(3), cx + max(s(1), 1), y + h - s(3)}, 0, lk.accent, false)
			}
		}
		y += h
	}
	return out
}

// dictFixClick is a click on a button of the Fix part (false: act isn't one): Fix starts fixing its text, Save and
// Cancel end it; the others go to the agent as they are.
func dictFixClick(act string) bool {
	name, id, _ := DictActOf(act)
	switch name {
	case DictActFix:
		dictFixBegin(id)
		return true
	case dfxSave:
		dictFixEnd(true, true)
		return true
	case dfxCancel:
		dictFixEnd(false, true)
		return true
	}
	return false
}

// dictFixBegin starts fixing the typed dictation id: its text becomes editable and the keys come to the island.
func dictFixBegin(id int) {
	if dp.p == nil {
		return
	}
	for _, t := range dp.p.Typed {
		if t.ID != id {
			continue
		}
		if dfx.ed != nil {
			dictFixEnd(false, false)
		}
		dfx.ed = newDictEditor(t)
		dfx.ed.paste = func() string {
			t, err := ClipboardText()
			if err != nil {
				return ""
			}
			return t
		}
		if fg := uintptr(windows.GetForegroundWindow()); fg != mw.hwnd {
			dfx.prev = fg
		}
		if mw.hwnd != 0 {
			if ok, _, _ := procSetForegroundWindow.Call(mw.hwnd); ok == 0 || uintptr(windows.GetForegroundWindow()) != mw.hwnd {
				forceForeground(mw.hwnd)
			}
		}
		dictFixSend(dictActWith(DictActFix, id, ""))
		dictFixRefresh()
		return
	}
}

// dictFixEnd ends fixing (save: the text goes to the agent; back: the keyboard goes back to the window that had it).
func dictFixEnd(save, back bool) {
	ed := dfx.ed
	if ed == nil {
		return
	}
	dfx.ed = nil
	prev := dfx.prev
	dfx.prev = 0
	if back && prev != 0 && mw.hwnd != 0 && uintptr(windows.GetForegroundWindow()) == mw.hwnd {
		if ok, _, _ := procIsWindow.Call(prev); ok != 0 {
			procSetForegroundWindow.Call(prev)
		}
	}
	if save {
		dictFixSend(dictActWith(DictActFixed, ed.id, strings.TrimSpace(string(ed.text))))
	} else {
		dictFixSend(dictActWith(DictActFixOff, ed.id, ""))
	}
	dictFixRefresh()
}

func dictFixSend(act string) {
	if on := dp.on; on != nil {
		go on(act)
	}
}

// dictFixKey takes a key while a text is fixed (msg WM_KEYDOWN or WM_CHAR, wp its key or character); false: none is.
func dictFixKey(msg, wp uintptr) bool {
	ed := dfx.ed
	if ed == nil {
		return false
	}
	if msg == dfxChar {
		ed.char(rune(wp))
		dictFixRefresh()
		return true
	}
	ctrl, _, _ := islGetKeyState.Call(vkControl)
	withCtrl := int16(ctrl) < 0
	k := map[uintptr]int{dfxLeft: dkLeft, dfxRight: dkRight, dfxHome: dkHome, dfxEnd: dkEnd, dfxBack: dkBack,
		dfxDelete: dkDelete, dfxEnter: dkEnter, dfxEsc: dkEscape}[wp]
	switch {
	case withCtrl && wp == dfxLeft:
		k = dkWordLeft
	case withCtrl && wp == dfxRight:
		k = dkWordRight
	case withCtrl && wp == dfxBack:
		k = dkWordBack
	case withCtrl && wp == dfxV:
		k = dkPaste
	}
	if k == 0 {
		return true // other keys do nothing here (their characters come as WM_CHAR)
	}
	if done, save := ed.key(k); done {
		dictFixEnd(save, true)
		return true
	}
	dictFixRefresh()
	return true
}

// dictFixActive: the island's window came to the front or left it; leaving ends a fix (cancelled: the person went
// elsewhere, so the keyboard stays where they put it).
func dictFixActive(active bool) {
	if !active && dfx.ed != nil {
		dfx.prev = 0
		dictFixEnd(false, false)
	}
}

// dictFixGone: the panel closed, or the dictation being fixed is no longer kept: the fix ends, cancelled.
func dictFixGone() {
	if dfx.ed == nil {
		return
	}
	if dp.open && dp.p != nil {
		for _, t := range dp.p.Typed {
			if t.ID == dfx.ed.id {
				return
			}
		}
	}
	dictFixEnd(false, true)
}

// dictFixFree: the window is gone.
func dictFixFree() {
	dfx.ed, dfx.prev, dfx.rows, dfx.key = nil, 0, nil, ""
}

// dictFixRefresh shows a change at once (dictRefresh, set at start: mediaRefresh reaches this file's code).
var dictFixRefresh func()

func init() { dictFixRefresh = func() { dictRefresh() } }
