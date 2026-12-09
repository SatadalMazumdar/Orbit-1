// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"strconv"
	"strings"
	"unicode"
)

// Fixing what was typed, in the dictation panel (PROTOCOL 49.18, Your words): the panel keeps the last few dictations
// after they were typed (IslandDictPanel.Typed, the agent's list), each with Fix. Fix makes its text editable right
// there: only then does the panel take the keyboard (the island's window comes to the front), and Enter saves, Esc or a
// click elsewhere cancels; either way the keyboard goes back to the window that had it. The agent compares the text
// before and after and says what it learned (IslandDictPanel.Learned, with Undo). Copy puts a fixed text on this PC's
// clipboard. The text in the other app is never changed.
//
//	╭──────────────────────────────╮
//	│ … we moved the ignite app to │  a dictation typed a moment ago
//	│ (Fix)                        │
//	│ Send it to the Seine team    │  one being fixed: the caret, Save and Cancel
//	│ (Save) (Cancel)              │
//	│ Learned: ignite → Ignyte (Undo) │
//	╰──────────────────────────────╯

// IslandDictTyped is a dictation typed in the last minutes, as the panel shows it.
type IslandDictTyped struct {
	ID    int    // the agent's (never 0)
	Text  string // what was typed, or the person's fix of it
	Fixed bool   // the person fixed it: Copy offers the fixed text
}

// The acts of the panel's Fix part (on gets them as "<act>:<id>", DictActFixed as "fixed:<id>\n<text>").
const (
	DictActFix    = "fix"    // Fix was clicked: the text is being fixed
	DictActFixed  = "fixed"  // … Enter saved it
	DictActFixOff = "fixoff" // … cancelled
	DictActCopy   = "copy"   // Copy (a fixed text)
	DictActUndo   = "undo"   // Undo what was learned last
)

const (
	dictFixShown   = 3    // typed dictations shown at most (the newest)
	dictFixLines   = 2    // lines each shows (its end) …
	dictFixEditMax = 6    // … and while it's being fixed (around the caret)
	dictFixMax     = 2000 // characters a fix may have
)

// DictActOf reads an act of the panel: its name, the dictation's id (0: none) and a fix's text.
func DictActOf(act string) (name string, id int, text string) {
	name, rest, _ := strings.Cut(act, ":")
	idStr, text, _ := strings.Cut(rest, "\n")
	id, _ = strconv.Atoi(idStr)
	return name, id, text
}

// dictActWith is act for the dictation id (and a fix's text).
func dictActWith(act string, id int, text string) string {
	s := act + ":" + strconv.Itoa(id)
	if act == DictActFixed {
		s += "\n" + text
	}
	return s
}

// ---- the text being fixed ----------------------------------------------------------------------------------------

// dictEditor is a typed dictation's text being fixed: its characters and the caret (an index into them).
type dictEditor struct {
	id    int
	text  []rune
	at    int
	high  rune // the first half of a character outside the BMP, waiting for its second (WM_CHAR sends two)
	paste func() string
}

func newDictEditor(t IslandDictTyped) *dictEditor {
	r := []rune(strings.Join(strings.Fields(t.Text), " "))
	return &dictEditor{id: t.ID, text: r, at: len(r)}
}

// The editing keys (dictEditor.key).
const (
	dkLeft = iota + 1
	dkRight
	dkWordLeft
	dkWordRight
	dkHome
	dkEnd
	dkBack
	dkWordBack
	dkDelete
	dkEnter
	dkEscape
	dkPaste
)

// char types one character at the caret (a line break or a control character types a space or nothing).
func (e *dictEditor) char(r rune) {
	switch {
	case r >= 0xD800 && r < 0xDC00:
		e.high = r
		return
	case r >= 0xDC00 && r < 0xE000:
		if e.high == 0 {
			return
		}
		r, e.high = 0x10000+(e.high-0xD800)<<10+(r-0xDC00), 0
	case r == '\n' || r == '\r' || r == '\t':
		r = ' '
	case r < 0x20 || r == 0x7F:
		return
	}
	e.high = 0
	e.insert([]rune{r})
}

func (e *dictEditor) insert(rs []rune) {
	rs = rs[:min(len(rs), max(0, dictFixMax-len(e.text)))]
	e.text = append(e.text[:e.at], append(rs, e.text[e.at:]...)...)
	e.at += len(rs)
}

// key does an editing key; done: Enter (save true) or Esc (save false).
func (e *dictEditor) key(k int) (done, save bool) {
	switch k {
	case dkLeft:
		e.at = max(e.at-1, 0)
	case dkRight:
		e.at = min(e.at+1, len(e.text))
	case dkWordLeft:
		e.at = e.wordLeft()
	case dkWordRight:
		e.at = e.wordRight()
	case dkHome:
		e.at = 0
	case dkEnd:
		e.at = len(e.text)
	case dkBack:
		if e.at > 0 {
			e.text = append(e.text[:e.at-1], e.text[e.at:]...)
			e.at--
		}
	case dkWordBack:
		from := e.wordLeft()
		e.text = append(e.text[:from], e.text[e.at:]...)
		e.at = from
	case dkDelete:
		if e.at < len(e.text) {
			e.text = append(e.text[:e.at], e.text[e.at+1:]...)
		}
	case dkPaste:
		if e.paste != nil {
			e.insert([]rune(strings.Join(strings.Fields(e.paste()), " ")))
		}
	case dkEnter:
		return true, true
	case dkEscape:
		return true, false
	}
	return false, false
}

