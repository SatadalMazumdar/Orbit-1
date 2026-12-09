// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The acts of the Fix part, as the agent reads them.
func TestDictActOf(t *testing.T) {
	for act, want := range map[string]struct {
		name string
		id   int
		text string
	}{
		dictActWith(DictActFix, 3, ""):                   {DictActFix, 3, ""},
		dictActWith(DictActFixed, 7, "Hello: the Seine"): {DictActFixed, 7, "Hello: the Seine"},
		DictActUndo + ":0":                               {DictActUndo, 0, ""},
		DictActStop:                                      {DictActStop, 0, ""},
	} {
		if n, id, text := DictActOf(act); n != want.name || id != want.id || text != want.text {
			t.Errorf("%q: %q %d %q", act, n, id, text)
		}
	}
}

// Editing a typed text: characters at the caret (one outside the BMP from its two halves), the caret's keys, a word
// back, delete, paste (on one line), Enter saves, Esc cancels; never longer than dictFixMax.
func TestDictEditor(t *testing.T) {
	e := newDictEditor(IslandDictTyped{ID: 4, Text: "We moved the  ignite\napp "})
	if string(e.text) != "We moved the ignite app" || e.at == 0 {
		t.Fatalf("start %q at %d", string(e.text), e.at)
	}
	e.key(dkWordLeft) // before "app"
	e.key(dkWordLeft) // before "ignite"
	for range 6 {
		e.key(dkDelete)
	}
	for _, r := range "Ignyte" {
		e.char(r)
	}
	if string(e.text) != "We moved the Ignyte app" {
		t.Fatalf("fixed %q", string(e.text))
	}
	e.key(dkEnd)
	e.char(0xD83D) // 😀 as WM_CHAR sends it
	e.char(0xDE00)
	e.char(0x08) // a control character: nothing
	if !strings.HasSuffix(string(e.text), "app😀") {
		t.Fatalf("emoji %q", string(e.text))
	}
	e.key(dkBack)
	e.key(dkWordBack)
	if string(e.text) != "We moved the Ignyte " {
		t.Fatalf("back %q", string(e.text))
	}
	e.paste = func() string { return "app\r\nnow" }
	e.key(dkPaste)
	e.key(dkHome)
	e.key(dkRight)
	e.key(dkLeft)
	e.char('\n')
	if string(e.text) != " We moved the Ignyte app now" || e.at != 1 {
		t.Fatalf("paste %q at %d", string(e.text), e.at)
	}
	if done, save := e.key(dkEnter); !done || !save {
		t.Fatal("Enter")
	}
	if done, save := e.key(dkEscape); !done || save {
		t.Fatal("Esc")
	}
	e.paste = func() string { return strings.Repeat("x", 3*dictFixMax) }
	e.key(dkPaste)
	if n := len(e.text); n != dictFixMax {
		t.Fatalf("length %d", n)
	}
}

// The Fix part's rows: each typed text's end with Fix (and Copy once fixed), the newest dictFixShown; the one being
// fixed alone, the caret on its line, Save and Cancel; the Learned line with Undo.
func TestDictFixRows(t *testing.T) {
	measure := func(s string) int32 { return int32(utf8.RuneCountInString(s)) }
	long := strings.Repeat("and then we went down to the river ", 4) + "end"
	p := IslandDictPanel{Typed: []IslandDictTyped{{ID: 1, Text: "oldest"}, {ID: 2, Text: "Short one. "},
		{ID: 3, Text: long}, {ID: 4, Text: "Fixed it. ", Fixed: true}}, Learned: "Learned: ignite → Ignyte", Undo: true}
	rows := dictFixRows(p, nil, 40, measure)
	var got []string
	for _, r := range rows {
		switch {
		case r.learned:
			got = append(got, "L:"+r.text)
		case r.btns:
			got = append(got, map[bool]string{true: "[Fix][Copy]", false: "[Fix]"}[r.fixed])
		default:
			got = append(got, r.text)
		}
	}
	want := []string{"Short one.", "[Fix]", "… we went down to the river and then we", "went down to the river end", "[Fix]",
		"Fixed it.", "[Fix][Copy]", "L:Learned: ignite → Ignyte"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("rows\n%q\nwant\n%q", got, want)
	}
	// being fixed: only it, around the caret, Save and Cancel; no Learned line meanwhile
	e := newDictEditor(p.Typed[2])
	e.at = 5
	rows = dictFixRows(p, e, 40, measure)
	if len(rows) != 5 || !rows[4].btns || !rows[4].editing || rows[0].caret != 5 || rows[1].caret != -1 {
		t.Fatalf("editing: %+v", rows)
	}
	e.text, e.at = []rune(strings.Repeat("word ", 80)), 200
	rows = dictFixRows(p, e, 40, measure)
	caret := 0
	for _, r := range rows {
		if r.caret >= 0 {
			caret++
		}
	}
	if len(rows) != dictFixEditMax+1 || caret != 1 {
		t.Fatalf("long: %d rows, %d carets", len(rows), caret)
	}
}

// Wrapping with the places kept: at spaces, a long word at characters, the caret's line found from them.
func TestWrapRunes(t *testing.T) {
	m := func(r []rune) int32 { return int32(len(r)) }
	for _, c := range []struct {
		in   string
		want string
	}{
		{"abc def ghi", "abc def|ghi"},
		{"abcdefghijk", "abcdefg|hijk"},
		{"", ""},
		{"a b", "a b"},
	} {
		var parts []string
		for _, sp := range wrapRunes([]rune(c.in), 7, m) {
			parts = append(parts, c.in[sp[0]:sp[1]])
		}
		if got := strings.Join(parts, "|"); got != c.want {
			t.Errorf("%q: %q", c.in, got)
		}
	}
}
