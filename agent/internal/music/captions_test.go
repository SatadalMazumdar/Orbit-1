// SPDX-License-Identifier: GPL-3.0-or-later

package music

import (
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC)

func ids(l Line) []int {
	out := make([]int, len(l.Words))
	for i, w := range l.Words {
		out[i] = w.ID
	}
	return out
}

func texts(l Line) string { return lineText(l.Words) }

func TestCaptionsKeepIDsAsTextGrows(t *testing.T) {
	var c Captions
	c.Update("I will", t0, Cue{})
	first := ids(c.Lines()[0])
	c.Update("I will always", t0.Add(200*time.Millisecond), Cue{})
	l := c.Lines()[0]
	if texts(l) != "I will always" || l.Words[0].ID != first[0] || l.Words[1].ID != first[1] {
		t.Fatalf("grown line %+v, first ids %v", l, first)
	}
	if l.Words[0].Delay != 0 || l.Words[1].Delay != 0 || l.Words[2].Delay != 0 {
		t.Fatalf("kept words or a single new word got a delay: %+v", l.Words)
	}
}

func TestCaptionsRevealDelays(t *testing.T) {
	var c Captions
	c.Update("one two three four", t0, Cue{Tempo: 120}) // half a beat = 250 ms, but all 4 within revealAll
	l := c.Lines()[0]
	step := min(250, revealAll/4)
	for i, w := range l.Words {
		if w.Delay != i*step {
			t.Fatalf("word %d delay %d, want %d", i, w.Delay, i*step)
		}
	}
	c.Reset()
	c.Update("one two", t0, Cue{Tempo: 120}) // few words: the beat's step
	if d := c.Lines()[0].Words[1].Delay; d != 225 && d != 250 {
		t.Fatalf("two words at 120 BPM: delay %d", d)
	}
	c.Reset()
	c.Update("one two", t0, Cue{})
	if d := c.Lines()[0].Words[1].Delay; d != revealNoBeat {
		t.Fatalf("no tempo: delay %d", d)
	}
	if revealStep(400) != revealMin || revealStep(40) != revealMax {
		t.Fatal("reveal step not clamped")
	}
}

func TestCaptionsRevisionGetsNewID(t *testing.T) {
	var c Captions
	c.Update("hold me closer tiny", t0, Cue{})
	before := ids(c.Lines()[0])
	c.Update("hold me closer Tony", t0.Add(300*time.Millisecond), Cue{})
	l := c.Lines()[0]
	after := ids(l)
	if after[0] != before[0] || after[2] != before[2] {
		t.Fatalf("kept words changed ids: %v → %v", before, after)
	}
	if after[3] == before[3] || l.Words[3].Text != "Tony" {
		t.Fatalf("revised word kept its id: %+v", l)
	}
}

func TestCaptionsScrollKeepsIDs(t *testing.T) {
	var c Captions
	c.Update("we are young\nso let's set the world", t0, Cue{})
	n := len(c.Lines())
	last := c.Lines()[n-1]
	// the first line scrolls off the source; the second grows
	c.Update("so let's set the world on fire", t0.Add(400*time.Millisecond), Cue{})
	got := c.Lines()[len(c.Lines())-1]
	if got.ID != last.ID || got.Words[0].ID != last.Words[0].ID || texts(got) != "so let's set the world on fire" {
		t.Fatalf("after scroll %+v (was %+v)", got, last)
	}
	if first := c.Lines()[0]; texts(first) != "we are young" || !first.Done {
		t.Fatalf("closed line changed: %+v", first)
	}
}

func TestCaptionsSplitOnSentence(t *testing.T) {
	var c Captions
	c.Update("Is this the real life? Is this just fantasy", t0, Cue{})
	ls := c.Lines()
	if len(ls) != 2 || texts(ls[0]) != "Is this the real life?" || !ls[0].Done || ls[1].Done {
		t.Fatalf("lines %+v", ls)
	}
}

func TestCaptionsSplitLong(t *testing.T) {
	var c Captions
	c.Update("a b c d e f g h i j k l", t0, Cue{})
	ls := c.Lines()
	if len(ls) != 2 || len(ls[0].Words) != lineMax || texts(ls[1]) != "k l" {
		t.Fatalf("lines %+v", ls)
	}
}

func TestCaptionsClosedLineDoesNotChange(t *testing.T) {
	var c Captions
	c.Update("I want to hold your hand. And", t0, Cue{})
	// the source revises a word of the closed line: it stays as it was, and nothing lands in the open line
	c.Update("I want to hold your hands. And", t0.Add(200*time.Millisecond), Cue{})
	ls := c.Lines()
	if texts(ls[0]) != "I want to hold your hand." || texts(ls[1]) != "And" {
		t.Fatalf("lines %+v", ls)
	}
}

func TestCaptionsPauseClosesLine(t *testing.T) {
	var c Captions
	c.Update("shine bright like a diamond", t0, Cue{})
	if c.Tick(t0.Add(time.Second)) {
		t.Fatal("closed after 1 s")
	}
	if !c.Tick(t0.Add(2*time.Second)) || !c.Lines()[0].Done {
		t.Fatalf("not closed after a pause: %+v", c.Lines())
	}
	c.Update("shine bright like a diamond we're beautiful", t0.Add(2500*time.Millisecond), Cue{})
	ls := c.Lines()
	if len(ls) != 2 || texts(ls[1]) != "we're beautiful" {
		t.Fatalf("after pause %+v", ls)
	}
}

