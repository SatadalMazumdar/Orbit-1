// SPDX-License-Identifier: GPL-3.0-or-later

package adb

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
)

func packet(typ byte, us int64, b []byte) []byte {
	h := make([]byte, 16)
	h[0] = typ
	binary.BigEndian.PutUint32(h[4:8], uint32(len(b)))
	binary.BigEndian.PutUint64(h[8:], uint64(us))
	return append(h, b...)
}

func TestFramedRead(t *testing.T) {
	var s bytes.Buffer
	s.WriteString(FramedMagic)
	f := packet(PktFrame, 123456789, []byte{0, 0, 0, 1, 0x41, 1})
	f[2], f[3] = 1, 44 // 300 ms from capture to written
	s.Write(f)
	s.Write(packet(PktInfo, 5, []byte(`{"enc":"x"}`)))
	br := bufio.NewReader(&s)
	if !IsFramed(br) {
		t.Fatal("not framed")
	}
	p, err := ReadPacket(br)
	if err != nil || p.Type != PktFrame || p.DelayMs != 300 || p.TimeUs != 123456789 || !bytes.Equal(p.Data, []byte{0, 0, 0, 1, 0x41, 1}) {
		t.Fatalf("packet %+v %v", p, err)
	}
	if p, err = ReadPacket(br); err != nil || p.Type != PktInfo || string(p.Data) != `{"enc":"x"}` {
		t.Fatalf("info %+v %v", p, err)
	}
	if _, err = ReadPacket(br); err != io.EOF {
		t.Errorf("end: %v", err)
	}
	// a bare stream (an older app) and error text aren't framed, and nothing of them is consumed
	for _, in := range []string{"\x00\x00\x00\x01\x67", "Exception in thread main", ""} {
		br := bufio.NewReader(strings.NewReader(in))
		if IsFramed(br) {
			t.Errorf("%q framed", in)
		}
		if rest, _ := io.ReadAll(br); string(rest) != in {
			t.Errorf("%q consumed: %q", in, rest)
		}
	}
	// what a crash writes after the packets isn't a packet
	for _, bad := range [][]byte{[]byte("capture stopped: IllegalStateException\n"), packet(9, 0, nil), append(packet(PktFrame, 0, nil)[:4], 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0)} {
		if _, err := ReadPacket(bytes.NewReader(bad)); err == nil {
			t.Errorf("% x read as a packet", bad)
		}
	}
}

func TestFramer(t *testing.T) {
	sps := []byte{0x67, 0x42, 0xc0, 0x28, 0xda, 0x01, 0x68, 0x06, 0x50}
	pps := []byte{0x68, 0xce, 0x38, 0x80}
	var f Framer
	if f.Config([]byte{0, 0, 0, 1, 0x68, 0xce}) {
		t.Error("a config without an SPS taken")
	}
	if !f.Config(append(append([]byte{0, 0, 0, 1}, sps...), append([]byte{0, 0, 0, 1}, pps...)...)) {
		t.Fatal("config refused")
	}
	key := f.AU(Packet{Type: PktKey, Data: []byte{0, 0, 0, 1, 0x65, 0x88, 0, 0, 1, 0x65, 0x08}})
	want := []byte{0, 0, 0, 1}
	want = append(append(want, sps...), 0, 0, 0, 1)
	want = append(append(want, pps...), 0, 0, 0, 1, 0x65, 0x88, 0, 0, 0, 1, 0x65, 0x08)
	if !key.Key || !bytes.Equal(key.Data, want) || !bytes.Equal(key.SPS, sps) {
		t.Errorf("key AU %+v\nwant % x", key, want)
	}
	p := f.AU(Packet{Type: PktFrame, Data: []byte{0, 0, 0, 1, 0x09, 0xf0, 0, 0, 0, 1, 0x41, 0x9a}})
	if p.Key || !bytes.Equal(p.Data, []byte{0, 0, 0, 1, 0x41, 0x9a}) {
		t.Errorf("P AU %+v", p)
	}
	if !f.AU(Packet{Type: PktFrame, Data: []byte{0, 0, 1, 0x65, 0x88}}).Key {
		t.Error("an IDR slice not taken as a key frame")
	}
}

func TestNALs(t *testing.T) {
	got := NALs([]byte{0, 0, 0, 1, 0x67, 1, 0, 0, 1, 0x68, 2, 0, 0, 0, 0, 1, 0x65, 3})
	if len(got) != 3 || !bytes.Equal(got[0], []byte{0x67, 1}) || !bytes.Equal(got[1], []byte{0x68, 2}) || !bytes.Equal(got[2], []byte{0x65, 3}) {
		t.Errorf("%x", got)
	}
	if NALs([]byte{1, 2, 3}) != nil {
		t.Error("NALs without a start code")
	}
}
