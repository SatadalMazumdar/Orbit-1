// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// X11 requests of the quick launcher's global hotkey on an X11 session (hotkey_linux.go), pure so every build tests
// the wire format: GrabKey (33), UngrabKey (34), GetInputFocus (43, a round trip that flushes errors of the grabs)
// and GetKeyboardMapping (101, keysym → keycode).

// X11 modifier masks for grabs.
const (
	xkShift = 0x0001
	xkLock  = 0x0002
	xkCtrl  = 0x0004
	xkMod1  = 0x0008 // Alt
	xkMod2  = 0x0010 // Num Lock on almost every keymap
	xkMod4  = 0x0040 // Super

	xkSpace = 0x0020 // XK_space
	xkK     = 0x006b // XK_k

	xErrBadAccess = 10 // another client grabbed the key
)

// xkLockVariants are the lock modifiers a grab must also cover, or the hotkey stops working with Caps / Num Lock on.
var xkLockVariants = []uint16{0, xkLock, xkMod2, xkLock | xkMod2}

func xwGrabKey(win uint32, mods uint16, key byte) []byte {
	b := make([]byte, 16)
	b[0], b[1] = 33, 1 // owner-events
	le.PutUint16(b[2:], 4)
	le.PutUint32(b[4:], win)
	le.PutUint16(b[8:], mods)
	b[10] = key
	b[11], b[12] = 1, 1 // pointer and keyboard GrabModeAsync
	return b
}

func xwUngrabKey(win uint32, mods uint16, key byte) []byte {
	b := make([]byte, 12)
	b[0], b[1] = 34, key
	le.PutUint16(b[2:], 3)
	le.PutUint32(b[4:], win)
	le.PutUint16(b[8:], mods)
	return b
}

func xwGetInputFocus() []byte { return []byte{43, 0, 1, 0} }

func xwGetKeyboardMapping(first, count byte) []byte {
	b := make([]byte, 8)
	b[0] = 101
	le.PutUint16(b[2:], 2)
	b[4], b[5] = first, count
	return b
}

// xwKeycodeFor finds the keycode whose first two keysyms (unshifted, shifted) include sym in a GetKeyboardMapping
// reply for keycodes from first on; 0 when none has it.
func xwKeycodeFor(reply []byte, first byte, sym uint32) byte {
	if len(reply) < 32 || reply[0] != 1 {
		return 0
	}
	per := int(reply[1])
	if per == 0 {
		return 0
	}
	syms := reply[32:]
	n := len(syms) / 4 / per
	for i := 0; i < n; i++ {
		for j := 0; j < per && j < 2; j++ {
			if le.Uint32(syms[(i*per+j)*4:]) == sym {
				return first + byte(i)
			}
		}
	}
	return 0
}
