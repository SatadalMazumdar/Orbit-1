// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"math"
	"strings"
	"testing"
	"time"
)

// The voice pill (CardStyleVoice): when it shows, how wide it is, which words stay in view and how it moves.

func TestMachineVoiceCard(t *testing.T) {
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
	alert := IslandCard{ID: "bat:ph1", Kind: "alert", Title: "Pixel 8 battery low"}
	m.feedCards(at(0), []IslandCard{alert})
	want(0, phaseExpanded)
	want(20*time.Second, phaseBar) // its peek is over: it waits in the bar

	// a voice card shows at once, before the waiting card, and stays as long as it is there (no peek to run out),
	// whatever the mouse does
	voice := IslandCard{ID: "voice", Kind: "info", Icon: "mic", Style: CardStyleVoice, Accent: "live"}
	m.feedCards(at(30*time.Second), []IslandCard{voice, alert})
	want(30*time.Second, phaseVoice)
	for i := range 100 { // words arriving ten times a second
		voice.Text = strings.Repeat("w", i)
		m.feedCards(at(30*time.Second+time.Duration(i)*100*time.Millisecond), []IslandCard{voice, alert})
	}
	want(time.Minute, phaseVoice)
	m.pointer(at(time.Minute), true)
	want(time.Minute, phaseVoice)
	m.pointer(at(time.Minute+time.Second), false)
	want(time.Minute+5*time.Second, phaseVoice)

	// gone: back to what it showed before, without the waiting card peeking again (it isn't new)
	m.feedCards(at(2*time.Minute), []IslandCard{alert})
	want(2*time.Minute, phaseBar)

	// the voice card after another card (most important first): it still comes first
	m.feedCards(at(3*time.Minute), []IslandCard{alert, voice})
	want(3*time.Minute, phaseVoice)
	m.feedCards(at(3*time.Minute+time.Second), []IslandCard{alert})
	want(3*time.Minute+time.Second, phaseBar)

	// the Mac shows it as an ordinary card
	mac := mediaMachine{mac: true}
	mac.setPrefs(DefaultIslandPrefs)
	mac.feedCards(at(0), []IslandCard{voice})
	if p := mac.phase(at(0)); p != phaseExpanded {
		t.Fatalf("the Mac: phase %d, want the card", p)
	}
}

// A card's Until wakes the island when it comes, so the card goes on time — not at the next unrelated wake.
func TestCardUntilWakes(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	var m mediaMachine
	m.setPrefs(DefaultIslandPrefs)
	voice := IslandCard{ID: "voice", Style: CardStyleVoice, Text: "orbit pause", Until: t0.Add(1500 * time.Millisecond)}
	m.feedCards(t0, []IslandCard{voice})
	if n := m.next(t0); n != 1500*time.Millisecond {
		t.Fatalf("next %v, want the voice card's Until", n)
	}
	// the earliest Until of all the cards, the waiting ones too; past ones are no wake
	a := IslandCard{ID: "a", Title: "A", Until: t0.Add(time.Hour)}
	b := IslandCard{ID: "b", Title: "B", Until: t0.Add(3 * time.Second)}
	m.feedCards(t0, []IslandCard{a, b})
	m.pointer(t0, true) // no peek left to wake for
	m.pointer(t0, false)
	m.leftAt = time.Time{}
	if n := m.next(t0); n != 3*time.Second {
		t.Fatalf("next %v, want b's Until", n)
	}
	if u := cardsUntil([]IslandCard{{}, a}); !u.Equal(a.Until) {
		t.Fatalf("cardsUntil %v", u)
	}
	if !cardsUntil(nil).IsZero() {
		t.Fatal("no cards, no Until")
	}
}

func TestSplitVoice(t *testing.T) {
	a, b := IslandCard{ID: "a"}, IslandCard{ID: "b"}
	v := IslandCard{ID: "voice", Style: CardStyleVoice}
	if _, ok, rest := splitVoice([]IslandCard{a, b}); ok || len(rest) != 2 {
		t.Fatal("no voice card")
	}
	got, ok, rest := splitVoice([]IslandCard{a, v, b, v})
	if !ok || got.ID != "voice" || len(rest) != 2 || rest[0].ID != "a" || rest[1].ID != "b" {
		t.Fatalf("split: %v %v %v", got, ok, rest)
	}
}

func TestVoiceText(t *testing.T) {
	if s := voiceText(IslandCard{}); s != voiceListening {
		t.Fatalf("no words: %q", s)
	}
	if s := voiceText(IslandCard{Text: "  orbit \n pause "}); s != "orbit pause" {
		t.Fatalf("cleaned: %q", s)
	}
	long := strings.Repeat("a", 300) + " the newest words"
	s := voiceText(IslandCard{Text: long})
	if !strings.HasSuffix(s, "the newest words") || len([]rune(s)) != voiceKeep {
		t.Fatalf("a long transcript keeps its end: %d runes, %q…", len([]rune(s)), s[:10])
	}
}