func (e *dictEditor) wordLeft() int {
	i := e.at
	for i > 0 && unicode.IsSpace(e.text[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(e.text[i-1]) {
		i--
	}
	return i
}

func (e *dictEditor) wordRight() int {
	i := e.at
	for i < len(e.text) && !unicode.IsSpace(e.text[i]) {
		i++
	}
	for i < len(e.text) && unicode.IsSpace(e.text[i]) {
		i++
	}
	return i
}

// ---- the rows of the Fix part ------------------------------------------------------------------------------------

// dictFixRow is a row of the panel's Fix part: a line of a typed dictation (caret: where the caret is in it, -1 none),
// or a row of buttons (btns: the dictation's Fix and Copy, or Save and Cancel while it's fixed; learned: the Learned
// line with Undo).
type dictFixRow struct {
	text    string
	id      int
	caret   int
	btns    bool
	editing bool
	fixed   bool
	learned bool
}

// dictFixRows are the Fix part's rows in a width of maxW: the newest dictFixShown typed dictations, oldest first, each
// its last dictFixLines lines and its buttons; the one being fixed (ed) instead alone, up to dictFixEditMax lines
// around the caret, with Save and Cancel; then the Learned line.
func dictFixRows(p IslandDictPanel, ed *dictEditor, maxW int32, measure func(string) int32) []dictFixRow {
	var out []dictFixRow
	typed := p.Typed[max(0, len(p.Typed)-dictFixShown):]
	for _, t := range typed {
		if ed != nil && ed.id != t.ID {
			continue
		}
		if ed != nil {
			spans := wrapRunes(ed.text, maxW, func(r []rune) int32 { return measure(string(r)) })
			at := 0 // the line with the caret
			for i, sp := range spans {
				if ed.at >= sp[0] && (ed.at < sp[1] || i == len(spans)-1 || ed.at == sp[1] && spans[i+1][0] > sp[1]) {
					at = i
					break
				}
			}
			from := max(0, min(at-dictFixEditMax/2, len(spans)-dictFixEditMax))
			for i := from; i < min(len(spans), from+dictFixEditMax); i++ {
				caret := -1
				if i == at {
					caret = ed.at - spans[i][0]
				}
				out = append(out, dictFixRow{text: string(ed.text[spans[i][0]:spans[i][1]]), id: t.ID, caret: caret, editing: true})
			}
			out = append(out, dictFixRow{id: t.ID, caret: -1, btns: true, editing: true})
			continue
		}
		lines := wrapText(CleanDisplay(t.Text, 0), maxW, measure)
		if len(lines) > dictFixLines { // its end, after "… ", wrapped again so the mark fits
			tail := strings.Fields(strings.Join(lines[len(lines)-dictFixLines:], " "))
			for lines = wrapText("… "+strings.Join(tail, " "), maxW, measure); len(lines) > dictFixLines && len(tail) > 1; {
				tail = tail[1:]
				lines = wrapText("… "+strings.Join(tail, " "), maxW, measure)
			}
		}
		for _, l := range lines {
			out = append(out, dictFixRow{text: l, id: t.ID, caret: -1})
		}
		out = append(out, dictFixRow{id: t.ID, caret: -1, btns: true, fixed: t.Fixed})
	}
	if ed == nil && p.Learned != "" {
		out = append(out, dictFixRow{text: CleanDisplay(p.Learned, 60), learned: true, btns: p.Undo, caret: -1})
	}
	return out
}

// wrapRunes wraps text in a width of maxW at spaces (a word wider than a line at characters): each line's [start,
// end) in text, the spaces between lines in neither. An empty text is one empty line.
func wrapRunes(text []rune, maxW int32, measure func([]rune) int32) [][2]int {
	var out [][2]int
	start := 0
	for start < len(text) {
		end, lastSpace := start, -1
		for end < len(text) && measure(text[start:end+1]) <= maxW {
			if unicode.IsSpace(text[end]) {
				lastSpace = end
			}
			end++
		}
		switch {
		case end == len(text):
		case unicode.IsSpace(text[end]): // it fits up to a space
		case lastSpace > start:
			end = lastSpace
		case end == start: // not even one character fits
			end++
		}
		out = append(out, [2]int{start, end})
		start = end
		if start < len(text) && unicode.IsSpace(text[start]) {
			start++ // the space at the break
		}
	}
	if len(out) == 0 {
		out = append(out, [2]int{0, 0})
	}
	return out
}
