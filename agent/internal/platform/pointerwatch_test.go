// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"image"
	"reflect"
	"testing"
	"time"
)

// watchRun drives a pointerWatch the way SendInputEvents does: read before the batch when due, refuse while held,
// record the batch, confirm when asked. pos is where the pointer is when read. It returns whether the batch was
// refused or found held.
type watchRun struct {
	t   *testing.T
	w   pointerWatch
	now time.Time
	pos image.Point // the real pointer
	ok  bool
}

func newRun(t *testing.T) *watchRun {
	return &watchRun{t: t, now: time.Unix(1000, 0), ok: true}
}

// batch sends one batch after gap; follows: the pointer goes where the batch aims (input reaches the PC).
func (r *watchRun) batch(gap time.Duration, a aim, at image.Point, follows bool) (refused, held bool) {
	r.now = r.now.Add(gap)
	if r.w.due(r.now) {
		r.w.observe(r.now, r.pos, r.ok)
	}
	if !r.w.allow(r.now) {
		return true, false
	}
	if follows && a == aimAt {
		r.pos = at
	}
	r.w.sent(r.now, a, at)
	if r.w.confirming() {
		r.now = r.now.Add(watchConfirm)
		return false, r.w.settle(r.now, r.pos, r.ok)
	}
	return false, false
}

func (r *watchRun) misses(n int, gap time.Duration) {
	r.t.Helper()
	for i := range n {
		if refused, held := r.batch(gap, aimAt, image.Pt(100+10*i, 100), false); refused || held {
			r.t.Fatalf("miss %d: refused %v held %v", i+1, refused, held)
		}
	}
}

func TestPointerWatchHeld(t *testing.T) {
	r := newRun(t)
	r.pos = image.Pt(960, 540) // a game keeps the pointer in the middle
	r.misses(watchMisses, 100*time.Millisecond)
	if r.w.misses != watchMisses-1 {
		t.Fatalf("misses %d (the last batch's target isn't checked yet)", r.w.misses)
	}
	// the next batch reads the last target (a miss: now enough), then confirms after its own move
	if refused, held := r.batch(100*time.Millisecond, aimAt, image.Pt(500, 500), false); refused || !held {
		t.Fatalf("not held: refused %v held %v", refused, held)
	}
	// stand down: everything is refused for heldRetry, keys too
	for _, a := range []aim{aimAt, aimNone, aimLost} {
		if refused, _ := r.batch(time.Second, a, image.Pt(1, 1), false); !refused {
			t.Fatalf("aim %d sent while held", a)
		}
	}
	// after heldRetry a probe goes out; still held: refused again for another heldRetry
	if refused, held := r.batch(heldRetry, aimAt, image.Pt(300, 300), false); refused || !held {
		t.Fatalf("probe: refused %v held %v", refused, held)
	}
	if refused, _ := r.batch(heldRetry-time.Millisecond, aimNone, image.Point{}, false); !refused {
		t.Fatal("sent before the next probe")
	}
	// the game closed: the next probe lands and control is back
	if refused, held := r.batch(time.Second, aimAt, image.Pt(300, 300), true); refused || held {
		t.Fatalf("game closed: refused %v held %v", refused, held)
	}
	if !r.w.heldAt.IsZero() || r.w.misses != 0 {
		t.Fatalf("not reset: %+v", r.w)
	}
	if refused, held := r.batch(10*time.Millisecond, aimNone, image.Point{}, false); refused || held {
		t.Fatal("refused after control came back")
	}
}

