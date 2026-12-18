// SPDX-License-Identifier: GPL-3.0-or-later

package rtsp

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"

	"orbit/internal/home/media"
)

// SDP is the part of a session description used here.
type SDP struct {
	Control string // session-level a=control
	Media   []SDPMedia
}

// SDPMedia is one m= section.
type SDPMedia struct {
	Kind      string // video | audio | …
	Payload   uint8
	Encoding  string // H264, H265, PCMA, …
	ClockRate int
	Control   string
	Fmtp      map[string]string
}

// ParseSDP reads a session description.
func ParseSDP(s string) (SDP, error) {
	var out SDP
	var cur *SDPMedia
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if len(line) < 2 || line[1] != '=' {
			continue
		}
		k, v := line[0], line[2:]
		switch {
		case k == 'm':
			f := strings.Fields(v)
			if len(f) < 4 {
				cur = nil
				continue
			}
			pt, _ := strconv.ParseUint(f[3], 10, 8)
			out.Media = append(out.Media, SDPMedia{Kind: f[0], Payload: uint8(pt), Fmtp: map[string]string{}})
			cur = &out.Media[len(out.Media)-1]
		case k == 'a' && strings.HasPrefix(v, "control:"):
			if cur == nil {
				out.Control = strings.TrimSpace(v[8:])
			} else {
				cur.Control = strings.TrimSpace(v[8:])
			}
		case k == 'a' && strings.HasPrefix(v, "rtpmap:") && cur != nil:
			pt, rest, _ := strings.Cut(v[7:], " ")
			if n, err := strconv.ParseUint(pt, 10, 8); err != nil || uint8(n) != cur.Payload {
				continue
			}
			enc, rate, _ := strings.Cut(strings.TrimSpace(rest), "/")
			cur.Encoding = strings.ToUpper(enc)
			r, _ := strconv.Atoi(strings.Split(rate, "/")[0])
			cur.ClockRate = r
		case k == 'a' && strings.HasPrefix(v, "fmtp:") && cur != nil:
			_, rest, _ := strings.Cut(v[5:], " ")
			for _, kv := range strings.Split(rest, ";") {
				kk, vv, ok := strings.Cut(strings.TrimSpace(kv), "=")
				if ok {
					cur.Fmtp[strings.ToLower(strings.TrimSpace(kk))] = strings.TrimSpace(vv)
				}
			}
		}
	}
	if len(out.Media) == 0 {
		return out, errors.New("the camera's stream description lists no media")
	}
	return out, nil
}

// VideoTrack is the first H.264 or H.265 video, with the parameter sets from its fmtp.
func (d SDP) VideoTrack() (Track, bool) {
	for _, m := range d.Media {
		if m.Kind != "video" {
			continue
		}
		codec := ""
		switch m.Encoding {
		case "H264":
			codec = media.H264
		case "H265", "HEVC":
			codec = media.H265
		default:
			continue
		}
		t := Track{Codec: codec, Payload: m.Payload, ClockRate: m.ClockRate, Control: m.Control, Params: media.Params{Codec: codec}}
		if t.ClockRate == 0 {
			t.ClockRate = 90000
		}
		dec := func(v string) []byte {
			b, err := base64.StdEncoding.DecodeString(v)
			if err != nil {
				b, _ = base64.RawStdEncoding.DecodeString(v)
			}
			return b
		}
		var ns [][]byte
		if codec == media.H264 {
			for _, p := range strings.Split(m.Fmtp["sprop-parameter-sets"], ",") {
				if b := dec(p); len(b) > 0 {
					ns = append(ns, b)
				}
			}
		} else {
			for _, k := range []string{"sprop-vps", "sprop-sps", "sprop-pps"} {
				for _, p := range strings.Split(m.Fmtp[k], ",") {
					if b := dec(p); len(b) > 0 {
						ns = append(ns, b)
					}
				}
			}
		}
		t.Params.Learn(ns)
		return t, true
	}
	return Track{}, false
}
