// SPDX-License-Identifier: GPL-3.0-or-later

// Package media holds what Home's camera code needs to know about H.264 and H.265 video without decoding it: access
// units, parameter sets (sizes, profile and level, the codec string WebCodecs wants), Annex B framing and a
// fragmented MP4 writer for recordings (mp4.go). Nothing is transcoded.
package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"time"
)

// Codecs.
const (
	H264 = "H264"
	H265 = "H265"
)

// AU is one access unit (a picture): its NAL units without start codes, its presentation time from the stream's
// start, and whether it can be decoded alone (an IDR / IRAP picture, with its parameter sets in front).
type AU struct {
	NALUs [][]byte
	PTS   time.Duration
	Key   bool
}

// Size of an AU's NAL units.
func (a AU) Size() int {
	n := 0
	for _, x := range a.NALUs {
		n += len(x)
	}
	return n
}

// Params are a stream's parameter sets (VPS only for H.265).
type Params struct {
	Codec         string
	VPS, SPS, PPS []byte
}

// Ready reports whether the parameter sets a decoder needs are known.
func (p Params) Ready() bool {
	if p.Codec == H265 {
		return p.VPS != nil && p.SPS != nil && p.PPS != nil
	}
	return p.SPS != nil && p.PPS != nil
}

// NALType is a NAL unit's type in codec.
func NALType(codec string, nalu []byte) int {
	if len(nalu) == 0 {
		return -1
	}
	if codec == H265 {
		return int(nalu[0]>>1) & 0x3f
	}
	return int(nalu[0] & 0x1f)
}

// NAL unit types used here.
const (
	h264IDR = 5
	h264SPS = 7
	h264PPS = 8
	h264AUD = 9
	h265VPS = 32
	h265SPS = 33
	h265PPS = 34
	h265AUD = 35
)

// IsKey reports whether a NAL unit starts a picture that decodes alone.
func IsKey(codec string, nalu []byte) bool {
	t := NALType(codec, nalu)
	if codec == H265 {
		return t >= 16 && t <= 21
	}
	return t == h264IDR
}

// IsParam reports whether a NAL unit is a parameter set (or an access unit delimiter, which is dropped too).
func IsParam(codec string, nalu []byte) bool {
	t := NALType(codec, nalu)
	if codec == H265 {
		return t == h265VPS || t == h265SPS || t == h265PPS || t == h265AUD
	}
	return t == h264SPS || t == h264PPS || t == h264AUD
}

// Learn updates p from the parameter sets among nalus; it reports whether one changed.
func (p *Params) Learn(nalus [][]byte) bool {
	changed := false
	set := func(dst *[]byte, n []byte) {
		if !bytes.Equal(*dst, n) {
			*dst = bytes.Clone(n)
			changed = true
		}
	}
	for _, n := range nalus {
		switch t := NALType(p.Codec, n); {
		case p.Codec == H265 && t == h265VPS:
			set(&p.VPS, n)
		case p.Codec == H265 && t == h265SPS:
			set(&p.SPS, n)
		case p.Codec == H265 && t == h265PPS:
			set(&p.PPS, n)
		case p.Codec != H265 && t == h264SPS:
			set(&p.SPS, n)
		case p.Codec != H265 && t == h264PPS:
			set(&p.PPS, n)
		}
	}
	return changed
}

// List is the parameter sets in decoding order.
func (p Params) List() [][]byte {
	if p.Codec == H265 {
		return [][]byte{p.VPS, p.SPS, p.PPS}
	}
	return [][]byte{p.SPS, p.PPS}
}

// Pictures is an AU's NAL units without parameter sets and delimiters.
func Pictures(codec string, nalus [][]byte) [][]byte {
	out := make([][]byte, 0, len(nalus))
	for _, n := range nalus {
		if len(n) > 0 && !IsParam(codec, n) {
			out = append(out, n)
		}
	}
	return out
}

// AnnexB joins NAL units with 4-byte start codes.
func AnnexB(nalus [][]byte) []byte {
	n := 0
	for _, x := range nalus {
		n += 4 + len(x)
	}
	out := make([]byte, 0, n)
	for _, x := range nalus {
		out = append(out, 0, 0, 0, 1)
		out = append(out, x...)
	}
	return out
}

