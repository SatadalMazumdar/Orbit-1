// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// "Shared mouse and keyboard" (PROTOCOL 51): the operating system's part of sharing this PC's own mouse and
// keyboard with the owner's other devices. Windows only (sharemouse_windows.go); elsewhere ShareMouseSupported is
// false and the rest do nothing (sharemouse_other.go). All decisions are in internal/sharemouse; these are thin.
//
//	ShareMouseSupported() bool
//	SharePointer() (p image.Point, buttons, ok bool)      // where the pointer is, a mouse button is held
//	NewShareRaw() (ShareRaw, error)                       // raw mouse movement, only while armed (no hook)
//	ShareBlocked() string                                 // why the mouse may not leave now ("" = it may)
//	ShareCapture(f *sharemouse.HookFilter, park image.Point) (stop func(), err error)
//	SetPointer(p image.Point)
//	ShareHealth() (locked, admin bool, lastInput time.Time)
//	ShareModifiers() (ctrl, alt bool)                     // held now (read before the hooks go in)
//	ShareCapsLock() bool                                  // Caps Lock is on here
//	ShareHow() string                                     // ShareHowEdge, or ShareHowKeys (no edge crossing here)
//	ShareNeeds() []ShareNeed                              // what the person must allow first (empty = ready)
//	ShareFix(id string) error                             // opens the system page for one ShareNeed
//	ShareJumps(onSide func(side string)) (stop func(), err error) // ShareHowKeys only: the jump keys

// ShareRaw reads the real mouse's raw movement (counts, before Windows' pointer speed) without a hook: a message-only
// window gets WM_INPUT only while armed. The edge watcher arms it while the pointer is near a stretch that leads to
// a device, to tell a pointer pushed against the edge from one resting there.
type ShareRaw interface {
	Arm(on bool)
	Take() (dx, dy int, ok bool) // movement since the last Take; ok false = not armed or not delivering
	Close()
}

// Reasons ShareBlocked gives.
const (
	BlockedLocked = "locked"
	BlockedGame   = "game"
	BlockedAdmin  = "admin"
)

// How the mouse leaves this PC (SHAREX-CONTRACT 2).
const (
	ShareHowEdge = "edge" // pushed against a screen side
	ShareHowKeys = "keys" // a key press (Ctrl+Alt+arrow), where the system doesn't let Orbit see the pointer at an edge
)

// ShareNeed is one thing the person must allow before this PC can share its mouse (SHAREX-CONTRACT 2).
type ShareNeed struct {
	ID      string `json:"id"`                // stable, e.g. "mac-accessibility"
	Text    string `json:"text"`              // one or two sentences a person understands
	Action  string `json:"action,omitempty"`  // "open": ShareFix(ID) opens the system page; "copy": Command is to be run
	Command string `json:"command,omitempty"` // for "copy": the exact command line
}
