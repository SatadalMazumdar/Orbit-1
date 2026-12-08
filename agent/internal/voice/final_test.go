// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"errors"
	"reflect"
	"testing"
)

// fakeFinal is the heavy model as Session.Final: it reads an utterance as texts[id] (an error when err is set) and
// counts what it was asked to read.
type fakeFinal struct {
	texts map[int]string
	err   error
	reads []int // the utterance of each reading
}

func (f *fakeFinal) Transcribe(samples []float32) (string, error) {
	id := 0
	for _, v := range samples {
		if v != 0 {
			id = int(v*100 + 0.5)
		}
	}
	f.reads = append(f.reads, id)
	if f.err != nil {
		return "", f.err
	}
	return f.texts[id], nil
}

// With Final set, a finished stretch said to Orbit is read by it once more and that reading runs: a better reading
// of a command wins over the small model's (no voting then); a reading that lost the wake word the small one heard, or
// isn't a sure command while the small one's is, doesn't; when it fails the small one's stands. Speech that isn't
// for Orbit is never read by it, and neither is anything while the stretch goes on.
func TestSessionFinal(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"Orbit next stke"}, partial: "orbit next", secs: 1.3},
		2: {finals: []string{"Orbit, pause."}, secs: 1},
		3: {finals: []string{"Orbit, volume up"}, secs: 1.2},
		4: {finals: []string{"so the satellite is in its place now"}, secs: 2},
		5: {finals: []string{"Orbit, mute"}, secs: 1},
		6: {finals: []string{"Orbit, lock"}, secs: 1},
	})
	f := &fakeFinal{texts: map[int]string{1: "Orbit, next track.", 2: "Orbit, play.", 3: "Albert volume up", 4: "So the satellite is in its place now.",
		5: "Orbit, mutter something", 6: "Orbit, lock."}}
	r.s.Final = f
	for _, id := range []int{1, 2, 3, 4, 5} {
		n := r.e.calls
		r.play(id, r.e.us[id].secs)
		if len(f.reads) != 0 && id != 4 && f.reads[len(f.reads)-1] == id {
			t.Fatalf("utterance %d: read by Final while it went on", id)
		}
		r.play(0, 1)
		if id == 1 && r.e.calls-n > 8 {
			t.Errorf("a sure reading from Final was voted on: %d small readings", r.e.calls-n)
		}
	}
	if got, want := r.runs(), []string{"intent|next", "intent|play", "intent|volume_up", "intent|mute"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ran %v, want %v", got, want)
	}
	if want := []int{1, 2, 3, 5}; !reflect.DeepEqual(f.reads, want) {
		t.Fatalf("Final read %v, want %v (not the talk)", f.reads, want)
	}
	if r.said[0].Heard != "Orbit next track" {
		t.Errorf("heard %q", r.said[0].Heard)
	}
	f.err = errors.New("too slow")
	r.play(6, 1)
	r.play(0, 1)
	if got := r.runs(); got[len(got)-1] != "intent|lock" {
		t.Fatalf("after Final failed: ran %v", got)
	}
}

// A question for Claude is the one Final reads (its words, its punctuation); without the prefix in its reading the
// question still is what follows "Claude"; when it fails or has no words, the small model's question goes.
func TestSessionFinalQuestion(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"Orbit, ask cloud what's the whether in Paris"}, secs: 3},
		2: {finals: []string{"Orbit, ask Claude who wrote Hamlet"}, secs: 2.5}, 3: {finals: []string{"Orbit, ask Claude what time is it"}, secs: 2}})
	f := &fakeFinal{texts: map[int]string{1: "Orbit, ask Claude: what's the weather in Paris?", 2: "Orbit asked Clawed. Who wrote Hamlet?", 3: ""}}
	r.s.Final = f
	for _, id := range []int{1, 2, 3} {
		r.play(0, 1)
		r.play(id, r.e.us[id].secs)
		r.play(0, 2)
	}
	if want := []string{"what's the weather in Paris?", "Who wrote Hamlet?", "what time is it"}; !reflect.DeepEqual(r.asked, want) {
		t.Fatalf("asked %q, want %q", r.asked, want)
	}
	if !reflect.DeepEqual(f.reads, []int{1, 2, 3}) {
		t.Fatalf("Final read %v", f.reads)
	}
}

// Commands in the middle of speech, answers to Orbit's question and training are the small model's alone.
func TestSessionFinalNotMid(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"so I think we should ship it on Friday, Orbit, pause, and then tell the team"}, secs: 8, timed: true}})
	f := &fakeFinal{texts: map[int]string{1: "Orbit, play."}}
	r.s.Final = f
	r.play(0, 1)
	r.play(1, 8)
	r.play(0, 1.5)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|pause"}) || len(f.reads) != 0 {
		t.Fatalf("ran %v, Final read %v", got, f.reads)
	}
	a := newRig(map[int]*utter{1: {finals: []string{"the second one"}, secs: 1}})
	a.s.Final = f
	var answered []string
	a.s.Asking, a.s.Answer = func() bool { return true }, func(text string) { answered = append(answered, text) }
	a.play(1, 1)
	a.play(0, 1)
	if !reflect.DeepEqual(answered, []string{"the second one"}) || len(f.reads) != 0 {
		t.Fatalf("answered %q, Final read %v", answered, f.reads)
	}
	tr := newRig(map[int]*utter{1: {finals: []string{"Orbit, pause."}, secs: 1}})
	tr.s.Final, tr.s.Thorough, tr.s.Heard = f, true, func([]string) {}
	tr.play(1, 1)
	tr.play(0, 1)
	if len(f.reads) != 0 {
		t.Fatalf("training read by Final: %v", f.reads)
	}
}
