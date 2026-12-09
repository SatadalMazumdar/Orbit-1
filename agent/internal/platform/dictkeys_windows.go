// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"log"
	"slices"
	"time"
	"unsafe"
)

// Dictation's shortcuts on Windows (dictkeys.go). The presets are none of Orbit's other shortcuts (the quick
// launcher's Alt+Space, Ctrl+Alt+Space, Win+Shift+K and Ctrl+Shift+Space, the flyout's Win+Alt+O, the meeting and
// Ask Claude shortcuts): Ctrl+Win and Ctrl+Space are what Wispr Flow users know; Ctrl+Shift+Win is there for when
// those are another app's.
var DictKeys = []DictKey{
	{ID: "ctrl+win", Name: "Ctrl+Win", mods: [][]uint16{{vkControl}, {vkLWin, vkRWin}},
		own: []uint16{vkControl, vkLControl, vkRControl, vkLWin, vkRWin}},
	{ID: "ctrl+space", Name: "Ctrl+Space", mods: [][]uint16{{vkControl}}, key: vkSpace, hk: modCtrl,
		own: []uint16{vkControl, vkLControl, vkRControl, vkSpace}},
	{ID: "ctrl+shift+win", Name: "Ctrl+Shift+Win", mods: [][]uint16{{vkControl}, {vkShift}, {vkLWin, vkRWin}},
		own: []uint16{vkControl, vkLControl, vkRControl, vkShift, vkLShift, vkRShift, vkLWin, vkRWin}},
}

const (
	vkShift, vkControl, vkMenu = 0x10, 0x11, 0x12
	vkLWin, vkRWin             = 0x5B, 0x5C
	vkLShift, vkRShift         = 0xA0, 0xA1
	vkLControl, vkRControl     = 0xA2, 0xA3
	vkLMenu, vkRMenu           = 0xA4, 0xA5
	vkMask                     = 0xE8 // unassigned: sent while a Win shortcut is down so letting go of Win opens no Start menu
	dictPoll                   = 20 * time.Millisecond
)

// dictHotkeyIDs are the roles' RegisterHotKey ids on the hotkey thread (hotkey_windows.go: 1 to 9 are taken).
var dictHotkeyIDs = map[string]uintptr{"hold": 10, "toggle": 11}

// keyDown reads a key's physical state now.
func keyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

// ModifiersDown reports whether Shift, Ctrl, Alt or a Win key is physically down: letters typed then would be
// shortcuts in the app in front.
func ModifiersDown() bool {
	for _, vk := range []uint16{vkShift, vkControl, vkMenu, vkLWin, vkRWin} {
		if keyDown(vk) {
			return true
		}
	}
	return false
}

// WatchDictKeys watches the shortcuts keys names (role → a DictKeys id; "" or an unknown id: none) and tells on
// about each press, release and key joining, on one goroutine, in order. errs has the roles whose shortcut couldn't
// be set up (ErrHotkeyTaken: another app has it). stop ends it all; on isn't called after stop returns.
func WatchDictKeys(keys map[string]string, on func(role string, ev DictEvent)) (stop func(), errs map[string]error) {
	d := &dictWatcher{watches: map[string]*dictWatch{}, out: make(chan dictOut, 64), poke: make(chan struct{}, 1)}
	errs = map[string]error{}
	var registered []uintptr
	for role, id := range keys {
		k, ok := DictKeyByID(id)
		if !ok {
			continue
		}
		if !k.Modifiers() {
			hid, ok := dictHotkeyIDs[role]
			if !ok {
				errs[role] = fmt.Errorf("unknown dictation shortcut role %q", role)
				continue
			}
			hotkey.req.Lock()
			err := hotkeyCtl(hotkeyReq{id: hid, on: true, mods: k.hk, code: uint32(k.key)}, func() {
				d.pressed(role)
				d.wake()
			})
			hotkey.req.Unlock()
			if err != nil {
				errs[role] = err
				continue
			}
			registered = append(registered, hid)
		}
		d.watches[role] = &dictWatch{k: k}
	}
	quit, done := make(chan struct{}), make(chan struct{})
	go func() { // hands the events on, in order
		defer close(done)
		for {
			select {
			case <-quit:
				return
			case o := <-d.out:
				on(o.role, o.ev)
			}
		}
	}()
	go d.loop(quit)
	return func() {
		for _, hid := range registered {
			hotkey.req.Lock()
			if err := hotkeyCtl(hotkeyReq{id: hid}, nil); err != nil {
				log.Printf("dictation: unregister shortcut: %v", err)
			}
			hotkey.req.Unlock()
		}
		close(quit)
		<-done
	}, errs
}

// loop reads the keys every dictPoll while a watch needs it, else waits for a press.
func (d *dictWatcher) loop(quit chan struct{}) {
	t := time.NewTimer(dictPoll)
	defer t.Stop()
	for {
		if d.polling() {
			t.Reset(dictPoll)
			select {
			case <-quit:
				return
			case <-t.C:
			}
			for _, role := range d.pollAll(keyDown) {
				if k := d.watches[role].k; k.Modifiers() && slices.Contains(k.own, vkLWin) { // watches never change
					maskWin()
				}
			}
			continue
		}
		select {
		case <-quit:
			return
		case <-d.poke:
		}
	}
}

// wake starts the polling after a press.
func (d *dictWatcher) wake() {
	select {
	case d.poke <- struct{}{}:
	default:
	}
}

// maskWin sends the unassigned key 0xE8 down and up: Windows then takes Win as used with another key and opens no
// Start menu when it's let go. No app acts on 0xE8.
func maskWin() {
	in := [2]input{
		{Type: 1, Ki: keybdInput{Vk: vkMask}},
		{Type: 1, Ki: keybdInput{Vk: vkMask, Flags: 0x2}},
	}
	procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
}
