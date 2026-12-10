// SPDX-License-Identifier: GPL-3.0-or-later

package adb

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPointerArgs(t *testing.T) {
	got, err := PointerWakeArgs("100.1.2.3:4000", "dev.orbit")
	if err != nil || !slices.Equal(got, []string{"-s", "100.1.2.3:4000", "shell", "am", "broadcast", "--include-stopped-packages", "-n", "dev.orbit/dev.orbit.app.pointer.PointerWake"}) {
		t.Errorf("wake: %q %v", got, err)
	}
	got, err = OverlayArgs("R58M123ABCD", "dev.orbit")
	if err != nil || !slices.Equal(got, []string{"-s", "R58M123ABCD", "shell", "appops", "set", "dev.orbit", "SYSTEM_ALERT_WINDOW", "allow"}) {
		t.Errorf("overlay: %q %v", got, err)
	}
	got, err = ForwardPointerArgs("100.1.2.3:4000")
	if err != nil || !slices.Equal(got, []string{"-s", "100.1.2.3:4000", "forward", "tcp:0", "localabstract:dev.orbit.pointer"}) {
		t.Errorf("forward: %q %v", got, err)
	}
	got, err = ForwardRemoveArgs("100.1.2.3:4000", 41234)
	if err != nil || !slices.Equal(got, []string{"-s", "100.1.2.3:4000", "forward", "--remove", "tcp:41234"}) {
		t.Errorf("remove: %q %v", got, err)
	}
	// nothing malformed reaches an argument
	for _, pkg := range []string{"", "dev", "dev.orbit;reboot", "dev.orbit x", "dev.orbit/x", "-n"} {
		if _, err := PointerWakeArgs("100.1.2.3:4000", pkg); err == nil {
			t.Errorf("wake package %q accepted", pkg)
		}
		if _, err := OverlayArgs("100.1.2.3:4000", pkg); err == nil {
			t.Errorf("overlay package %q accepted", pkg)
		}
	}
	for _, serial := range []string{"", "-s", "x;reboot", "1.2.3.4:5555 x", "$(id):1"} {
		if _, err := PointerWakeArgs(serial, "dev.orbit"); err == nil {
			t.Errorf("serial %q accepted", serial)
		}
		if _, err := ForwardPointerArgs(serial); err == nil {
			t.Errorf("forward serial %q accepted", serial)
		}
		if _, err := ForwardRemoveArgs(serial, 5000); err == nil {
			t.Errorf("remove serial %q accepted", serial)
		}
	}
	for _, port := range []int{0, -1, 65536} {
		if _, err := ForwardRemoveArgs("100.1.2.3:4000", port); err == nil {
			t.Errorf("port %d accepted", port)
		}
	}
	for out, want := range map[string]int{"41234\n": 41234, "* daemon started successfully\n5001\n": 5001, "error: no devices\n": 0, "0\n": 0, "99999\n": 0} {
		if got := ParseForwardPort(out); got != want {
			t.Errorf("ParseForwardPort(%q) = %d", out, got)
		}
	}
}

// TestHelperPointerADB is a fake adb for the pointer commands (this test binary, run as a helper process).
func TestHelperPointerADB(t *testing.T) {
	if os.Getenv("ORBIT_FAKE_POINTER_ADB") != "1" {
		t.Skip("helper")
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	if log := os.Getenv("ORBIT_FAKE_LOG"); log != "" {
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		fmt.Fprintln(f, strings.Join(args, " "))
		f.Close()
	}
	switch strings.Join(args, " ") {
	case "-s 100.64.0.5:41237 shell am broadcast --include-stopped-packages -n dev.orbit/dev.orbit.app.pointer.PointerWake":
		fmt.Print("Broadcasting: Intent { flg=0x10 cmp=dev.orbit/.app.pointer.PointerWake }\nBroadcast completed: result=0\n")
	case "-s 100.64.0.6:41237 shell am broadcast --include-stopped-packages -n dev.orbit/dev.orbit.app.pointer.PointerWake":
		fmt.Print("Broadcasting: Intent\nError: Activity class does not exist.\n")
	case "-s 100.64.0.5:41237 shell appops set dev.orbit SYSTEM_ALERT_WINDOW allow":
	case "-s 100.64.0.5:41237 forward tcp:0 localabstract:dev.orbit.pointer":
		fmt.Print("41234\n")
	case "-s 100.64.0.6:41237 forward tcp:0 localabstract:dev.orbit.pointer":
		fmt.Fprint(os.Stderr, "error: device '100.64.0.6:41237' not found\n")
		os.Exit(1)
	case "-s 100.64.0.5:41237 forward --remove tcp:41234":
	default:
		fmt.Fprintln(os.Stderr, "error: unknown command")
		os.Exit(1)
	}
	os.Exit(0)
}

func TestPointerClient(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	ex := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestHelperPointerADB$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "ORBIT_FAKE_POINTER_ADB=1", "ORBIT_FAKE_LOG="+log)
		return cmd
	}
	c := Client{Path: "/fake/adb", Exec: ex}
	ctx := context.Background()
	if err := c.WakePointer(ctx, "100.64.0.5:41237", Package); err != nil {
		t.Errorf("wake: %v", err)
	}
	if err := c.WakePointer(ctx, "100.64.0.6:41237", Package); err == nil {
		t.Error("wake: an old app's error was taken as success")
	}
	if err := c.AllowOverlay(ctx, "100.64.0.5:41237", Package); err != nil {
		t.Errorf("overlay: %v", err)
	}
	if p, err := c.ForwardPointer(ctx, "100.64.0.5:41237"); err != nil || p != 41234 {
		t.Errorf("forward: %d %v", p, err)
	}
	if _, err := c.ForwardPointer(ctx, "100.64.0.6:41237"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("forward, no device: %v", err)
	}
	if err := c.RemoveForward(ctx, "100.64.0.5:41237", 41234); err != nil {
		t.Errorf("remove: %v", err)
	}
	if err := c.RemoveForward(ctx, "100.64.0.5:41237", 0); err == nil {
		t.Error("port 0 accepted")
	}
	b, _ := os.ReadFile(log)
	want := "-s 100.64.0.5:41237 shell am broadcast --include-stopped-packages -n dev.orbit/dev.orbit.app.pointer.PointerWake\n" +
		"-s 100.64.0.6:41237 shell am broadcast --include-stopped-packages -n dev.orbit/dev.orbit.app.pointer.PointerWake\n" +
		"-s 100.64.0.5:41237 shell appops set dev.orbit SYSTEM_ALERT_WINDOW allow\n" +
		"-s 100.64.0.5:41237 forward tcp:0 localabstract:dev.orbit.pointer\n" +
		"-s 100.64.0.6:41237 forward tcp:0 localabstract:dev.orbit.pointer\n" +
		"-s 100.64.0.5:41237 forward --remove tcp:41234\n"
	if string(b) != want {
		t.Errorf("adb ran:\n%s\nwant\n%s", b, want)
	}
}
