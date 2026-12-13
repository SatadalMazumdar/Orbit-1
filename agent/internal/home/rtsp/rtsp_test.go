// SPDX-License-Identifier: GPL-3.0-or-later

package rtsp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"orbit/internal/home/media"
	"orbit/internal/home/onvif"
)

const sdp = "v=0\r\no=- 0 0 IN IP4 127.0.0.1\r\ns=cam\r\na=control:*\r\n" +
	"m=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=fmtp:96 packetization-mode=1;sprop-parameter-sets=J2QAM60AzoCgL/lmoCAgPgAAAwACAAADAFA=,KO48sA==\r\na=control:trackID=0\r\n" +
	"m=audio 0 RTP/AVP 8\r\na=rtpmap:8 PCMA/8000\r\na=control:trackID=1\r\n"

func TestParseSDP(t *testing.T) {
	d, err := ParseSDP(sdp)
	if err != nil || len(d.Media) != 2 || d.Control != "*" {
		t.Fatalf("%+v %v", d, err)
	}
	tr, ok := d.VideoTrack()
	if !ok || tr.Codec != media.H264 || tr.Payload != 96 || tr.Control != "trackID=0" || !tr.Params.Ready() {
		t.Fatalf("track %+v", tr)
	}
	if inf, err := media.ParseSPS(media.H264, tr.Params.SPS); err != nil || inf.Width != 640 {
		t.Errorf("sps %+v %v", inf, err)
	}
}

func rtp(seq uint16, ts uint32, marker bool, payload []byte) []byte {
	b := make([]byte, 12, 12+len(payload))
	b[0] = 0x80
	b[1] = 96
	if marker {
		b[1] |= 0x80
	}
	binary.BigEndian.PutUint16(b[2:], seq)
	binary.BigEndian.PutUint32(b[4:], ts)
	return append(b, payload...)
}

func TestDepack264(t *testing.T) {
	d, _ := ParseSDP(sdp)
	tr, _ := d.VideoTrack()
	dp := newDepack(tr)
	idr := append([]byte{0x65}, bytes.Repeat([]byte{7}, 3000)...)
	var got []media.AU
	// a P-frame before any key frame is dropped
	got = append(got, dp.push(rtp(1, 0, true, []byte{0x41, 1}))...)
	// an IDR in three FU-A pieces
	got = append(got, dp.push(rtp(2, 3600, false, append([]byte{0x7c, 0x85}, idr[1:1000]...)))...)
	got = append(got, dp.push(rtp(3, 3600, false, append([]byte{0x7c, 0x05}, idr[1000:2000]...)))...)
	got = append(got, dp.push(rtp(4, 3600, true, append([]byte{0x7c, 0x45}, idr[2000:]...)))...)
	// a STAP-A with two slices of one picture
	got = append(got, dp.push(rtp(5, 7200, true, []byte{0x18, 0, 2, 0x41, 2, 0, 2, 0x41, 3}))...)
	if len(got) != 2 || !got[0].Key || len(got[0].NALUs) != 3 || !bytes.Equal(got[0].NALUs[2], idr) {
		t.Fatalf("got %d %+v", len(got), got)
	}
	if got[1].Key || len(got[1].NALUs) != 2 || got[1].PTS-got[0].PTS != 40*time.Millisecond {
		t.Fatalf("second %+v", got[1])
	}
	// a lost packet: pictures are skipped until the next key frame
	got = dp.push(rtp(7, 10800, true, []byte{0x41, 4}))
	got = append(got, dp.push(rtp(8, 14400, true, []byte{0x41, 5}))...)
	if len(got) != 0 {
		t.Fatalf("after loss %+v", got)
	}
	got = dp.push(rtp(9, 18000, true, []byte{0x65, 6}))
	if len(got) != 1 || !got[0].Key {
		t.Fatalf("key after loss %+v", got)
	}
}

