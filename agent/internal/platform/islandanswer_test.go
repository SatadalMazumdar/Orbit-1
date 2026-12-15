// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The answer card (CardStyleAnswer, PROTOCOL 49.7): when it shows and which lines of it.

func TestMachineAnswerCard(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	var m mediaMachine
	want := func(d time.Duration, p islandPhase) {
		t.Helper()
		if got := m.phase(at(d)); got != p {
			t.Fatalf("at %v: phase %d, want %d", d, got, p)
		}
	}
	m.setPrefs(DefaultIslandPrefs)
	ans := IslandCard{ID: "voice-claude", Kind: "info", Icon: "message", Title: "Claude", Style: CardStyleAnswer, Tail: true}
	alert := IslandCard{ID: "bat:ph1", Kind: "alert", Title: "Pixel 8 battery low"}
	// open for as long as it's there, long past a peek, whatever the mouse does, and over full screen
	for i := range 60 {
		ans.Text = strings.Repeat("word ", i)
		m.feedCards(at(time.Duration(i)*time.Second), []IslandCard{ans, alert})
	}
	want(time.Minute, phaseExpanded)
	m.pointer(at(time.Minute), true)
	m.pointer(at(time.Minute+time.Second), false)
	want(2*time.Minute, phaseExpanded)
	m.setQuiet(true)
	want(2*time.Minute, phaseExpanded)
	m.setQuiet(false)
	// a voice card still comes first (a follow-up question being said)
	voice := IslandCard{ID: "voice", Style: CardStyleVoice, Accent: "live"}
	m.feedCards(at(3*time.Minute), []IslandCard{voice, ans, alert})
	want(3*time.Minute, phaseVoice)
	// gone: the card behind it has its peek, as after any first card, then the island tucks away
	m.feedCards(at(4*time.Minute), []IslandCard{alert})
	want(4*time.Minute+time.Minute, phaseBar)
	// behind another card it waits like any card
	m.feedCards(at(5*time.Minute), []IslandCard{alert, ans})
	want(5*time.Minute+time.Hour, phaseBar)
	// the Mac shows it as an ordinary card: its peek runs out
	mac := mediaMachine{mac: true}
	mac.setPrefs(DefaultIslandPrefs)
	mac.feedCards(at(0), []IslandCard{ans})
	if p := mac.phase(at(time.Hour)); p == phaseExpanded {
		t.Fatal("the Mac kept an answer open")
	}
}

func TestIslandPointerOn(t *testing.T) {
	var m mediaMachine
	m.setPrefs(DefaultIslandPrefs)
	now := time.Now()
	m.pointer(now, true)
	if !IslandPointerOn() {
		t.Fatal("the mouse is on it")
	}
	m.pointer(now, false)
	if IslandPointerOn() {
		t.Fatal("the mouse left")
	}
	m.pointer(now, true)
	m.dismiss()
	if IslandPointerOn() {
		t.Fatal("dismissed")
	}
}

func TestAnswerLines(t *testing.T) {
	measure := func(s string) int32 { return int32(len([]rune(s))) } // one px a character
	got := wrapText("The quick brown fox jumps over the lazy dog.", 15, measure)
	if want := []string{"The quick brown", "fox jumps over", "the lazy dog."}; !slices.Equal(got, want) {
		t.Fatalf("wrap %q", got)
	}
	if got := wrapText("a supercalifragilistic word", 8, measure); !slices.Equal(got, []string{"a", "supercal", "ifragili", "stic", "word"}) {
		t.Fatalf("a long word: %q", got)
	}
	if got := wrapText("  ", 8, measure); got != nil {
		t.Fatalf("nothing: %q", got)
	}
	for _, l := range wrapText(strings.Repeat("lorem ipsum dolor ", 40), 30, measure) {
		if measure(l) > 30 {
			t.Fatalf("too wide: %q", l)
		}
	}
	lines := []string{"one two", "three four", "five six", "seven eight", "nine ten", "eleven twelve", "thirteen", "fourteen"}
	if got := answerShown(lines[:3], 6, true, 20, measure); !slices.Equal(got, lines[:3]) {
		t.Fatalf("fits: %q", got)
	}
	if got := answerShown(lines, 6, true, 20, measure); !slices.Equal(got, lines[2:]) { // streaming: the newest
		t.Fatalf("tail: %q", got)
	}
	got = answerShown(lines, 6, false, 13, measure) // done: from the start, the last line ending in …
	if !slices.Equal(got[:5], lines[:5]) || got[5] != "eleven…" || measure(got[5]) > 13 {
		t.Fatalf("head: %q", got)
	}
	if got := answerShown(lines, 6, false, 20, measure); got[5] != "eleven twelve…" {
		t.Fatalf("head with room: %q", got)
	}
	if lines[5] != "eleven twelve" {
		t.Fatal("changed its input")
	}
	c := IslandCard{Text: "Line one.\n\nLine   two."}
	if answerText(c) != "Line one. Line two." {
		t.Fatalf("text %q", answerText(c))
	}
}

// Card buttons flow into rows, whole: none shrinks, a full row starts the next, one wider than a row takes it.
func TestFlowButtons(t *testing.T) {
	xs, ws, row, rows := flowButtons([]int32{100, 120, 90, 500, 60}, 300, 8)
	if !slices.Equal(ws, []int32{100, 120, 90, 300, 60}) {
		t.Fatalf("widths %v", ws)
	}
	if !slices.Equal(row, []int{0, 0, 1, 2, 3}) || rows != 4 {
		t.Fatalf("rows %v (%d)", row, rows)
	}
	if !slices.Equal(xs, []int32{0, 108, 0, 0, 0}) {
		t.Fatalf("xs %v", xs)
	}
	if _, _, _, n := flowButtons(nil, 300, 8); n != 0 {
		t.Fatalf("no buttons: %d rows", n)
	}
	long := IslandButton{Label: strings.Repeat("a", 40)}
	if got := []rune(cardBtnLabel(long)); len(got) < 40 {
		t.Fatalf("label cut to %d runes", len(got))
	}
}