func TestVoicePillWidth(t *testing.T) {
	const chrome, minW, maxW = 60, 150, 420
	for _, c := range []struct{ text, want int32 }{
		{0, minW},    // Listening…, a short word: never narrower than minW
		{50, minW},   // 110 px of pill: still minW
		{120, 180},   // grows with the words
		{360, maxW},  // as wide as the island at most
		{2000, maxW}, // …however much is said
		{maxW - chrome, maxW},
	} {
		if got := voicePillW(c.text, chrome, minW, maxW); got != c.want {
			t.Errorf("text %d: width %d, want %d", c.text, got, c.want)
		}
	}
	if got := voicePillW(10, chrome, 150, 100); got != 150 { // a max under the min: the min wins
		t.Errorf("max < min: %d", got)
	}
}

// Words wider than their box keep their end in view; the start runs under the fade at the box's left.
func TestVoiceTail(t *testing.T) {
	if x, over := voiceTextX(40, 300, 200); x != 40 || over {
		t.Fatalf("fits: x %d over %v", x, over)
	}
	if x, over := voiceTextX(40, 300, 260); x != 40 || over {
		t.Fatalf("just fits: x %d over %v", x, over)
	}
	x, over := voiceTextX(40, 300, 500)
	if !over || x+500 != 300 {
		t.Fatalf("too long: x %d over %v (its end must sit at the box's right)", x, over)
	}
	if voiceFade(0, 40, 20, false) != 1 {
		t.Fatal("a text that fits doesn't fade")
	}
	if voiceFade(39, 40, 20, true) != 0 || voiceFade(10, 40, 20, true) != 0 {
		t.Fatal("left of the box: nothing shows")
	}
	if voiceFade(60, 40, 20, true) != 1 || voiceFade(200, 40, 20, true) != 1 {
		t.Fatal("past the fade: all of it")
	}
	prev := -1.0
	for x := int32(40); x <= 60; x++ {
		k := voiceFade(x, 40, 20, true)
		if k < prev || k < 0 || k > 1 {
			t.Fatalf("the fade rises smoothly: %v after %v at %d", k, prev, x)
		}
		prev = k
	}
}

// The voice pill's spring: retargeting keeps where it is and how fast it goes (no stop at each new word), it
// settles in about 0.3 s, and from rest it doesn't overshoot.
func TestVoiceSpring(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	s := springFrom(t0, 150, 0, 300) // at 150 px, still, heading for 300
	end := 0.0
	for ms := 0; ms <= 400; ms += 5 {
		off, _ := s.state(t0.Add(time.Duration(ms) * time.Millisecond))
		if off > 1e-9 {
			t.Fatalf("from rest it overshoots at %d ms: %v", ms, off)
		}
		end = off
	}
	if math.Abs(end) > 1 || !s.settled(t0.Add(400*time.Millisecond)) {
		t.Fatalf("not settled after 0.4 s: %v px off", end)
	}
	if s.settled(t0.Add(100 * time.Millisecond)) {
		t.Fatal("settled too soon")
	}

	// new words 100 ms in: the target moves on, the motion carries on
	t1 := t0.Add(100 * time.Millisecond)
	off, v := s.state(t1)
	pos := 300 + off
	r := springFrom(t1, pos, v, 360)
	off2, v2 := r.state(t1)
	if math.Abs(360+off2-pos) > 1e-9 || math.Abs(v2-v) > 1e-9 {
		t.Fatalf("retarget jumped: pos %v → %v, speed %v → %v", pos, 360+off2, v, v2)
	}
	// and a frame later it is still on its way at about the same speed (no restart from standstill)
	o3, v3 := r.state(t1.Add(8 * time.Millisecond))
	if 360+o3 <= pos || v3 < v*0.6 {
		t.Fatalf("lost its speed: pos %v → %v, speed %v → %v", pos, 360+o3, v, v3)
	}

	// ten retargets a second for two seconds: it follows smoothly, never faster than the jumps call for
	cur, target, last := springFrom(t0, 150, 0, 150), 150.0, 150.0
	for i := range 200 { // 10 ms steps
		now := t0.Add(time.Duration(i) * 10 * time.Millisecond)
		if i%10 == 0 {
			o, sp := cur.state(now)
			target += 12 // a word or two
			cur = springFrom(now, target-12+o, sp, target)
		}
		o, _ := cur.state(now)
		p := target + o
		if step := math.Abs(p - last); step > 6 {
			t.Fatalf("a jump of %v px in 10 ms at %v", step, now.Sub(t0))
		}
		last = p
	}
	if math.Abs(last-target) > 10 {
		t.Fatalf("fell behind: %v px from %v", last, target)
	}
}
