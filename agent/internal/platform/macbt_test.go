// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"bytes"
	"testing"
)

func TestSDPUUID128(t *testing.T) {
	b, err := sdpUUID128("4f726269-742d-4254-2d48-545450763031")
	if err != nil || !bytes.Equal(b, []byte("Orbit-BT-HTTPv01")) {
		t.Errorf("%q %v", b, err)
	}
	if _, err := sdpUUID128("1101"); err == nil {
		t.Error("a 16-bit UUID is no service UUID")
	}
}

func TestBTColon(t *testing.T) {
	for in, want := range map[string]string{
		"ac-12-34-56-78-9a": "AC:12:34:56:78:9A",
		"AC:12:34:56:78:9A": "AC:12:34:56:78:9A",
		"00-00-00-00-00-00": "",
		"ac-12-34":          "",
		"":                  "",
	} {
		if got := btColon(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestBTPhoneClass(t *testing.T) {
	if !btPhoneClass(0x5A020C) || btPhoneClass(0x240404) || btPhoneClass(0x3A010C) {
		t.Error("smartphone 0x5A020C is a phone; headphones 0x240404 and a laptop 0x3A010C are not")
	}
}

func TestBTInbox(t *testing.T) {
	b := newBTInbox(4)
	if !b.push([]byte{1, 2}) || !b.push([]byte{3}) || b.push([]byte{4, 5}) {
		t.Fatal("holds 4 bytes, no more")
	}
	if p := b.pop(); !bytes.Equal(p, []byte{1, 2, 3}) {
		t.Fatalf("%v", p)
	}
	done := make(chan []byte)
	go func() { done <- b.pop() }()
	b.push([]byte{9})
	if p := <-done; !bytes.Equal(p, []byte{9}) {
		t.Fatalf("a waiting pop gets the next push: %v", p)
	}
	b.push([]byte{7})
	b.close()
	if p := b.pop(); !bytes.Equal(p, []byte{7}) || b.pop() != nil || b.push([]byte{1}) {
		t.Error("closed: what is left, then nil; no more pushes")
	}
}
