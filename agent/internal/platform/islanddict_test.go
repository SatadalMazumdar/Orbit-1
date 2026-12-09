// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The dictation panel's lines: the waiting texts dim and first, in order, then the words being spoken, all of them
// wrapped; the newest dictPanelMax lines once there are more; what it says before the first word, and while only
// unread texts wait.
func TestDictPanelText(t *testing.T) {
	measure := func(s string) int32 { return int32(utf8.RuneCountInString(s)) } // a character each
	got := dictPanelText(IslandDictPanel{Waiting: []string{"Hello world.", ""}, Text: "and send it on friday", Listening: true}, 12, measure)
	want := []dictLine{{"Hello world.", true}, {"…", true}, {"and send it", false}, {"on friday", false}}
	if len(got) != len(want) {
		t.Fatalf("lines %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := dictPanelText(IslandDictPanel{Listening: true}, 40, measure); len(got) != 1 || got[0] != (dictLine{"Listening…", true}) {
		t.Fatalf("before the first word: %+v", got)
	}
	if got := dictPanelText(IslandDictPanel{Waiting: []string{""}}, 40, measure); len(got) != 1 || got[0].text != "Writing what you said…" {
		t.Fatalf("only unread: %+v", got)
	}
	long := strings.Repeat("word ", 60) + "newest"
	got = dictPanelText(IslandDictPanel{Text: long, Listening: true}, 20, measure)
	if len(got) != dictPanelMax || !strings.HasSuffix(got[len(got)-1].text, "newest") {
		t.Fatalf("long: %d lines, last %+v", len(got), got[len(got)-1])
	}
}

// SetIslandDictPanel keeps a copy: the caller's slice may change after.
func TestSetIslandDictPanel(t *testing.T) {
	defer SetIslandDictPanel(nil, nil)
	w := []string{"a"}
	SetIslandDictPanel(&IslandDictPanel{Waiting: w, Listening: true}, func(string) {})
	w[0] = "b"
	p, on := currentIslandDict()
	if p == nil || p.Waiting[0] != "a" || on == nil {
		t.Fatalf("%+v", p)
	}
	if !dictPanelEqual(p, &IslandDictPanel{Waiting: []string{"a"}, Listening: true}) || dictPanelEqual(p, nil) {
		t.Fatal("equal")
	}
	SetIslandDictPanel(nil, nil)
	if p, _ := currentIslandDict(); p != nil {
		t.Fatal("not gone")
	}
}
