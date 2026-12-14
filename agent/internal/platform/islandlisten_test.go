// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"testing"
	"time"
)

// Two rows of shortcuts (the Windows island): ⋯ only once both rows are full; one row stays the Mac's.
func TestIslandRows(t *testing.T) {
	mk := func(n int) []IslandShortcut {
		out := make([]IslandShortcut, n)
		for i := range out {
			out[i].ID = string(rune('a' + i))
		}
		return out
	}
	for _, n := range []int{1, islandRowMax, islandRowMax + 1, 2 * islandRowMax} {
		if row, more := islandRows(mk(n), true, 2); len(row) != n || more != nil {
			t.Fatalf("%d shortcuts in two rows: %d shown, %d behind ⋯", n, len(row), len(more))
		}
	}
	row, more := islandRows(mk(2*islandRowMax+3), true, 2)
	if len(row) != 2*islandRowMax-1 || len(more) != 4 || more[0].ID != string(rune('a'+2*islandRowMax-1)) {
		t.Fatalf("15 shortcuts in two rows: %d shown, %d behind ⋯", len(row), len(more))
	}
	if row, more := islandRows(mk(4), false, 2); row != nil || more != nil {
		t.Fatal("hidden shortcuts show")
	}
	if row, more := islandRow(mk(islandRowMax+1), true); len(row) != islandRowMax-1 || len(more) != 2 {
		t.Fatalf("one row: %d shown, %d behind ⋯", len(row), len(more))
	}
}

// The Listen and Record group's buttons in each state.
func TestIslandListenSlots(t *testing.T) {
	for _, c := range []struct {
		l    IslandListen
		want []string
	}{
		{IslandListen{}, nil},
		{IslandListen{On: true}, []string{ListenDictate}},
		{IslandListen{On: true, Dict: true}, []string{ListenDictate}},
		{IslandListen{On: true, Meeting: true, Rec: true}, []string{ListenPause, ListenStop}},
		{IslandListen{Meeting: true, Paused: true}, []string{ListenResume, ListenStop}}, // a meeting shows even with voice off
	} {
		got := c.l.slots()
		if len(got) != len(c.want) {
			t.Fatalf("%+v: %v, want %v", c.l, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("%+v: %v, want %v", c.l, got, c.want)
			}
			if title, _ := c.l.caption(got[i]); title == "" {
				t.Fatalf("%+v: %s says nothing", c.l, got[i])
			}
		}
	}
}

// A click on Listen waits the double-click time: a second click within it records (and the first never dictates);
// one alone dictates once the time is over, not before.
func TestListenClicks(t *testing.T) {
	const dbl = 500 * time.Millisecond
	t0 := time.Unix(1000, 0)
	var c listenClicks
	if a := c.press(t0, dbl); a != "" {
		t.Fatalf("the first click ran %q at once", a)
	}
	if w := c.wait(t0, dbl); w <= dbl-time.Millisecond || w > dbl+2*time.Millisecond {
		t.Fatalf("it waits %v", w)
	}
	if a := c.due(t0.Add(dbl/2), dbl); a != "" {
		t.Fatalf("due before the double-click time: %q", a)
	}
	if a := c.press(t0.Add(300*time.Millisecond), dbl); a != ListenRecord {
		t.Fatalf("a double click: %q", a)
	}
	if a := c.due(t0.Add(2*dbl), dbl); a != "" || c.wait(t0.Add(2*dbl), dbl) != 0 {
		t.Fatalf("the double click's first click dictated too: %q", a)
	}

	// a single click: dictation once the time is over
	t1 := t0.Add(10 * time.Second)
	c.press(t1, dbl)
	if a := c.due(t1.Add(dbl+time.Millisecond), dbl); a != ListenDictate {
		t.Fatalf("a single click: %q", a)
	}
	// two clicks further apart than the time: two single clicks
	t2 := t1.Add(10 * time.Second)
	c.press(t2, dbl)
	if a := c.press(t2.Add(dbl+50*time.Millisecond), dbl); a == ListenRecord {
		t.Fatalf("slow clicks made a double click: %q", a)
	}
}

// A click after a waiting one was due, before its timer fired: the waiting one dictates, the new one waits.
func TestListenClicksLate(t *testing.T) {
	var c listenClicks
	t0 := time.Unix(0, 0)
	dbl := 500 * time.Millisecond
	c.press(t0, dbl)
	if a := c.press(t0.Add(600*time.Millisecond), dbl); a != ListenDictate {
		t.Fatalf("late click: %q", a)
	}
	if a := c.due(t0.Add(1200*time.Millisecond), dbl); a != ListenDictate {
		t.Fatalf("second click: %q", a)
	}
}
