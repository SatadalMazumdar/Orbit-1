// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"reflect"
	"testing"
)

// A sentence said after the launcher's shortcut needs no "Orbit": one command, several in one breath, or one with
// "Orbit" in front; what Orbit isn't sure of keeps its words for Claude.
func TestSentence(t *testing.T) {
	ts := builtins()
	rests := func(sp []Spoken) []string {
		var out []string
		for _, s := range sp {
			out = append(out, s.Rest)
		}
		return out
	}
	for said, want := range map[string][]string{
		"Volume up.":                     {"volume up"},
		"Orbit, pause.":                  {"pause"},
		"mute and lock the computer":     {"mute", "lock the computer"},
		"Make it a bit louder, please.":  {"make it a bit louder please"},
		"Orbit volume down, orbit mute.": {"volume down", "mute"},
		"   ":                            nil,
	} {
		got := Sentence(said, nil, ts)
		if !reflect.DeepEqual(rests(got), want) {
			t.Errorf("Sentence(%q) = %q, want %q", said, rests(got), want)
		}
		for _, s := range got {
			if s.Mid {
				t.Errorf("%q: Mid", said)
			}
		}
	}
	if sp := Sentence("volume up", nil, ts); len(sp) != 1 || len(sp[0].Rank) == 0 || sp[0].Rank[0].ID != "intent|volume_up" {
		t.Fatalf("rank %+v", sp)
	}
	if q, ok := AskAfterKey("ask Claude what the weather is", nil); !ok || q == "" {
		t.Fatalf("ask: %q %v", q, ok)
	}
	if _, ok := AskAfterKey("volume up", nil); ok {
		t.Fatal("volume up asked Claude")
	}
}

// Best: those sharing words with what was said, best first, at most n.
func TestBest(t *testing.T) {
	ts := builtins()
	got := Best("make it louder volume", ts, 3)
	if len(got) == 0 || len(got) > 3 || got[0].ID != "intent|volume_up" && got[0].ID != "intent|volume_down" {
		t.Fatalf("best %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Score > got[i-1].Score {
			t.Fatalf("not best first: %+v", got)
		}
	}
	if got := Best("zzz qqq", ts, 5); len(got) != 0 {
		t.Fatalf("nothing shared: %+v", got)
	}
}

// "Orbit, <command>" in the middle of other speech is marked Mid (never handed to Claude); with the wake word at the
// start it isn't.
func TestSpokenMid(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"so I think we should ship it on friday orbit pause and then tell the team about it and the plan"}, secs: 8.4, timed: true},
		2: {finals: []string{"Orbit pause"}, secs: 1},
	})
	r.play(0, 1)
	r.play(1, 8.4)
	r.play(0, 1)
	if len(r.said) != 1 || len(r.said[0].Commands) != 1 || !r.said[0].Commands[0].Mid {
		t.Fatalf("mid: %+v", r.said)
	}
	r.play(2, 1)
	r.play(0, 1.5)
	if len(r.said) != 2 || r.said[1].Commands[0].Mid {
		t.Fatalf("at the start: %+v", r.said)
	}
}
