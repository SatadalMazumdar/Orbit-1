// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"image"
	"time"
)

// pointerWatch notices that something on the PC holds the pointer: a full-screen game whose anti-cheat drops injected
// input still lets SendInput report success, so the only sign is that the pointer doesn't go where an absolute move
// sent it. Orbit never tries to get around that; it stops sending while it lasts and says why (ErrPointerHeld).
//
// The check costs nothing in normal use: the last absolute target is remembered and the pointer is read once at the
// start of the next batch. Several misses with the pointer sitting still in one spot, then one confirming read
// shortly after a move, make it held. Pure (positions and times come from the caller), so it is tested anywhere.
type pointerWatch struct {
	target  image.Point // the last absolute move sent, in the same physical pixels as the pointer
	sentAt  time.Time
	pending bool        // target not checked yet
	stuck   image.Point // where the pointer sat at the last miss
	misses  int         // misses in a row, all with the pointer in the same spot
	heldAt  time.Time   // zero: not held; else when it was found held (or a probe missed)
}

// aim is what a batch did to the pointer, as far as the watch cares.
type aim int

const (
	aimNone aim = iota // no pointer motion (keys, clicks, scrolls): the pointer should still be at the last target
	aimAt              // the last motion was an absolute move to a known point
	aimLost            // the last motion was relative: no known target
)

const (
	// watchMin: the pointer is read at least this long after the move, so the system has applied it.
	watchMin = 30 * time.Millisecond
	// watchMax: a target older than this says nothing (a person or a program may have moved the pointer since).
	watchMax = 2 * time.Second
	// watchTolerance: the 0..65535 scaling of absolute moves rounds by a pixel or so.
	watchTolerance = 3
	// watchMisses: misses in a row before the confirming read. A person nudging the real mouse gives one miss with
	// the pointer somewhere new, which starts the count again, and the next move that lands resets it; four misses
	// in one unmoving spot only happen when the moves don't arrive. It is also few enough that the phone hears
	// about it within a handful of taps.
	watchMisses = 4
	// watchConfirm: the confirming read waits this long after its move.
	watchConfirm = 40 * time.Millisecond
	// heldRetry: while held, input is refused for this long, then the next batch goes out and its absolute move (if
	// any) is checked again. One probe every 5 s sends almost nothing into a game that holds the pointer, and control
	// comes back within seconds of the game closing, without anything to do on the phone.
	heldRetry = 5 * time.Second
)

// landed: the pointer at a is where a move to b put it.
func landed(a, b image.Point) bool {
	d := a.Sub(b)
	return max(d.X, -d.X) <= watchTolerance && max(d.Y, -d.Y) <= watchTolerance
}

// due reports whether the pointer should be read before the batch at now (a pending target in its time window).
func (w *pointerWatch) due(now time.Time) bool {
	if !w.pending {
		return false
	}
	age := now.Sub(w.sentAt)
	return age >= watchMin && age < watchMax
}

// observe takes the pointer read at the start of a batch (ok false: it couldn't be read) and compares it with the
// pending target. Too soon after the move it is ignored and the target stays pending; too late it is dropped.
func (w *pointerWatch) observe(now time.Time, pos image.Point, ok bool) {
	if !w.pending {
		return
	}
	age := now.Sub(w.sentAt)
	if age < watchMin {
		return
	}
	w.pending = false
	if age >= watchMax || !ok {
		return
	}
	if landed(pos, w.target) {
		w.misses, w.heldAt = 0, time.Time{}
		return
	}
	if w.misses > 0 && !landed(pos, w.stuck) { // the pointer moves by itself: a person at the PC, not a hold
		w.misses = 0
	}
	w.stuck = pos
	w.misses++
}

// allow reports whether a batch may be sent at now: not while held, until heldRetry has passed.
func (w *pointerWatch) allow(now time.Time) bool {
	return w.heldAt.IsZero() || now.Sub(w.heldAt) >= heldRetry
}

// sent records a batch that went out at now.
func (w *pointerWatch) sent(now time.Time, a aim, at image.Point) {
	switch a {
	case aimAt:
		w.target, w.sentAt, w.pending = at, now, true
	case aimLost:
		w.pending = false
	}
}

// confirming reports whether the batch just sent needs the confirming read of its pending target (after
// watchConfirm): enough misses in a row, or a probe while held.
func (w *pointerWatch) confirming() bool {
	return w.pending && (w.misses >= watchMisses || !w.heldAt.IsZero())
}

// settle takes the confirming read and reports whether the pointer is held. A hit, an unreadable pointer, or a
// pointer that moved somewhere else (a person at the PC) ends it.
func (w *pointerWatch) settle(now time.Time, pos image.Point, ok bool) bool {
	w.pending = false
	if ok && !landed(pos, w.target) && landed(pos, w.stuck) {
		w.stuck, w.heldAt = pos, now
		return true
	}
	w.misses, w.heldAt = 0, time.Time{}
	return false
}

// releases keeps the events of a refused batch that only let go (button and key ups), so nothing stays pressed on
// the PC when input stops mid-gesture.
func releases(evs []InputEvent) []InputEvent {
	var out []InputEvent
	for _, e := range evs {
		if e.Kind == "up" || e.Kind == "keyup" || e.Kind == "vk" && e.Up {
			out = append(out, e)
		}
	}
	return out
}
