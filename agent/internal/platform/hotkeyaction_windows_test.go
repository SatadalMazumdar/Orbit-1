// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"errors"
	"os"
	"testing"
	"time"
	"unsafe"
)

// The meeting shortcuts (PROTOCOL 49.10) on the real hotkey thread: each preset registers next to the launcher's
// (or is taken by another app), replacing one with another and turning it off work, unknown ids and actions are
// refused. With ORBIT_PROBE=1 a typed combination (SendInput) also reaches onPress: Windows hands a registered
// combination to Orbit only, so the app in front gets nothing.
func TestActionHotkeys(t *testing.T) {
	defer SetActionHotkey(HotkeyMeeting, "", nil)
	defer SetActionHotkey(HotkeyRecord, "", nil)
	for _, a := range []string{HotkeyMeeting, HotkeyRecord} {
		if len(ActionKeys[a]) == 0 {
			t.Fatalf("no presets for %s", a)
		}
		for _, k := range ActionKeys[a] {
			for _, l := range LauncherKeys {
				if l.mods == k.mods && l.code == k.code {
					t.Fatalf("%s clashes with the launcher's %s", k.Name, l.Name)
				}
			}
			name, err := SetActionHotkey(a, k.ID, func() {})
			t.Logf("%s %s: %q %v", a, k.ID, name, err)
			if err == nil && name != k.Name || err != nil && !errors.Is(err, ErrHotkeyTaken) {
				t.Fatalf("SetActionHotkey(%s, %s) = %q, %v", a, k.ID, name, err)
			}
		}
		if _, err := SetActionHotkey(a, "", nil); err != nil {
			t.Fatalf("off: %v", err)
		}
	}
	if _, err := SetActionHotkey(HotkeyMeeting, "ctrl+alt+shift+r", func() {}); err == nil {
		t.Fatal("the record preset registered for the meeting")
	}
	if _, err := SetActionHotkey("answer", "", nil); err == nil {
		t.Fatal("an unknown action")
	}

	if os.Getenv("ORBIT_PROBE") != "1" {
		return
	}
	k := ActionKeys[HotkeyRecord][0]
	pressed := make(chan struct{}, 1)
	if _, err := SetActionHotkey(HotkeyRecord, k.ID, func() { pressed <- struct{}{} }); err != nil {
		t.Skipf("%s: %v", k.Name, err)
	}
	const inputKeyboard, keyUp = 1, 0x2
	vks := []uint16{0x11, 0x12, 0x10, uint16(k.code)} // Ctrl, Alt, Shift, R
	var in []input
	for _, vk := range vks {
		in = append(in, input{Type: inputKeyboard, Ki: keybdInput{Vk: vk}})
	}
	for i := len(vks) - 1; i >= 0; i-- {
		in = append(in, input{Type: inputKeyboard, Ki: keybdInput{Vk: vks[i], Flags: keyUp}})
	}
	if n, _, e := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0])); n != uintptr(len(in)) {
		t.Skipf("SendInput: %v", e)
	}
	select {
	case <-pressed:
		t.Logf("%s reached onPress", k.Name)
	case <-time.After(3 * time.Second):
		t.Fatalf("%s didn't reach onPress", k.Name)
	}
	SetActionHotkey(HotkeyRecord, "", nil)
}