// AVCC joins NAL units each with a 4-byte big-endian length (MP4 samples).
func AVCC(nalus [][]byte) []byte {
	n := 0
	for _, x := range nalus {
		n += 4 + len(x)
	}
	out := make([]byte, 0, n)
	for _, x := range nalus {
		out = binary.BigEndian.AppendUint32(out, uint32(len(x)))
		out = append(out, x...)
	}
	return out
}

// SplitAnnexB splits an Annex B byte stream into NAL units.
func SplitAnnexB(b []byte) [][]byte {
	var out [][]byte
	start := -1
	for i := 0; i+2 < len(b); {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			if start >= 0 {
				end := i
				for end > start && b[end-1] == 0 {
					end--
				}
				out = append(out, b[start:end])
			}
			i += 3
			start = i
			continue
		}
		i++
	}
	if start >= 0 && start < len(b) {
		out = append(out, b[start:])
	}
	return out
}

// Info is what a sequence parameter set says.
type Info struct {
	Width, Height int
	Codec         string // the WebCodecs / RFC 6381 codec string: avc1.64001f, hvc1.1.6.L120.B0
	Profile       int
	Level         int
	ChromaFormat  int
	BitDepth      int
	// H.265 general profile_tier_level, kept for the hvcC box.
	PTL []byte // 12 bytes
}

// ParseSPS reads an H.264 or H.265 SPS.
func ParseSPS(codec string, sps []byte) (Info, error) {
	if codec == H265 {
		return parseSPS265(sps)
	}
	return parseSPS264(sps)
}

func parseSPS264(sps []byte) (Info, error) {
	if len(sps) < 4 {
		return Info{}, fmt.Errorf("short SPS")
	}
	inf := Info{Profile: int(sps[1]), Level: int(sps[3]), ChromaFormat: 1, BitDepth: 8,
		Codec: fmt.Sprintf("avc1.%02x%02x%02x", sps[1], sps[2], sps[3])}
	r := newBits(unescape(sps[1:]))
	r.skip(24)
	r.ue() // sps id
	switch inf.Profile {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		inf.ChromaFormat = r.ue()
		if inf.ChromaFormat == 3 {
			r.skip(1)
		}
		inf.BitDepth = r.ue() + 8
		r.ue()
		r.skip(1)
		if r.bit() == 1 { // scaling matrices
			n := 8
			if inf.ChromaFormat == 3 {
				n = 12
			}
			for i := 0; i < n; i++ {
				if r.bit() == 1 {
					size := 16
					if i >= 6 {
						size = 64
					}
					last, next := 8, 8
					for j := 0; j < size; j++ {
						if next != 0 {
							next = (last + r.se() + 256) % 256
						}
						if next != 0 {
							last = next
						}
					}
				}
			}
		}
	}
	r.ue() // log2_max_frame_num_minus4
	switch r.ue() {
	case 0:
		r.ue()
	case 1:
		r.skip(1)
		r.se()
		r.se()
		n := r.ue()
		for i := 0; i < n && i < 256; i++ {
			r.se()
		}
	}
	r.ue()    // max_num_ref_frames
	r.skip(1) // gaps
	wmb := r.ue() + 1
	hmu := r.ue() + 1
	frameMbsOnly := r.bit()
	if frameMbsOnly == 0 {
		r.skip(1)
	}
	r.skip(1) // direct_8x8
	w, h := wmb*16, (2-frameMbsOnly)*hmu*16
	if r.bit() == 1 { // cropping
		l, ri, t, b := r.ue(), r.ue(), r.ue(), r.ue()
		cx, cy := 2, 2*(2-frameMbsOnly)
		if inf.ChromaFormat == 3 {
			cx, cy = 1, 2-frameMbsOnly
		}
		w -= cx * (l + ri)
		h -= cy * (t + b)
	}
	if r.err || w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return Info{}, fmt.Errorf("the SPS can't be read")
	}
	inf.Width, inf.Height = w, h
	return inf, nil
}

