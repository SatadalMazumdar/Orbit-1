// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"reflect"
	"testing"
)

// The Ask Claude shortcut (PROTOCOL 49.16): a press waits for a question as "Orbit, ask Claude" alone does, a second
// press takes it back, a press while the question is said drops it, and a stretch that started just before the
// press is the question.
func TestSessionAskKey(t *testing.T) {
	us := map[int]*utter{1: {finals: []string{"What's the capital of France?"}, secs: 2},
		2: {finals: []string{"Orbit, pause"}, secs: 1}}
	r := newAskRig(us)
	if r.s.AskWaiting() {
		t.Fatal("waiting before a press")
	}
	// a press, then the question without "Orbit"
	if !r.s.AskKey() || !r.s.AskWaiting() || len(r.dict) != 1 || r.dict[0] != "" {
		t.Fatalf("press: waiting %v, dictating %q", r.s.AskWaiting(), r.dict)
	}
	r.play(0, 1)
	r.play(1, 2)
	if !r.s.AskWaiting() {
		t.Fatal("not waiting while the question is said")
	}
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked, []string{"What's the capital of France?"}) || r.s.AskWaiting() || len(r.said) != 0 {
		t.Fatalf("asked %q, said %v, waiting %v", r.asked, r.said, r.s.AskWaiting())
	}

	// a second press takes it back: the card goes, what's said next is nobody's business
	r.live = nil
	r.s.AskKey()
	if r.s.AskKey() || r.s.AskWaiting() || len(r.live) == 0 || r.live[len(r.live)-1] != "" {
		t.Fatalf("second press: waiting %v, live %q", r.s.AskWaiting(), r.live)
	}
	r.play(1, 2)
	r.play(0, 1.5)
	if len(r.asked) != 1 {
		t.Fatalf("asked after a cancel: %q", r.asked)
	}

	// a press while the question is said drops it, and it stops being read for the island
	r.s.AskKey()
	r.play(1, 1)
	calls := r.e.calls
	if r.s.AskKey() || r.s.AskWaiting() {
		t.Fatal("still waiting after a press during the question")
	}
	r.play(1, 1)
	r.play(0, 1.5)
	if len(r.asked) != 1 || len(r.said) != 0 || r.e.calls != calls {
		t.Fatalf("a dropped question: asked %q, said %v, %d readings", r.asked, r.said, r.e.calls-calls)
	}

	// a stretch that started just before the press is the question
	r.play(1, 0.3)
	if !r.s.AskKey() {
		t.Fatal("no wait")
	}
	r.play(1, 1.7)
	r.play(0, 1.5)
	if len(r.asked) != 2 || r.asked[1] != "What's the capital of France?" {
		t.Fatalf("late press: asked %q", r.asked)
	}

	// a command already under way stays one (and its result takes the island over)
	r.play(2, 1)
	r.s.AskKey()
	r.play(0, 1.5)
	if len(r.said) != 1 || len(r.asked) != 2 {
		t.Fatalf("a command: said %v, asked %q", r.said, r.asked)
	}
	// talk that began well before the press isn't the question: the next stretch is
	r.play(1, 1.5)
	r.s.AskKey()
	r.play(1, 0.5)
	r.play(0, 1.5)
	if !r.s.AskWaiting() || len(r.asked) != 2 {
		t.Fatalf("earlier talk: waiting %v, asked %q", r.s.AskWaiting(), r.asked)
	}
	// nothing follows: the wait ends by itself
	r.play(0, 7)
	if r.s.AskWaiting() || len(r.asked) != 2 {
		t.Fatalf("after the wait: waiting %v, asked %q", r.s.AskWaiting(), r.asked)
	}

	// without asking (Ask Claude off) a press does nothing
	r2 := newRig(us)
	if r2.s.AskKey() || r2.s.AskWaiting() || len(r2.live) != 0 {
		t.Fatal("a press without asking")
	}
}
