// SPDX-License-Identifier: GPL-3.0-or-later

package rtsp

import (
	"encoding/binary"
	"time"

	"orbit/internal/home/media"
)

// depack turns RTP packets of one H.264 (RFC 6184) or H.265 (RFC 7798) stream into access units: single NAL unit
// packets, aggregation packets (STAP-A, AP) and fragmentation units (FU-A, FU). Pictures are grouped by timestamp
// (the marker bit ends one early). After a lost packet, and at the start, pictures are dropped until a key frame.
type depack struct {
	codec   string
	pt      uint8
	clock   int64
	params  media.Params
	seq     uint16
	haveSeq bool
	waitKey bool
	cur     [][]byte
	curTS   uint32
	haveTS  bool
	fu      []byte
	fuOK    bool
	lastTS  uint32
	ticks   int64
	started bool
	broken  bool // the current picture lost a piece
}

const maxAU = 8 << 20

func newDepack(t Track) *depack {
	return &depack{codec: t.Codec, pt: t.Payload, clock: int64(t.ClockRate), params: t.Params, waitKey: true}
}

// push takes one RTP packet and returns the pictures it completed.
func (d *depack) push(p []byte) []media.AU {
	if len(p) < 12 || p[0]>>6 != 2 {
		return nil
	}
	marker := p[1]&0x80 != 0
	if p[1]&0x7f != d.pt {
		return nil
	}
	seq := binary.BigEndian.Uint16(p[2:])
	ts := binary.BigEndian.Uint32(p[4:])
	hl := 12 + 4*int(p[0]&0x0f)
	if p[0]&0x10 != 0 { // header extension
		if len(p) < hl+4 {
			return nil
		}
		hl += 4 + 4*int(binary.BigEndian.Uint16(p[hl+2:]))
	}
	end := len(p)
	if p[0]&0x20 != 0 && end > 0 { // padding
		end -= int(p[end-1])
	}
	if hl >= end {
		return nil
	}
	payload := p[hl:end]
	var out []media.AU
	if d.haveSeq && seq != d.seq+1 {
		if int16(seq-d.seq) <= 0 {
			return nil // late or repeated
		}
		d.broken, d.fu, d.fuOK = true, nil, false // a gap: the current picture is incomplete
	}
	d.seq, d.haveSeq = seq, true
	if d.haveTS && ts != d.curTS {
		out = d.emit(out)
	}
	d.curTS, d.haveTS = ts, true
	d.payload(payload)
	if marker {
		out = d.emit(out)
		d.haveTS = false
	}
	return out
}

func (d *depack) add(n []byte) {
	if len(n) == 0 || d.size()+len(n) > maxAU {
		return
	}
	d.cur = append(d.cur, n)
}

func (d *depack) size() int {
	n := 0
	for _, x := range d.cur {
		n += len(x)
	}
	return n
}

func (d *depack) payload(p []byte) {
	if d.codec == media.H265 {
		d.payload265(p)
		return
	}
	switch t := p[0] & 0x1f; {
	case t >= 1 && t <= 23:
		d.add(append([]byte(nil), p...))
	case t == 24: // STAP-A
		for b := p[1:]; len(b) >= 2; {
			n := int(binary.BigEndian.Uint16(b))
			if n == 0 || 2+n > len(b) {
				break
			}
			d.add(append([]byte(nil), b[2:2+n]...))
			b = b[2+n:]
		}
	case t == 28: // FU-A
		if len(p) < 2 {
			return
		}
		h := p[1]
		if h&0x80 != 0 {
			d.fu = append([]byte{p[0]&0xe0 | h&0x1f}, p[2:]...)
			d.fuOK = true
		} else if d.fuOK {
			d.fu = append(d.fu, p[2:]...)
		}
		if h&0x40 != 0 && d.fuOK {
			d.add(d.fu)
			d.fu, d.fuOK = nil, false
		}
	}
}

func (d *depack) payload265(p []byte) {
	if len(p) < 3 {
		return
	}
	switch t := (p[0] >> 1) & 0x3f; {
	case t < 48:
		d.add(append([]byte(nil), p...))
	case t == 48: // AP
		for b := p[2:]; len(b) >= 2; {
			n := int(binary.BigEndian.Uint16(b))
			if n == 0 || 2+n > len(b) {
				break
			}
			d.add(append([]byte(nil), b[2:2+n]...))
			b = b[2+n:]
		}
	case t == 49: // FU
		h := p[2]
		if h&0x80 != 0 {
			d.fu = append([]byte{p[0]&0x81 | (h&0x3f)<<1, p[1]}, p[3:]...)
			d.fuOK = true
		} else if d.fuOK {
			d.fu = append(d.fu, p[3:]...)
		}
		if h&0x40 != 0 && d.fuOK {
			d.add(d.fu)
			d.fu, d.fuOK = nil, false
		}
	}
}

// emit finishes the current picture.
func (d *depack) emit(out []media.AU) []media.AU {
	nalus, broken, ts := d.cur, d.broken, d.curTS
	d.cur, d.broken, d.fu, d.fuOK = nil, false, nil, false
	if len(nalus) == 0 {
		return out
	}
	if !d.started {
		d.started, d.lastTS = true, ts
	}
	d.ticks += int64(int32(ts - d.lastTS))
	d.lastTS = ts
	d.params.Learn(nalus)
	key := false
	for _, n := range nalus {
		if media.IsKey(d.codec, n) {
			key = true
			break
		}
	}
	switch {
	case broken:
		d.waitKey = true
		return out
	case d.waitKey && !key:
		return out
	case key && !d.params.Ready():
		return out
	}
	pics := media.Pictures(d.codec, nalus)
	if len(pics) == 0 {
		return out
	}
	d.waitKey = false
	if key {
		pics = append(d.params.List(), pics...)
	}
	return append(out, media.AU{NALUs: pics, Key: key, PTS: time.Duration(d.ticks/d.clock)*time.Second + time.Duration(d.ticks%d.clock)*time.Second/time.Duration(d.clock)})
}
