// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"testing"
)

func macDictKey(t *testing.T, id string) DictKey {
	t.Helper()
	for _, k := range macDictKeys {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("no Mac preset %q", id)
	return DictKey{}
}

func (s *macDictState) poll(w *dictWatch) []DictEvent { return w.poll(s.pressed, s.others) }

// Fn alone: its press and release (flags-changed events with key code 0x3F) are a hold; a key typed with it
// (Fn+F5) joins once.
func TestMacDictFn(t *testing.T) {
	var s macDictState
	w := &dictWatch{k: macDictKey(t, "fn")}
	s.event(macEvFlagsChanged, 0, 0) // anything with Fn up arms it
	s.poll(w)
	s.event(macEvFlagsChanged, kvkFn, macFlagFn)
	if ev := s.poll(w); !slices.Equal(ev, []DictEvent{DictDown}) {
		t.Fatalf("press: %v", ev)
	}
	s.event(macEvKeyDown, 0x60, macFlagFn) // F5
	if ev := s.poll(w); !slices.Equal(ev, []DictEvent{DictOther}) {
		t.Fatalf("joined: %v", ev)
	}
	s.event(macEvKeyUp, 0x60, macFlagFn)
	s.event(macEvFlagsChanged, kvkFn, 0)
	if ev := s.poll(w); !slices.Equal(ev, []DictEvent{DictUp}) {
		t.Fatalf("release: %v", ev)
	}
}

// Control+Option: either side of each counts; with Command down too it's not this shortcut (it's
// Control+Option+Command); a release the tap missed is healed by the next event's flags.
func TestMacDictCtrlOpt(t *testing.T) {
	var s macDictState
	w := &dictWatch{k: macDictKey(t, "ctrl+opt")}
	s.event(macEvFlagsChanged, 0, 0)
	s.poll(w)
	s.event(macEvFlagsChanged, kvkRControl, macFlagControl|macDevRCtrl)
	if ev := s.poll(w); ev != nil {
		t.Fatalf("Control alone: %v", ev)
	}
	s.event(macEvFlagsChanged, kvkOption, macFlagControl|macDevRCtrl|macFlagOption|macDevLAlt)
	if ev := s.poll(w); !slices.Equal(ev, []DictEvent{DictDown}) {
		t.Fatalf("press: %v", ev)
	}
	// both let go while the tap was off: a key's event with no modifier flags lets them go
	s.event(macEvKeyDown, 0x00, 0)
	if !s.pressed(0x00) || s.pressed(kvkRControl) || s.pressed(kvkOption) {
		t.Fatalf("state: %v", s.down)
	}
	if ev := s.poll(w); !slices.Equal(ev, []DictEvent{DictUp}) {
		t.Fatalf("release: %v", ev)
	}
	s.event(macEvKeyUp, 0x00, 0)

	s.event(macEvFlagsChanged, kvkCommand, macFlagCommand|macDevLCmd)
	s.event(macEvFlagsChanged, kvkControl, macFlagCommand|macDevLCmd|macFlagControl|macDevLCtrl)
	s.event(macEvFlagsChanged, kvkOption, macFlagCommand|macDevLCmd|macFlagControl|macDevLCtrl|macFlagOption|macDevLAlt)
	if ev := s.poll(w); ev != nil {
		t.Fatalf("with Command: %v", ev)
	}
	if slices.ContainsFunc(macDictKeys, func(k DictKey) bool { return !k.Modifiers() }) {
		t.Fatal("presets")
	}
}

// Caps Lock never counts as held, and a keyboard without left/right bits toggles each modifier.
func TestMacDictState(t *testing.T) {
	var s macDictState
	s.event(macEvFlagsChanged, kvkCapsLock, 0x10000)
	if s.others(nil) {
		t.Fatal("Caps Lock held")
	}
	s.event(macEvFlagsChanged, kvkControl, macFlagControl)
	if !s.pressed(kvkControl) {
		t.Fatal("Control without side bits")
	}
	s.event(macEvFlagsChanged, kvkControl, macFlagControl|macFlagOption) // another Control-ish change: toggles
	s.event(macEvFlagsChanged, kvkControl, 0)
	if s.pressed(kvkControl) {
		t.Fatal("Control still down")
	}
	s.event(macEvKeyDown, 0x80, 0) // out of range: ignored
	s.clear()
	if s.others(nil) {
		t.Fatal("clear")
	}
}
