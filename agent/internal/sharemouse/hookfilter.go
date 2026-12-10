// SPDX-License-Identifier: GPL-3.0-or-later

package sharemouse

import (
	"sync/atomic"
	"time"
)

// Windows virtual keys the filter itself looks at.
const (
	VKEscape   = 0x1B
	VKLControl = 0xA2
	VKRControl = 0xA3
	VKLMenu    = 0xA4
	VKRMenu    = 0xA5
	VKControl  = 0x11
	VKMenu     = 0x12
)

// HookFilter decides, inside the low-level hook procedures, what happens to each real input event while the mouse
// is away: it is swallowed and queued for the device, or let through to this PC. It never blocks (Queue.Push) and
// keeps its own key state, because GetAsyncKeyState can't see keys the hook swallows.
//
//   - Injected keys pass (they aren't the person's hands); injected mouse events are swallowed and dropped (nothing
//     else moves the waiting pointer).
//   - A key that comes up without having gone down while away was held on this PC when the mouse crossed: it passes,
//     so nothing stays stuck here.
//   - Ctrl+Alt+Esc is never queued as a key: Esc is swallowed (with its repeats and its up) and EvChord queued.
//   - While Pass is set, everything passes: the emergency exit when the Go side stops taking events.
//
// Key and Mouse are called on the hook thread only; Pass, Seen and Chord are safe from any goroutine.
type HookFilter struct {
	Q *Queue

	pass  atomic.Bool
	seen  atomic.Int64 // UnixNano of the last hook call (any event, injected too)
	chord atomic.Int64 // UnixNano of the last Ctrl+Alt+Esc (0 = none pending)

	down     [256]bool // went down while away (its up is swallowed and queued)
	escChord bool      // Esc went down as the chord: its repeats and up are swallowed
	lctrl    bool
	rctrl    bool
	lalt     bool
	ralt     bool
}

// Reset starts a capture: ctrl and alt say whether they are held right now (read before the hook goes in).
func (f *HookFilter) Reset(ctrl, alt bool, now time.Time) {
	f.down = [256]bool{}
	f.escChord = false
	f.lctrl, f.rctrl, f.lalt, f.ralt = ctrl, false, alt, false
	f.chord.Store(0)
	f.seen.Store(now.UnixNano())
	f.pass.Store(false)
}

// SetPass makes the filter let everything through (true) or go back to filtering.
func (f *HookFilter) SetPass(on bool) { f.pass.Store(on) }

// Passing reports whether everything is let through.
func (f *HookFilter) Passing() bool { return f.pass.Load() }

// Seen is when a hook procedure last ran.
func (f *HookFilter) Seen() time.Time { return time.Unix(0, f.seen.Load()) }

// ChordAt is when Ctrl+Alt+Esc was pressed (zero: not pending); ClearChord forgets it once the mouse is back.
func (f *HookFilter) ChordAt() time.Time {
	n := f.chord.Load()
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

func (f *HookFilter) ClearChord() { f.chord.Store(0) }

func (f *HookFilter) modifier(vk uint16, up bool) {
	switch vk {
	case VKLControl, VKControl:
		f.lctrl = !up
	case VKRControl:
		f.rctrl = !up
	case VKLMenu, VKMenu:
		f.lalt = !up
	case VKRMenu:
		f.ralt = !up
	}
}

// Key handles one keyboard event; true = swallow it.
func (f *HookFilter) Key(k Key, up, injected bool, now time.Time) bool {
	f.seen.Store(now.UnixNano())
	if f.pass.Load() || injected || k.VK == 0 || k.VK > 255 {
		return false
	}
	f.modifier(k.VK, up)
	if k.VK == VKEscape && (f.escChord || !up && (f.lctrl || f.rctrl) && (f.lalt || f.ralt)) {
		if !up && !f.escChord {
			f.escChord = true
			f.chord.Store(now.UnixNano())
			f.Q.Push(Event{Kind: EvChord})
		}
		if up {
			f.escChord = false
		}
		return true
	}
	if up {
		if !f.down[k.VK] {
			return false // held before the mouse crossed: comes up here
		}
		f.down[k.VK] = false
	} else {
		f.down[k.VK] = true
	}
	f.Q.Push(Event{Kind: EvKey, K: k, Up: up})
	return true
}

// Mouse handles one mouse event (a move of dx, dy; a button b going down or up; a wheel turn); true = swallow it.
func (f *HookFilter) Mouse(e Event, injected bool, now time.Time) bool {
	f.seen.Store(now.UnixNano())
	if f.pass.Load() {
		return false
	}
	if injected {
		return true
	}
	if e.Kind == EvMove && e.DX == 0 && e.DY == 0 {
		return true
	}
	f.Q.Push(e)
	return true
}
