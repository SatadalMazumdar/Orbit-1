// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"testing"
)

// keyboard is a fake keyboard: the keys down now.
type keyboard map[uint16]bool

func (k keyboard) pressed(vk uint16) bool { return k[vk] }

func (k keyboard) poll(w *dictWatch) []DictEvent {
	return w.poll(k.pressed, func(own []uint16) bool { return dictOthers(k.pressed, own) })
}

const (
	tCtrl, tLCtrl, tShift, tLWin, tSpace, tD = 0x11, 0xA2, 0x10, 0x5B, 0x20, 0x44
)

var (
	tCtrlWin   = DictKey{ID: "ctrl+win", mods: [][]uint16{{tCtrl}, {tLWin, 0x5C}}, own: []uint16{tCtrl, tLCtrl, 0xA3, tLWin, 0x5C}}
	tCtrlSpace = DictKey{ID: "ctrl+space", mods: [][]uint16{{tCtrl}}, key: tSpace, own: []uint16{tCtrl, tLCtrl, 0xA3, tSpace}}
)

// A shortcut of modifier keys alone counts when exactly its keys are down: not when they're already held as
// watching starts, not with another key down too (a Windows shortcut), and another key joining is reported once.
func TestDictWatchModifiers(t *testing.T) {
	kb := keyboard{tCtrl: true, tLCtrl: true, tLWin: true}
	w := &dictWatch{k: tCtrlWin}
	if ev := kb.poll(w); ev != nil {
		t.Fatalf("held when watching started: %v", ev)
	}
	kb[tLWin] = false
	kb.poll(w)
	kb[tLWin] = true
	if ev := kb.poll(w); !slices.Equal(ev, []DictEvent{DictDown}) {
		t.Fatalf("press: %v", ev)
	}
	if ev := kb.poll(w); ev != nil {
		t.Fatalf("still held: %v", ev)
	}
	kb[tD] = true
	if ev := kb.poll(w); !slices.Equal(ev, []DictEvent{DictOther}) {
		t.Fatalf("D joined: %v", ev)
	}
	if ev := kb.poll(w); ev != nil {
		t.Fatalf("D still down: %v", ev)
	}
	kb[tD], kb[tCtrl], kb[tLCtrl] = false, false, false
	if ev := kb.poll(w); !slices.Equal(ev, []DictEvent{DictUp}) {
		t.Fatalf("release: %v", ev)
	}
	// Shift held first: Ctrl+Shift+Win is not Ctrl+Win, and letting go of Shift alone doesn't make it one
	kb[tShift] = true
	kb.poll(w)
	kb[tCtrl] = true
	if ev := kb.poll(w); ev != nil {
		t.Fatalf("with Shift: %v", ev)
	}
	kb[tShift] = false
	if ev := kb.poll(w); ev != nil {
		t.Fatalf("Shift let go: %v", ev)
	}
	kb[tCtrl] = false
	kb.poll(w)
	kb[tCtrl] = true
	if ev := kb.poll(w); !slices.Equal(ev, []DictEvent{DictDown}) {
		t.Fatalf("pressed again: %v", ev)
	}
}

// A shortcut with an ordinary key: RegisterHotKey reports the press, the keys are read until one of them is up.
func TestDictWatchHotkey(t *testing.T) {
	kb := keyboard{}
	w := &dictWatch{k: tCtrlSpace}
	if w.polling() {
		t.Fatal("polled before a press")
	}
	kb[tCtrl], kb[tSpace] = true, true
	if ev := w.press(); !slices.Equal(ev, []DictEvent{DictDown}) {
		t.Fatalf("press: %v", ev)
	}
	if ev := w.press(); ev != nil { // a repeat
		t.Fatalf("again: %v", ev)
	}
	if !w.polling() {
		t.Fatal("not polled while down")
	}
	kb[tSpace] = false // Space let go, Ctrl still down
	if ev := kb.poll(w); !slices.Equal(ev, []DictEvent{DictUp}) {
		t.Fatalf("release: %v", ev)
	}
	if w.polling() {
		t.Fatal("polled after the release")
	}
}

// The watcher hands events on in order and doesn't block when nobody takes them.
func TestDictWatcherEmit(t *testing.T) {
	d := &dictWatcher{watches: map[string]*dictWatch{"toggle": {k: tCtrlSpace}}, out: make(chan dictOut, 2)}
	d.pressed("toggle")
	if downs := d.pollAll(keyboard{}.pressed); downs != nil {
		t.Errorf("downs: %v", downs)
	}
	for range 5 {
		d.emit("toggle", []DictEvent{DictOther})
	}
	if a, b := <-d.out, <-d.out; a != (dictOut{"toggle", DictDown}) || b != (dictOut{"toggle", DictUp}) {
		t.Errorf("events: %v %v", a, b)
	}
}

// Other keys: only the keyboard's, never the shortcut's own or what no key sends.
func TestDictOthers(t *testing.T) {
	own := tCtrlWin.own
	if dictOthers(keyboard{tCtrl: true, tLWin: true, 0xE8: true, 0xE7: true, 0x01: true}.pressed, own) {
		t.Error("its own keys, the mask key, typed text or a mouse button counted")
	}
	if !dictOthers(keyboard{tCtrl: true, tShift: true}.pressed, own) {
		t.Error("Shift didn't count")
	}
}
