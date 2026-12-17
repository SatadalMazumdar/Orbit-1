// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
	"time"
)

func TestGsettingsBool(t *testing.T) {
	for in, want := range map[string][2]bool{"true\n": {true, true}, "false": {false, true}, "": {false, false}, "'x'": {false, false}} {
		v, ok := gsettingsBool(in)
		if v != want[0] || ok != want[1] {
			t.Errorf("%q: %v %v", in, v, ok)
		}
	}
}

func TestKDEDNDUntil(t *testing.T) {
	rc := "[General]\nUntil=1\n\n[DoNotDisturb]\nUntil=2026,12,17,18,30,5\n"
	got, ok := kdeDNDUntil(rc)
	if !ok || !got.Equal(time.Date(2026, 12, 17, 18, 30, 5, 0, time.Local)) {
		t.Fatalf("%v %v", got, ok)
	}
	if got, ok := kdeDNDUntil("[DoNotDisturb]\nUntil=2027-01-02T03:04:05\n"); !ok || got.Year() != 2027 || got.Second() != 5 {
		t.Fatalf("iso: %v %v", got, ok)
	}
	for _, rc := range []string{"", "[General]\nUntil=2026,1,1\n", "[DoNotDisturb]\nUntil=\n", "[DoNotDisturb]\nUntil=x,y,z\n"} {
		if _, ok := kdeDNDUntil(rc); ok {
			t.Errorf("%q: want none", rc)
		}
	}
}

func TestPortalAccent(t *testing.T) {
	if c, ok := portalAccent(1, 0.5, 0); !ok || c != 0xff8000 {
		t.Fatalf("%06x %v", c, ok)
	}
	if c, ok := portalAccent(0.207, 0.517, 0.894); !ok || c != 0x3584e4 { // GNOME blue
		t.Fatalf("%06x %v", c, ok)
	}
	if _, ok := portalAccent(-1, -1, -1); ok {
		t.Fatal("unset accent")
	}
	if _, ok := portalAccent(0, 2, 0); ok {
		t.Fatal("out of range")
	}
}

func TestURIList(t *testing.T) {
	in := "# comment\r\nfile:///home/me/a%20b.txt\r\nfile://localhost/tmp/c\r\nhttps://x.test/y\r\nfile://other/z\r\n"
	want := []string{"/home/me/a b.txt", "/tmp/c"}
	if got := parseURIList(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if got := parseURIList("copy\nfile:///a\nfile:///b"); !reflect.DeepEqual(got, []string{"/a", "/b"}) {
		t.Fatalf("gnome: %q", got)
	}
	out := uriList([]string{"/home/me/a b#1.txt", "relative", "/tmp/ü"})
	if out != "file:///home/me/a%20b%231.txt\r\nfile:///tmp/%C3%BC\r\n" {
		t.Fatalf("%q", out)
	}
	if got := parseURIList(out); !reflect.DeepEqual(got, []string{"/home/me/a b#1.txt", "/tmp/ü"}) {
		t.Fatalf("round trip %q", got)
	}
}

func TestShortcutTrigger(t *testing.T) {
	for in, want := range map[string]string{"alt+space": "ALT+space", "ctrl+alt+space": "CTRL+ALT+space",
		"super+shift+k": "LOGO+SHIFT+k", "ctrl+shift+space": "CTRL+SHIFT+space"} {
		if got := shortcutTrigger(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestX11KeyRequests(t *testing.T) {
	if got := xwGrabKey(0x4a1, xkCtrl|xkMod1, 65); !bytes.Equal(got, []byte{33, 1, 4, 0, 0xa1, 4, 0, 0, 0x0c, 0, 65, 1, 1, 0, 0, 0}) {
		t.Errorf("GrabKey %v", got)
	}
	if got := xwUngrabKey(0x4a1, xkMod1, 65); !bytes.Equal(got, []byte{34, 65, 3, 0, 0xa1, 4, 0, 0, 8, 0, 0, 0}) {
		t.Errorf("UngrabKey %v", got)
	}
	if got := xwGetKeyboardMapping(8, 248); !bytes.Equal(got, []byte{101, 0, 2, 0, 8, 248, 0, 0}) {
		t.Errorf("GetKeyboardMapping %v", got)
	}
	// keycodes 8..10, two keysyms each: 8 = a/A, 9 = space, 10 = k/K
	r := make([]byte, 32)
	r[0], r[1] = 1, 2
	for _, s := range []uint32{'a', 'A', xkSpace, 0, xkK, 'K'} {
		r = binary.LittleEndian.AppendUint32(r, s)
	}
	if c := xwKeycodeFor(r, 8, xkSpace); c != 9 {
		t.Errorf("space %d", c)
	}
	if c := xwKeycodeFor(r, 8, xkK); c != 10 {
		t.Errorf("k %d", c)
	}
	if c := xwKeycodeFor(r, 8, 0xffff); c != 0 {
		t.Errorf("none %d", c)
	}
}

func TestSetupKeycodes(t *testing.T) {
	b := setupOK(0x4a1)
	b[8+26], b[8+27] = 8, 255
	st, err := xwSetupReplyFull(bytes.NewReader(b))
	if err != nil || st.root != 0x4a1 || st.minKey != 8 || st.maxKey != 255 {
		t.Fatalf("%+v %v", st, err)
	}
}