func TestPointerWatchHitResets(t *testing.T) {
	r := newRun(t)
	r.pos = image.Pt(50, 50)
	r.misses(watchMisses-1, 100*time.Millisecond)
	// a move that lands (checked at the next batch) resets the count
	r.batch(100*time.Millisecond, aimAt, image.Pt(700, 700), true)
	r.batch(100*time.Millisecond, aimNone, image.Point{}, false)
	if r.w.misses != 0 {
		t.Fatalf("misses %d after a hit", r.w.misses)
	}
	// normal use never stands down
	for i := range 50 {
		if refused, held := r.batch(time.Duration(10+i*7)*time.Millisecond, aimAt, image.Pt(i*13, i*7), true); refused || held {
			t.Fatalf("batch %d: refused %v held %v", i, refused, held)
		}
	}
}

func TestPointerWatchTolerance(t *testing.T) {
	for _, c := range []struct {
		d    image.Point
		miss bool
	}{{image.Pt(0, 0), false}, {image.Pt(1, -1), false}, {image.Pt(-3, 3), false}, {image.Pt(4, 0), true}, {image.Pt(0, -4), true}} {
		var w pointerWatch
		t0 := time.Unix(0, 0)
		w.sent(t0, aimAt, image.Pt(400, 300))
		w.observe(t0.Add(50*time.Millisecond), image.Pt(400, 300).Add(c.d), true)
		if got := w.misses == 1; got != c.miss {
			t.Errorf("off by %v: miss %v, want %v", c.d, got, c.miss)
		}
	}
}

func TestPointerWatchTimeWindow(t *testing.T) {
	t0 := time.Unix(0, 0)
	for _, c := range []struct {
		after   time.Duration
		checked bool
	}{{10 * time.Millisecond, false}, {watchMin, true}, {time.Second, true}, {watchMax, false}, {time.Minute, false}} {
		var w pointerWatch
		w.sent(t0, aimAt, image.Pt(10, 10))
		if w.due(t0.Add(c.after)) != c.checked {
			t.Errorf("%v: due %v", c.after, !c.checked)
		}
		w.observe(t0.Add(c.after), image.Pt(900, 900), true)
		if got := w.misses == 1; got != c.checked {
			t.Errorf("%v: counted %v, want %v", c.after, got, c.checked)
		}
	}
	// too soon keeps the target for a later read; too late drops it
	var w pointerWatch
	w.sent(t0, aimAt, image.Pt(10, 10))
	w.observe(t0.Add(5*time.Millisecond), image.Pt(900, 900), true)
	if !w.pending || !w.due(t0.Add(40*time.Millisecond)) {
		t.Fatal("too-soon read dropped the target")
	}
	w.observe(t0.Add(3*time.Second), image.Pt(900, 900), true)
	if w.pending || w.misses != 0 {
		t.Fatalf("stale target counted: %+v", w)
	}
	// a pointer that can't be read says nothing
	w.sent(t0, aimAt, image.Pt(10, 10))
	w.observe(t0.Add(50*time.Millisecond), image.Point{}, false)
	if w.pending || w.misses != 0 {
		t.Fatalf("unreadable pointer counted: %+v", w)
	}
}

// A person at the PC moving the real mouse while the phone controls it: the pointer is somewhere new at each miss, so
// the misses never pile up in one spot and nothing stands down.
func TestPointerWatchLocalUser(t *testing.T) {
	r := newRun(t)
	for i := range 40 {
		r.pos = image.Pt(200+37*i, 300+11*i) // the real mouse keeps moving
		if refused, held := r.batch(80*time.Millisecond, aimAt, image.Pt(900-5*i, 100), false); refused || held {
			t.Fatalf("batch %d: refused %v held %v", i, refused, held)
		}
	}
	// a nudge now and then between moves that land
	r = newRun(t)
	for i := range 40 {
		if i%3 == 0 {
			r.pos = image.Pt(5, 5) // nudged after the move landed
			r.batch(80*time.Millisecond, aimNone, image.Point{}, false)
			continue
		}
		if refused, held := r.batch(80*time.Millisecond, aimAt, image.Pt(400+i, 400), true); refused || held {
			t.Fatalf("batch %d: refused %v held %v", i, refused, held)
		}
	}
	// enough misses in one spot, then the pointer moves away during the confirming read: not held
	r = newRun(t)
	r.pos = image.Pt(960, 540)
	r.misses(watchMisses, 100*time.Millisecond)
	r.now = r.now.Add(100 * time.Millisecond)
	r.w.observe(r.now, r.pos, true)
	r.w.sent(r.now, aimAt, image.Pt(10, 10))
	if !r.w.confirming() || r.w.settle(r.now.Add(watchConfirm), image.Pt(700, 20), true) {
		t.Fatal("held although the pointer moved")
	}
	if r.w.misses != 0 || !r.w.allow(r.now) {
		t.Fatalf("not reset: %+v", r.w)
	}
}

