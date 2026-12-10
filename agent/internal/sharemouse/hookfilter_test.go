// SPDX-License-Identifier: GPL-3.0-or-later

package sharemouse

import (
	"testing"
	"time"
)

func takeAll(q *Queue) []Event {
	evs, _ := q.Take(nil, time.Now())
	return evs
}

func TestChordIsNeverForwarded(t *testing.T) {
	q := NewQueue()
	f := &HookFilter{Q: q}
	now := time.Now()
	f.Reset(false, false, now)
	ctrl, alt, esc := Key{VK: VKLControl, Scan: 0x1D}, Key{VK: VKLMenu, Scan: 0x38}, Key{VK: VKEscape, Scan: 0x01}
	for _, k := range []Key{ctrl, alt} {
		if !f.Key(k, false, false, now) {
			t.Fatal("modifier not swallowed")
		}
	}
	for range 3 { // Esc and its repeats
		if !f.Key(esc, false, false, now) {
			t.Fatal("Esc reached this PC")
		}
	}
	if !f.Key(esc, true, false, now) {
		t.Fatal("Esc's up reached this PC")
	}
	evs := takeAll(q)
	chords := 0
	for _, e := range evs {
		if e.Kind == EvKey && e.K.VK == VKEscape {
			t.Fatal("Esc was queued for the device")
		}
		if e.Kind == EvChord {
			chords++
		}
	}
	if chords != 1 || f.ChordAt().IsZero() {
		t.Fatalf("chords %d", chords)
	}
	f.ClearChord()
	// Esc alone goes to the device.
	f.Key(ctrl, true, false, now)
	f.Key(alt, true, false, now)
	takeAll(q)
	f.Key(esc, false, false, now)
	if evs := takeAll(q); len(evs) != 1 || evs[0].Kind != EvKey {
		t.Fatalf("plain Esc: %v", evs)
	}
}

func TestChordWithModifiersHeldBeforeCrossing(t *testing.T) {
	q := NewQueue()
	f := &HookFilter{Q: q}
	now := time.Now()
	f.Reset(true, true, now) // Ctrl and Alt were already down when the hooks went in
	if !f.Key(Key{VK: VKEscape}, false, false, now) {
		t.Fatal("Esc passed")
	}
	if evs := takeAll(q); len(evs) != 1 || evs[0].Kind != EvChord {
		t.Fatalf("got %v", evs)
	}
}

func TestKeyHeldBeforeCrossingComesUpHere(t *testing.T) {
	q := NewQueue()
	f := &HookFilter{Q: q}
	now := time.Now()
	f.Reset(false, false, now)
	if f.Key(Key{VK: 'W'}, true, false, now) {
		t.Fatal("the up of a key held here was swallowed")
	}
	if len(takeAll(q)) != 0 {
		t.Fatal("it was sent to the device")
	}
	f.Key(Key{VK: 'W'}, false, false, now)
	if !f.Key(Key{VK: 'W'}, true, false, now) {
		t.Fatal("the up of a key pressed while away passed")
	}
}

func TestInjectedAndPass(t *testing.T) {
	q := NewQueue()
	f := &HookFilter{Q: q}
	now := time.Now()
	f.Reset(false, false, now)
	if f.Key(Key{VK: 'A'}, false, true, now) {
		t.Error("an injected key was swallowed")
	}
	if !f.Mouse(Event{Kind: EvMove, DX: 5}, true, now) {
		t.Error("an injected move passed")
	}
	if len(takeAll(q)) != 0 {
		t.Error("injected input was queued")
	}
	f.SetPass(true)
	if f.Key(Key{VK: 'A'}, false, false, now) || f.Mouse(Event{Kind: EvMove, DX: 5}, false, now) {
		t.Error("pass mode swallowed")
	}
	if f.Seen() != now.Truncate(0) && !f.Seen().Equal(now) {
		t.Error("seen")
	}
}

