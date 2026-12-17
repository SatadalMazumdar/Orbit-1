// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestAccentFromVariant(t *testing.T) {
	v := dbus.MakeVariant([]any{0.207, 0.517, 0.894})
	if c, ok := accentFromVariant(v); !ok || c != 0x3584e4 {
		t.Fatalf("%06x %v", c, ok)
	}
	if c, ok := accentFromVariant(dbus.MakeVariant(dbus.MakeVariant([]any{1.0, 0.0, 0.0}))); !ok || c != 0xff0000 { // Read's extra variant
		t.Fatalf("nested %06x %v", c, ok)
	}
	if _, ok := accentFromVariant(dbus.MakeVariant("blue")); ok {
		t.Fatal("string")
	}
}

func TestBluezPathAddr(t *testing.T) {
	if a := bluezPathAddr("/org/bluez/hci0/dev_aa_BB_0C_DD_EE_FF"); a != "AA:BB:0C:DD:EE:FF" {
		t.Fatal(a)
	}
	if a := bluezPathAddr("/org/bluez/hci0"); a != "" {
		t.Fatal(a)
	}
}

func TestDebounced(t *testing.T) {
	n := make(chan struct{}, 4)
	f := debounced(func() { n <- struct{}{} })
	f()
	f()
	f()
	<-n
	select {
	case <-n:
		t.Fatal("repeat counted")
	default:
	}
}