// Relative moves and key-only batches carry no target: they are never checked and never count as misses.
func TestPointerWatchNoTarget(t *testing.T) {
	r := newRun(t)
	r.pos = image.Pt(960, 540)
	for i := range 30 {
		a := aimLost
		if i%2 == 0 {
			a = aimNone
		}
		if refused, held := r.batch(100*time.Millisecond, a, image.Point{}, false); refused || held {
			t.Fatalf("batch %d: refused %v held %v", i, refused, held)
		}
	}
	if r.w.misses != 0 {
		t.Fatalf("misses %d without a target", r.w.misses)
	}
	// a relative move after an absolute one forgets the target
	r.batch(100*time.Millisecond, aimAt, image.Pt(5, 5), false)
	r.batch(10*time.Millisecond, aimLost, image.Point{}, false)
	r.batch(100*time.Millisecond, aimNone, image.Point{}, false)
	if r.w.misses != 0 {
		t.Fatal("target kept after a relative move")
	}
	// a key-only batch after an absolute move checks it (the pointer should still be there)
	r.batch(100*time.Millisecond, aimAt, image.Pt(5, 5), false)
	r.batch(100*time.Millisecond, aimNone, image.Point{}, false)
	if r.w.misses != 1 {
		t.Fatalf("misses %d, want 1", r.w.misses)
	}
}

// After heldRetry, batches without a target go out (a touchpad-mode phone isn't locked out); the next absolute move
// is the probe.
func TestPointerWatchProbeWithoutTarget(t *testing.T) {
	r := newRun(t)
	r.pos = image.Pt(960, 540)
	r.misses(watchMisses, 100*time.Millisecond)
	if _, held := r.batch(100*time.Millisecond, aimAt, image.Pt(1, 1), false); !held {
		t.Fatal("not held")
	}
	if refused, held := r.batch(heldRetry, aimLost, image.Point{}, false); refused || held {
		t.Fatalf("relative move after heldRetry: refused %v held %v", refused, held)
	}
	if refused, held := r.batch(time.Second, aimAt, image.Pt(2, 2), false); refused || !held {
		t.Fatalf("probe: refused %v held %v", refused, held)
	}
}

func TestReleases(t *testing.T) {
	evs := []InputEvent{{Kind: "move"}, {Kind: "down", Button: "left"}, {Kind: "up", Button: "left"}, {Kind: "key"},
		{Kind: "keydown"}, {Kind: "keyup", Keys: []Key{{VK: 0x11}}}, {Kind: "vk", Keys: []Key{{VK: 0x41}}},
		{Kind: "vk", Keys: []Key{{VK: 0x41}}, Up: true}, {Kind: "text", Text: "a"}, {Kind: "click"}, {Kind: "rel"}}
	want := []InputEvent{{Kind: "up", Button: "left"}, {Kind: "keyup", Keys: []Key{{VK: 0x11}}}, {Kind: "vk", Keys: []Key{{VK: 0x41}}, Up: true}}
	if got := releases(evs); !reflect.DeepEqual(got, want) {
		t.Fatalf("releases %+v", got)
	}
	if releases([]InputEvent{{Kind: "move"}}) != nil {
		t.Fatal("releases of a move")
	}
}