func TestQueueMergesMovesUnderLoad(t *testing.T) {
	q := NewQueue()
	for range 10000 {
		q.Push(Event{Kind: EvMove, DX: 1, DY: -1})
	}
	evs, over := q.Take(nil, time.Now())
	if over || len(evs) != 1 || evs[0].DX != 10000 || evs[0].DY != -10000 {
		t.Fatalf("merged: over %v %v", over, evs)
	}
	// Full of keys: a move is carried, a key overflows.
	for i := range QueueSize {
		q.Push(Event{Kind: EvKey, K: Key{VK: uint16(i%200 + 1)}})
	}
	q.Push(Event{Kind: EvMove, DX: 7})
	q.Push(Event{Kind: EvMove, DX: 3})
	q.Push(Event{Kind: EvKey})
	evs, over = q.Take(nil, time.Now())
	if !over || len(evs) != QueueSize+1 || evs[QueueSize].DX != 10 {
		t.Fatalf("over %v len %d last %v", over, len(evs), evs[len(evs)-1])
	}
	select {
	case <-q.Signal():
	default:
		t.Fatal("no signal")
	}
}

func TestQueueStuck(t *testing.T) {
	q := NewQueue()
	now := time.Now()
	q.Reset(now)
	if q.Stuck(now.Add(time.Hour), time.Second) {
		t.Fatal("empty queue stuck")
	}
	q.Push(Event{Kind: EvKey})
	if q.Stuck(now.Add(500*time.Millisecond), time.Second) || !q.Stuck(now.Add(2*time.Second), time.Second) {
		t.Fatal("stuck")
	}
}

func TestAndroidKeys(t *testing.T) {
	cases := []struct {
		k    Key
		want int
	}{
		{Key{VK: 'A'}, 29}, {Key{VK: 'Z'}, 54}, {Key{VK: '0'}, 7}, {Key{VK: '9'}, 16},
		{Key{VK: 0xBC}, 55}, {Key{VK: 0xBE}, 56}, {Key{VK: 0xBF}, 76}, {Key{VK: 0xBA}, 74}, {Key{VK: 0xDE}, 75},
		{Key{VK: 0xDB}, 71}, {Key{VK: 0xDD}, 72}, {Key{VK: 0xDC}, 73}, {Key{VK: 0xBD}, 69}, {Key{VK: 0xBB}, 70}, {Key{VK: 0xC0}, 68},
		{Key{VK: 0xA0}, 59}, {Key{VK: 0xA1}, 60}, {Key{VK: 0xA2}, 113}, {Key{VK: 0xA3}, 114}, {Key{VK: 0xA4}, 57},
		{Key{VK: 0xA5}, 58}, {Key{VK: 0x5B}, 117}, {Key{VK: 0x14}, 115},
		{Key{VK: 0x25}, 21}, {Key{VK: 0x26}, 19}, {Key{VK: 0x27}, 22}, {Key{VK: 0x28}, 20},
		{Key{VK: 0x08}, 67}, {Key{VK: 0x2E}, 112}, {Key{VK: 0x2D}, 124}, {Key{VK: 0x24}, 122}, {Key{VK: 0x23}, 123},
		{Key{VK: 0x21}, 92}, {Key{VK: 0x22}, 93},
		{Key{VK: 0x70}, 131}, {Key{VK: 0x7B}, 142},
		{Key{VK: 0x0D}, 66}, {Key{VK: 0x0D, Ext: true}, 160}, {Key{VK: 0x1B}, 111}, {Key{VK: 0x09}, 61}, {Key{VK: 0x20}, 62},
		{Key{VK: 0x60}, 144}, {Key{VK: 0x6B}, 157},
		{Key{VK: 0xFF}, 0}, {Key{VK: 0x7C}, 0}, // F13: none
	}
	for _, c := range cases {
		if got := AndroidKey(c.k); got != c.want {
			t.Errorf("AndroidKey(%#x ext %v) = %d, want %d", c.k.VK, c.k.Ext, got, c.want)
		}
	}
}
