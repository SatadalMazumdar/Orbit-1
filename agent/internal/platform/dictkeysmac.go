// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "slices"

// Dictation's shortcuts on a Mac, the pure part (dictkeys_darwin.go watches; these run in the tests on any OS).
//
// A Mac's presets are modifier keys alone, so nothing is ever swallowed and no other app's shortcut is taken: the
// keys are read from a listen-only event tap, never changed. Their key codes are macOS's (kVK_*), not Windows'
// virtual keys: DictKey's mods and own hold them, and macDictState says which are down.
//
//   - Fn (🌐) is what Mac dictation apps (Wispr Flow, Superwhisper) use for holding. macOS acts on its own press too
//     unless System Settings → Keyboard → "Press 🌐 key to" is "Do Nothing".
//   - Control+Option is free in macOS (VoiceOver's keys only while VoiceOver is on), suggested for hands-free.
//   - Control+Option+Command for when those are another app's.

// macDictKeys are the Mac's presets (DictKeys on a Mac).
var macDictKeys = []DictKey{
	{ID: "fn", Name: "Fn (🌐)", mods: [][]uint16{{kvkFn}}, own: []uint16{kvkFn}},
	{ID: "ctrl+opt", Name: "Control+Option", mods: [][]uint16{{kvkControl, kvkRControl}, {kvkOption, kvkROption}},
		own: []uint16{kvkControl, kvkRControl, kvkOption, kvkROption}},
	{ID: "ctrl+opt+cmd", Name: "Control+Option+Command",
		mods: [][]uint16{{kvkControl, kvkRControl}, {kvkOption, kvkROption}, {kvkCommand, kvkRCommand}},
		own:  []uint16{kvkControl, kvkRControl, kvkOption, kvkROption, kvkCommand, kvkRCommand}},
}

// MacDictSuggest are the one-click suggestions under a Mac's pickers.
var MacDictSuggest = map[string]string{"hold": "fn", "toggle": "ctrl+opt"}

// macOS key codes (Events.h kVK_*).
const (
	kvkCommand, kvkShift, kvkCapsLock, kvkOption, kvkControl = 0x37, 0x38, 0x39, 0x3A, 0x3B
	kvkRCommand, kvkRShift, kvkROption, kvkRControl, kvkFn   = 0x36, 0x3C, 0x3D, 0x3E, 0x3F
)

// macDictState is which keys are down, as an event tap sees them. Only the tap's thread uses it.
type macDictState struct {
	down [128]bool
}

// event takes one keyboard event (typ macEvKeyDown, macEvKeyUp or macEvFlagsChanged; code its key code; flags its
// CGEventFlags). Every event's flags also let go of the modifiers they say are up: a release the tap missed (it was
// off for a moment, or a secure text field took the keys) can't leave a modifier down.
func (s *macDictState) event(typ int, code uint16, flags uint64) {
	switch {
	case code >= uint16(len(s.down)) || code == kvkCapsLock: // Caps Lock toggles: never held
	case typ == macEvFlagsChanged:
		if _, ok := macModifierBits[code]; ok {
			s.down[code] = macModifierDown(code, flags, s.down[code])
		}
	case typ == macEvKeyDown:
		s.down[code] = true
	case typ == macEvKeyUp:
		s.down[code] = false
	}
	for c, b := range macModifierBits {
		if flags&b.any == 0 {
			s.down[c] = false
		}
	}
}

// pressed: key code vk is down.
func (s *macDictState) pressed(vk uint16) bool { return vk < uint16(len(s.down)) && s.down[vk] }

// others: a key that isn't in own is down.
func (s *macDictState) others(own []uint16) bool {
	for c, d := range s.down {
		if d && !slices.Contains(own, uint16(c)) {
			return true
		}
	}
	return false
}

// clear forgets every key (the tap starts, or was off and missed events).
func (s *macDictState) clear() { s.down = [128]bool{} }
