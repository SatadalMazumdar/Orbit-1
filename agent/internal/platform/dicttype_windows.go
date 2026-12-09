// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetClassNameW = user32.NewProc("GetClassNameW")

// TypeText types text into the window that has the keyboard now, as typed characters (SendInput with
// KEYEVENTF_UNICODE, as the remote screen's text: sendInputs), a line break as Enter. It refuses what Windows would
// drop or what must not get it: nothing in front, the island (ErrTypeIsland), the lock screen or a UAC prompt (not
// the normal desktop: ErrInputBlocked), a window run as administrator when Orbit isn't (ErrTypeAdmin), and fails when
// SendInput takes fewer events than it was given (ErrInputBlocked). The caller makes sure no modifier key is down.
func TypeText(text string) error {
	if text == "" {
		return nil
	}
	fg := windows.GetForegroundWindow()
	if fg == 0 {
		return fmt.Errorf("no window in front: %w", ErrInputBlocked)
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(fg, &pid); err != nil {
		return fmt.Errorf("the window in front: %w", ErrInputBlocked)
	}
	if pid == uint32(os.Getpid()) && windowClass(uintptr(fg)) == mediaClass {
		return ErrTypeIsland
	}
	if !normalDesktop() {
		return fmt.Errorf("the lock screen or a Windows prompt is in front: %w", ErrInputBlocked)
	}
	if pid != uint32(os.Getpid()) && procElevated(pid) && !windows.GetCurrentProcessToken().IsElevated() {
		return ErrTypeAdmin
	}
	return sendInputs(Monitor{}, []InputEvent{{Kind: "text", Text: text}})
}

// windowClass is a window's class name.
func windowClass(hwnd uintptr) string {
	var buf [64]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n])
}

// normalDesktop: the desktop taking input is the user's ("Default"), not the lock screen's or a UAC prompt's
// ("Winlogon"), which Orbit can't even open.
func normalDesktop() bool {
	in, _, _ := procOpenInputDesktop.Call(0, 0, desktopReadObjects)
	if in == 0 {
		return false
	}
	defer procCloseDesktop.Call(in)
	return strings.EqualFold(deskName(in), "Default")
}

// procElevated reports whether process pid runs as administrator (true when Orbit may not even look: such a process is
// beyond what Orbit's input reaches either).
func procElevated(pid uint32) bool {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(p)
	var tok windows.Token
	if err := windows.OpenProcessToken(p, windows.TOKEN_QUERY, &tok); err != nil {
		return true
	}
	defer tok.Close()
	return tok.IsElevated()
}