func TestDepack265(t *testing.T) {
	tr := Track{Codec: media.H265, Payload: 96, ClockRate: 90000, Params: media.Params{Codec: media.H265}}
	dp := newDepack(tr)
	vps, sps, pps := []byte{0x40, 1, 1}, []byte{0x42, 1, 2}, []byte{0x44, 1, 3}
	ap := []byte{0x60, 1} // AP
	for _, n := range [][]byte{vps, sps, pps} {
		ap = append(ap, 0, byte(len(n)))
		ap = append(ap, n...)
	}
	got := dp.push(rtp(1, 0, false, ap))
	// IDR_N_LP (20) in two FU pieces
	got = append(got, dp.push(rtp(2, 0, false, []byte{0x62, 1, 0x80 | 20, 9, 9}))...)
	got = append(got, dp.push(rtp(3, 0, true, []byte{0x62, 1, 0x40 | 20, 8}))...)
	if len(got) != 1 || !got[0].Key || len(got[0].NALUs) != 4 || !bytes.Equal(got[0].NALUs[3], []byte{0x28, 1, 9, 9, 8}) {
		t.Fatalf("got %+v", got)
	}
}

// fakeServer is an RTSP camera asking for Digest auth, then sending a few RTP packets interleaved.
func fakeServer(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			parts := strings.Fields(line)
			hdr := map[string]string{}
			for {
				l, _ := r.ReadString('\n')
				l = strings.TrimSpace(l)
				if l == "" {
					break
				}
				k, v, _ := strings.Cut(l, ":")
				hdr[strings.ToLower(k)] = strings.TrimSpace(v)
			}
			method, uri, cseq := parts[0], parts[1], hdr["cseq"]
			want := onvif.ParseChallenge(hdr["authorization"])
			ok := want["response"] != "" && want["username"] == "admin"
			if ok { // check the digest
				exp := onvif.ParseChallenge(onvif.DigestAuth(`Digest realm="cam", nonce="n1"`, "admin", "pw", method, uri))
				ok = exp["response"] == want["response"]
			}
			if !ok {
				fmt.Fprintf(c, "RTSP/1.0 401 Unauthorized\r\nCSeq: %s\r\nWWW-Authenticate: Basic realm=\"cam\"\r\nWWW-Authenticate: Digest realm=\"cam\", nonce=\"n1\"\r\n\r\n", cseq)
				continue
			}
			switch method {
			case "DESCRIBE":
				fmt.Fprintf(c, "RTSP/1.0 200 OK\r\nCSeq: %s\r\nContent-Base: rtsp://10.1.2.3/live/\r\nContent-Length: %d\r\n\r\n%s", cseq, len(sdp), sdp)
			case "SETUP":
				if !strings.HasPrefix(uri, "rtsp://"+ln.Addr().String()+"/live/trackID=0") {
					fmt.Fprintf(c, "RTSP/1.0 404 Not Found\r\nCSeq: %s\r\n\r\n", cseq)
					continue
				}
				fmt.Fprintf(c, "RTSP/1.0 200 OK\r\nCSeq: %s\r\nTransport: RTP/AVP/TCP;unicast;interleaved=0-1\r\nSession: abc;timeout=60\r\n\r\n", cseq)
			case "PLAY":
				fmt.Fprintf(c, "RTSP/1.0 200 OK\r\nCSeq: %s\r\nSession: abc\r\n\r\n", cseq)
				for i, p := range [][]byte{rtp(1, 0, true, []byte{0x65, 1}), rtp(2, 3600, true, []byte{0x41, 2}), rtp(3, 7200, true, []byte{0x41, 3})} {
					c.Write(append([]byte{'$', 0, 0, byte(len(p))}, p...))
					if i == 0 {
						c.Write([]byte{'$', 1, 0, 2, 9, 9}) // RTCP
					}
				}
				time.Sleep(100 * time.Millisecond)
				return
			case "TEARDOWN", "OPTIONS":
				fmt.Fprintf(c, "RTSP/1.0 200 OK\r\nCSeq: %s\r\n\r\n", cseq)
			}
		}
	}()
	return ln.Addr().String()
}

func TestDialFake(t *testing.T) {
	addr := fakeServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := Dial(ctx, "rtsp://"+addr+"/live", "admin", "pw")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var aus []media.AU
	err = s.Read(func(a media.AU) { aus = append(aus, a) })
	if len(aus) != 3 || !aus[0].Key || err == nil {
		t.Fatalf("aus %d err %v", len(aus), err)
	}
	if strings.Contains(err.Error(), "pw") {
		t.Error("password in an error")
	}
	if _, err := Dial(ctx, "rtsp://"+fakeServer(t)+"/live", "admin", "nope"); err != ErrAuth {
		t.Errorf("wrong password: %v", err)
	}
}