func parseSPS265(sps []byte) (Info, error) {
	if len(sps) < 16 {
		return Info{}, fmt.Errorf("short SPS")
	}
	raw := unescape(sps[2:])
	r := newBits(raw)
	r.skip(4) // vps id
	maxSub := r.u(3)
	r.skip(1)
	if len(raw) < 13 {
		return Info{}, fmt.Errorf("short SPS")
	}
	inf := Info{ChromaFormat: 1, BitDepth: 8, PTL: bytes.Clone(raw[1:13])}
	ptl := inf.PTL
	space, tier, profile := ptl[0]>>6, (ptl[0]>>5)&1, ptl[0]&0x1f
	compat := binary.BigEndian.Uint32(ptl[1:5])
	inf.Profile, inf.Level = int(profile), int(ptl[11])
	r.skip(96)
	subProf, subLvl := make([]bool, maxSub), make([]bool, maxSub)
	for i := 0; i < maxSub; i++ {
		subProf[i] = r.bit() == 1
		subLvl[i] = r.bit() == 1
	}
	if maxSub > 0 {
		for i := maxSub; i < 8; i++ {
			r.skip(2)
		}
	}
	for i := 0; i < maxSub; i++ {
		if subProf[i] {
			r.skip(88)
		}
		if subLvl[i] {
			r.skip(8)
		}
	}
	r.ue() // sps id
	inf.ChromaFormat = r.ue()
	if inf.ChromaFormat == 3 {
		r.skip(1)
	}
	w, h := r.ue(), r.ue()
	if r.bit() == 1 {
		l, ri, t, b := r.ue(), r.ue(), r.ue(), r.ue()
		cx, cy := 2, 2
		switch inf.ChromaFormat {
		case 0, 3:
			cx, cy = 1, 1
		case 2:
			cy = 1
		}
		w -= cx * (l + ri)
		h -= cy * (t + b)
	}
	inf.BitDepth = r.ue() + 8
	if r.err || w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return Info{}, fmt.Errorf("the SPS can't be read")
	}
	inf.Width, inf.Height = w, h
	// hvc1.<space letter><profile>.<compat flags reversed, hex>.<L|H><level>.<constraint bytes, trailing zeros dropped>
	rev := uint32(0)
	for i := 0; i < 32; i++ {
		rev |= ((compat >> i) & 1) << (31 - i)
	}
	sp := ""
	if space > 0 {
		sp = string(rune('A' + space - 1))
	}
	t := "L"
	if tier == 1 {
		t = "H"
	}
	cons := ptl[5:11]
	end := len(cons)
	for end > 0 && cons[end-1] == 0 {
		end--
	}
	s := fmt.Sprintf("hvc1.%s%d.%X.%s%d", sp, profile, rev, t, inf.Level)
	for i := 0; i < end; i++ {
		s += fmt.Sprintf(".%X", cons[i])
	}
	inf.Codec = s
	return inf, nil
}

// unescape takes the emulation prevention bytes (00 00 03) out.
func unescape(b []byte) []byte {
	out := make([]byte, 0, len(b))
	zeros := 0
	for _, c := range b {
		if zeros >= 2 && c == 3 {
			zeros = 0
			continue
		}
		if c == 0 {
			zeros++
		} else {
			zeros = 0
		}
		out = append(out, c)
	}
	return out
}

// bits reads a bit string; reading past its end sets err and returns zeros.
type bits struct {
	b   []byte
	pos int
	err bool
}

func newBits(b []byte) *bits { return &bits{b: b} }

func (r *bits) bit() int {
	if r.pos >= len(r.b)*8 {
		r.err = true
		return 0
	}
	v := int(r.b[r.pos/8]>>(7-r.pos%8)) & 1
	r.pos++
	return v
}

func (r *bits) u(n int) int {
	v := 0
	for i := 0; i < n; i++ {
		v = v<<1 | r.bit()
	}
	return v
}

func (r *bits) skip(n int) { r.pos += n }

func (r *bits) ue() int {
	z := 0
	for r.bit() == 0 {
		z++
		if z > 31 || r.err {
			r.err = true
			return 0
		}
	}
	return (1 << z) - 1 + r.u(z)
}

func (r *bits) se() int {
	v := r.ue()
	if v&1 == 1 {
		return (v + 1) / 2
	}
	return -v / 2
}
