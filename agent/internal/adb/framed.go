// SPDX-License-Identifier: GPL-3.0-or-later

package adb

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Orbit's capture, framed (PROTOCOL 24, v4.9.2): `… Capture <kbps> <w> <h> framed …` writes FramedMagic, then
// packets of a 16-byte header (type, a zero byte, the picture's capture → write delay on the phone in ms (u16), the
// payload's length and a time in µs, big-endian) and the
// payload. Pictures come whole with the time the phone captured them, so the PC needs no guessing where one ends and
// can see how far behind the link is. An older app ignores `framed` and writes a bare Annex B stream instead.

// FramedMagic starts a framed capture stream.
const FramedMagic = "ORBV1\n"

// Packet types.
const (
	PktConfig = 1 // SPS + PPS, Annex B
	PktFrame  = 2 // one access unit, Annex B
	PktKey    = 3 // one access unit with an IDR picture
	PktInfo   = 4 // JSON: the capture's encoder, size, bitrate, delays, once a second
)

const maxPacket = 16 << 20

// Packet is one packet of a framed stream. TimeUs is the phone's CLOCK_MONOTONIC: when the picture was captured
// (frames), when the packet was made (info).
type Packet struct {
	Type    byte
	DelayMs int // capture → written on the phone: the encoder plus any wait behind earlier pictures (0 for others)
	TimeUs  int64
	Data    []byte
}

// ErrNotFramed: the stream doesn't start with FramedMagic (an older app's bare stream, or an error message).
var ErrNotFramed = errors.New("not a framed capture stream")

// IsFramed peeks at the stream's start: true (and the magic consumed) for a framed stream. It blocks until enough
// bytes came or the stream ended.
func IsFramed(r *bufio.Reader) bool {
	b, err := r.Peek(len(FramedMagic))
	if err != nil || string(b) != FramedMagic {
		return false
	}
	r.Discard(len(b))
	return true
}

// ReadPacket reads the next packet.
func ReadPacket(r io.Reader) (Packet, error) {
	var h [16]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return Packet{}, err
	}
	n := binary.BigEndian.Uint32(h[4:8])
	if h[0] < PktConfig || h[0] > PktInfo || h[1] != 0 || n > maxPacket {
		return Packet{}, fmt.Errorf("bad capture packet (type %d, %d bytes)", h[0], n)
	}
	p := Packet{Type: h[0], DelayMs: int(binary.BigEndian.Uint16(h[2:4])), TimeUs: int64(binary.BigEndian.Uint64(h[8:16])), Data: make([]byte, n)}
	if _, err := io.ReadFull(r, p.Data); err != nil {
		return Packet{}, err
	}
	return p, nil
}

// NALs returns the NAL units of an Annex B buffer (start codes and trailing zeros removed).
func NALs(b []byte) [][]byte {
	var out [][]byte
	i := bytes.Index(b, startCode3)
	for i >= 0 {
		b = b[i+3:]
		j := bytes.Index(b, startCode3)
		end := len(b)
		if j >= 0 {
			end = j
		}
		if n := bytes.TrimRight(b[:end], "\x00"); len(n) > 0 {
			out = append(out, n)
		}
		i = j
	}
	return out
}

// Framer turns a framed stream's config and picture packets into access units like the Splitter's: the SPS (made
// low delay) and PPS in front of each key frame, the SPS in force on each.
type Framer struct {
	sps, pps []byte
}

// Config takes a config packet; false when it holds no SPS.
func (f *Framer) Config(data []byte) bool {
	var sps, pps []byte
	for _, n := range NALs(data) {
		switch n[0] & 0x1f {
		case 7:
			sps = LowDelaySPS(bytes.Clone(n))
		case 8:
			pps = bytes.Clone(n)
		}
	}
	if sps == nil {
		return false
	}
	f.sps, f.pps = sps, pps
	return true
}

// AU makes the access unit of a picture packet. The packet's own type says whether it's a key frame (the encoder's
// flag); an IDR slice in it counts too.
func (f *Framer) AU(p Packet) AU {
	nals := NALs(p.Data)
	key := p.Type == PktKey
	n := 0
	var body [][]byte
	for _, x := range nals {
		switch x[0] & 0x1f {
		case 5:
			key = true
		case 7, 8, 9: // the config's SPS / PPS go in front; delimiters aren't needed
			continue
		}
		body = append(body, x)
		n += 4 + len(x)
	}
	var lead [][]byte
	if key {
		for _, x := range [][]byte{f.sps, f.pps} {
			if x != nil {
				lead = append(lead, x)
				n += 4 + len(x)
			}
		}
	}
	out := make([]byte, 0, n)
	for _, x := range append(lead, body...) {
		out = append(append(out, 0, 0, 0, 1), x...)
	}
	return AU{Data: out, Key: key, SPS: f.sps}
}