// sing feeds a song line by line, each closed by a pause, and returns each line's decision.
func sing(c *Captions, lines []string, cue func(i int) Cue) []Line {
	now := t0
	var shown string
	var out []Line
	for i, ln := range lines {
		shown = strings.TrimSpace(shown + "\n" + ln)
		if ws := strings.Fields(shown); len(ws) > 30 {
			shown = strings.Join(ws[len(ws)-30:], " ")
		}
		c.Update(shown, now, cue(i))
		now = now.Add(2 * time.Second)
		c.Tick(now)
		ls := c.Lines()
		out = append(out, ls[len(ls)-1])
	}
	return out
}

func TestHookFeaturedFromSecondTime(t *testing.T) {
	var c Captions
	song := []string{
		"walking down the street at night",
		"thinking of the things you said",
		"we will run away together",
		"under all the city lights",
		"we will run away together",
		"nothing left to say tonight",
		"we will run away together",
	}
	got := sing(&c, song, func(int) Cue { return Cue{Level: 0.3} })
	for i, l := range got {
		want := i == 4 || i == 6
		if l.Featured != want {
			t.Errorf("line %d %q featured=%v why=%v, want %v", i, song[i], l.Featured, l.Why, want)
		}
		if want && (len(l.Why) == 0 || l.Why[0] != WhyHook) {
			t.Errorf("line %d why %v", i, l.Why)
		}
	}
}

func TestHookProvisionalWhileOpen(t *testing.T) {
	var c Captions
	sing(&c, []string{"we will run away together tonight"}, func(int) Cue { return Cue{} })
	c.Update("we will run away together tonight\nwe will run", t0.Add(5*time.Second), Cue{})
	ls := c.Lines()
	open := ls[len(ls)-1]
	if open.Done || !open.Featured {
		t.Fatalf("open hook not featured early: %+v", open)
	}
}

func TestDecideRules(t *testing.T) {
	quiet := Cue{Level: 0.2}
	loud := Cue{Level: 0.8, Pulse: 0.7}
	cases := []struct {
		text     string
		seen     int
		cue      Cue
		recent   int
		featured bool
		rule     string
	}{
		{"and I walked along the river thinking about the summer", 0, quiet, 0, false, ""},
		{"oh oh oh oh", 0, quiet, 0, true, WhyChant},
		{"na na na hey hey", 0, quiet, 0, true, WhyChant},
		{"here it comes", 0, Cue{Level: 0.6, Rise: 0.4}, 0, true, WhyDrop},
		{"jump!", 0, loud, 0, true, WhyPunchy},
		{"set me free", 0, Cue{Level: 0.8}, 0, true, WhyLoud},
		{"I feel alive tonight", 0, Cue{Level: 0.5, Pulse: 0.6}, 0, true, WhyEmotion},
		{"love", 0, quiet, 0, false, ""}, // one feeling word over quiet music: plain
		{"we never really talked about the way the summer ended and the night we left the town", 0, loud, 0, false, ""},
		{"walking in the rain", 1, quiet, 0, true, WhyHook},
		// after a featured line, a 2-point line stays plain; a 3-point one doesn't
		{"take me home", 0, Cue{Level: 0.8}, 0, true, WhyLoud},
		{"take me home", 0, Cue{Level: 0.8}, 1, false, ""},
		{"take me home!", 0, Cue{Level: 0.8}, 1, true, WhyExclaim},
		{"", 0, loud, 0, false, ""},
	}
	for _, c := range cases {
		f, why := Decide(c.text, c.seen, c.cue, c.recent)
		if f != c.featured {
			t.Errorf("%q: featured=%v why=%v, want %v", c.text, f, why, c.featured)
			continue
		}
		if c.rule != "" && !strings.Contains(strings.Join(why, ","), c.rule) {
			t.Errorf("%q: why %v, want %s", c.text, why, c.rule)
		}
	}
}

func TestNotEverythingAnimated(t *testing.T) {
	// a loud chorus of short lines: the rate limit keeps some plain
	var c Captions
	song := []string{"come on", "move your feet", "get up", "feel the heat", "come on now", "turn it up"}
	got := sing(&c, song, func(int) Cue { return Cue{Level: 0.8, Pulse: 0.8} })
	featured := 0
	for _, l := range got {
		if l.Featured {
			featured++
		}
	}
	if featured == len(song) || featured == 0 {
		t.Fatalf("%d of %d lines featured", featured, len(song))
	}
}

func TestApproximateMarked(t *testing.T) {
	c := Captions{Approx: true}
	got := sing(&c, []string{"hello there my friend"}, func(int) Cue { return Cue{} })
	if w := got[0].Why; len(w) == 0 || w[len(w)-1] != "approximate" {
		t.Fatalf("approximate line why %v", w)
	}
	c.Reset()
	if !c.Approx {
		t.Fatal("Reset dropped Approx")
	}
}
