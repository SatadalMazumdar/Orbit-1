// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// Activity at the pointer (Dictation's "Show at the pointer", PROTOCOL 49.18): a small capsule just below and right of
// the mouse pointer with the island's four dots (islanddots.go's motion): SignHear while a dictation is heard,
// SignWrite while it is being written. It follows the pointer, never takes the mouse or the focus, and shows nowhere
// else; the island stays as it is. Windows draws it (pointer_windows.go); elsewhere PointerSupported is false.

// PointerSupported: this desktop can show activity at the pointer.
var PointerSupported bool

// pointerShow is the desktop's drawer (pointer_windows.go): "" hides.
var pointerShow = func(sign string) {}

// SetPointerSign shows sign (SignHear or SignWrite) at the pointer; "" hides it. Cheap to call often: the same sign
// changes nothing.
func SetPointerSign(sign string) {
	switch sign {
	case "", SignHear, SignWrite:
	default:
		sign = ""
	}
	pointerShow(sign)
}
