// SPDX-License-Identifier: GPL-3.0-or-later

package media

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

// Parameter sets of a CP Plus Wi-Fi camera's two streams (no secrets in them).
var (
	sps264, _ = hex.DecodeString("27640033ad00ce80a02ff966a020203e00000300020000030050")
	pps264, _ = hex.DecodeString("28ee3cb0")
	vps265, _ = hex.DecodeString("40010c01ffff214000000300900000030000030096250240")
	sps265, _ = hex.DecodeString("420101214000000300900000030000030096a0012020051167aee44a1735010101040000030004000003005020")
	pps265, _ = hex.DecodeString("4401c0f7c0e6d9")
)

func TestParseSPS(t *testing.T) {
	inf, err := ParseSPS(H264, sps264)
	if err != nil || inf.Width != 640 || inf.Height != 360 || inf.Codec != "avc1.640033" {
		t.Errorf("h264 %+v %v", inf, err)
	}
	inf, err = ParseSPS(H265, sps265)
	if err != nil || inf.Width != 2304 || inf.Height != 1296 || inf.Codec != "hvc1.1.2.H150.90" || inf.BitDepth != 8 || inf.ChromaFormat != 1 {
		t.Errorf("h265 %+v %v", inf, err)
	}
	if _, err := ParseSPS(H264, []byte{0x67, 1}); err == nil {
		t.Error("short SPS parsed")
	}
}

func TestAnnexB(t *testing.T) {
	n := [][]byte{{0x67, 1, 2}, {0x68, 3}, {0x65, 0, 0, 5}}
	b := AnnexB(n)
	got := SplitAnnexB(b)
	if len(got) != 3 || !bytes.Equal(got[2], n[2]) || !bytes.Equal(got[0], n[0]) {
		t.Errorf("split %x", got)
	}
	a := AVCC(n)
	if binary.BigEndian.Uint32(a) != 3 || len(a) != 4*3+9 {
		t.Errorf("avcc %x", a)
	}
}

func TestParams(t *testing.T) {
	p := Params{Codec: H265}
	if !p.Learn([][]byte{vps265, sps265, pps265, {0x26, 1}}) || !p.Ready() || p.Learn([][]byte{sps265}) {
		t.Errorf("learn %+v", p)
	}
	if !IsKey(H265, []byte{0x26, 1}) || IsKey(H265, []byte{0x02, 1}) || !IsKey(H264, []byte{0x65}) || !IsParam(H264, []byte{0x09}) {
		t.Error("types")
	}
}

// boxTypes lists the top-level boxes of an MP4.
func boxTypes(b []byte) []string {
	var out []string
	for len(b) >= 8 {
		n := int(binary.BigEndian.Uint32(b))
		if n < 8 || n > len(b) {
			return append(out, "bad")
		}
		out = append(out, string(b[4:8]))
		b = b[n:]
	}
	return out
}

func TestWriter(t *testing.T) {
	for _, tc := range []struct {
		p   Params
		pic []byte
		key []byte
	}{
		{Params{Codec: H264, SPS: sps264, PPS: pps264}, []byte{0x41, 9, 9}, []byte{0x65, 8, 8}},
		{Params{Codec: H265, VPS: vps265, SPS: sps265, PPS: pps265}, []byte{0x02, 1, 9}, []byte{0x26, 1, 8}},
	} {
		var buf bytes.Buffer
		w, err := NewWriter(&buf, tc.p)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 75 { // 3 s at 25 fps, a key frame every second
			nal := tc.pic
			if i%25 == 0 {
				nal = tc.key
			}
			au := AU{NALUs: append(tc.p.List(), nal), PTS: time.Duration(i) * 40 * time.Millisecond, Key: i%25 == 0}
			if err := w.Write(au); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		types := boxTypes(buf.Bytes())
		want := []string{"ftyp", "moov", "moof", "mdat", "moof", "mdat", "moof", "mdat"}
		if len(types) != len(want) {
			t.Fatalf("%s boxes %v", tc.p.Codec, types)
		}
		for i := range want {
			if types[i] != want[i] {
				t.Fatalf("%s boxes %v", tc.p.Codec, types)
			}
		}
		if d := w.Duration(); d != 3*time.Second {
			t.Errorf("%s duration %v", tc.p.Codec, d)
		}
		if !bytes.Contains(buf.Bytes(), []byte("avcC")) && !bytes.Contains(buf.Bytes(), []byte("hvcC")) {
			t.Error("no decoder configuration")
		}
	}
	if _, err := NewWriter(&bytes.Buffer{}, Params{Codec: H264}); err == nil {
		t.Error("writer without parameter sets")
	}
}
