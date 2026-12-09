// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"slices"
	"testing"
)

// A recorded meeting's backlog keeps the place of each stretch it drops (never its samples), gives back the ones still
// waiting, and takes back one whose reading didn't finish; without Keep it keeps nothing, as before.
func TestBacklogKeepsPlaces(t *testing.T) {
	st := func(who string, from, secs int) Stretch {
		return Stretch{Who: who, From: from * Rate, To: (from + secs) * Rate, Samples: make([]float32, secs*Rate)}
	}
	var b Backlog
	b.Push(st(Me, 0, 25))
	b.Push(st(Them, 30, 25))
	b.Push(st(Me, 60, 25)) // 75 s waiting: the oldest goes
	if b.Dropped != 1 || b.Skipped != nil {
		t.Fatalf("without Keep: dropped %d, kept %+v", b.Dropped, b.Skipped)
	}
	k := Backlog{Keep: true}
	k.Push(st(Me, 0, 25))
	k.Push(st(Them, 30, 25))
	k.Push(st(Me, 60, 25))
	if k.Dropped != 1 || !slices.Equal(k.Skipped, []Place{{Who: Me, From: 0, To: 25 * Rate}}) {
		t.Fatalf("with Keep: dropped %d, kept %+v", k.Dropped, k.Skipped)
	}
	s, _ := k.Pop()
	k.Back(s) // the meeting stopped during its reading
	if rest := k.Rest(); !slices.Equal(rest, []Place{{Them, 30 * Rate, 55 * Rate}, {Me, 60 * Rate, 85 * Rate}}) {
		t.Fatalf("rest %+v", rest)
	}
	if _, ok := k.Pop(); ok || len(k.Rest()) != 0 {
		t.Fatal("Rest didn't empty it")
	}
}

// Add says whether the line went in (not for no words, a line said to Orbit or an echo); Clone shares nothing.
func TestTranscriptAddSaysAndClones(t *testing.T) {
	var tr Transcript
	if tr.Add(Me, 0, Rate, "  ") || !tr.Add(Them, 0, 2*Rate, "we ship on friday") || tr.Add(Me, 0, 2*Rate, "we ship on friday") {
		t.Fatal("Add's answer")
	}
	tr.ForOrbit(10*Rate, 12*Rate)
	if tr.Add(Me, 10*Rate, 11*Rate, "orbit answer that") || tr.Echoes != 1 {
		t.Fatalf("said to Orbit went in, or echoes %d", tr.Echoes)
	}
	c := tr.Clone()
	c.Add(Them, 20*Rate, 21*Rate, "later")
	if len(tr.Lines()) != 1 || len(c.Lines()) != 2 || c.Add(Me, 10*Rate, 11*Rate, "orbit stop") {
		t.Fatal("the clone shares lines, or lost what was said to Orbit")
	}
}
