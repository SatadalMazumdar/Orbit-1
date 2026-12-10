// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

import (
	"image"
	"time"

	"orbit/internal/sharemouse"
)

// Sharing this PC's own mouse and keyboard needs low-level hooks; macOS (an event tap) and Linux (evdev) don't
// have them in Orbit yet. Receiving another PC's mouse works everywhere (SendInputEvents).

func ShareMouseSupported() bool                              { return false }
func SharePointer() (image.Point, bool, bool)                { return image.Point{}, false, false }
func NewShareRaw() (ShareRaw, error)                         { return nil, ErrUnsupported }
func ShareBlocked() string                                   { return "" }
func SetPointer(image.Point)                                 {}
func ShareHealth() (locked, admin bool, lastInput time.Time) { return false, false, time.Time{} }
func ShareModifiers() (ctrl, alt bool)                       { return false, false }
func ShareCapsLock() bool                                    { return false }

func ShareCapture(*sharemouse.HookFilter, image.Point) (func(), error) { return nil, ErrUnsupported }
