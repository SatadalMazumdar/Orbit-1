// SPDX-License-Identifier: GPL-3.0-or-later

package tuya

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash/crc32"
	"net"
	"strings"
	"testing"
	"time"
)

const (
	testKey = "0123456789abcdef" // forge:allow-secret (made-up test key)
	testID  = "bf0123456789abcdefgh"
)

func TestECBRoundTripAndVector(t *testing.T) {
	// FIPS-197 C.1 (AES-128): key 000102…0f, plaintext 00112233…ff → 69c4e0d86a7b0430d8cdb78070b4c55a; our first block
	key, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	pt, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	enc := ECBEncrypt(key, pt)
	if len(enc) != 32 || hex.EncodeToString(enc[:16]) != "69c4e0d86a7b0430d8cdb78070b4c55a" {
		t.Fatalf("enc %x", enc)
	}
	if dec, err := ECBDecrypt(key, enc); err != nil || !bytes.Equal(dec, pt) {
		t.Fatalf("dec %x %v", dec, err)
	}
	for _, n := range []int{0, 1, 15, 16, 17, 100} {
		p := bytes.Repeat([]byte{'x'}, n)
		if d, err := ECBDecrypt([]byte(testKey), ECBEncrypt([]byte(testKey), p)); err != nil || !bytes.Equal(d, p) {
			t.Errorf("round trip %d: %v", n, err)
		}
	}
	if _, err := ECBDecrypt([]byte("fedcba9876543210"), ECBEncrypt([]byte(testKey), []byte(`{"dps":{}}`))); err == nil {
		t.Error("wrong key decrypted with good padding")
	}
}

func TestFrameCRC(t *testing.T) {
	f := Frame{Seq: 1, Cmd: CmdDPQuery, Payload: []byte("abc")}
	b := f.EncodeCRC()
	// 000055AA | 00000001 | 0000000A | 0000000B (3 + 4 + 4) | "abc" | crc | 0000AA55
	want := "000055aa000000010000000a0000000b616263"
	if !strings.HasPrefix(hex.EncodeToString(b), want) || len(b) != 16+3+8 {
		t.Fatalf("frame %x", b)
	}
	if got := binary.BigEndian.Uint32(b[19:]); got != crc32.ChecksumIEEE(b[:19]) {
		t.Errorf("crc %08x", got)
	}
	if !bytes.HasSuffix(b, []byte{0, 0, 0xAA, 0x55}) {
		t.Error("suffix")
	}
	// junk before, half a frame, then the rest
	in := append([]byte{1, 2, 3}, b...)
	if _, n, err := Decode(in[:10], nil); n != 0 || err != nil {
		t.Errorf("partial: %d %v", n, err)
	}
	g, n, err := Decode(in, nil)
	if err != nil || n != len(in) || g.Seq != 1 || g.Cmd != CmdDPQuery || string(g.Payload) != "abc" || g.RetCode != nil {
		t.Fatalf("decode %+v %d %v", g, n, err)
	}
	b[17] ^= 1
	if _, _, err := Decode(b, nil); err == nil {
		t.Error("bad CRC accepted")
	}
	// a device frame with a return code
	rc := uint32(0)
	d := Frame{Seq: 7, Cmd: CmdDPQuery, RetCode: &rc, Payload: []byte(`{"dps":{}}`)}.EncodeCRC()
	if g, _, err := Decode(d, nil); err != nil || g.RetCode == nil || string(g.Payload) != `{"dps":{}}` {
		t.Errorf("retcode %+v %v", g, err)
	}
}

func TestFrameHMAC(t *testing.T) {
	key := []byte(testKey)
	b := Frame{Seq: 2, Cmd: CmdDPQueryNew, Payload: []byte("hello")}.EncodeHMAC(key)
	if len(b) != 16+5+32+4 || binary.BigEndian.Uint32(b[12:]) != 5+32+4 {
		t.Fatalf("len %d %x", len(b), b[12:16])
	}
	if !bytes.Equal(b[21:53], hmacSHA256(key, b[:21])) {
		t.Error("hmac")
	}
	if g, n, err := Decode(b, key); err != nil || n != len(b) || string(g.Payload) != "hello" {
		t.Errorf("decode %+v %v", g, err)
	}
	if _, _, err := Decode(b, []byte("fedcba9876543210")); !errors.Is(err, errBadCheck) {
		t.Errorf("wrong key: %v", err)
	}
	// HMAC-SHA256 itself (RFC 4231 test case 2)
	if got := hex.EncodeToString(hmacSHA256([]byte("Jefe"), []byte("what do ya want for nothing?"))); got != "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843" {
		t.Errorf("hmac vector %s", got)
	}
}

func TestSessionKey(t *testing.T) {
	local, remote := []byte("0123456789abcdef"), []byte("ABCDEFGHIJKLMNOP")
	k := SessionKey([]byte(testKey), local, remote)
	x := make([]byte, 16)
	for i := range x {
		x[i] = local[i] ^ remote[i]
	}
	if len(k) != 16 || !bytes.Equal(k, ECBEncrypt([]byte(testKey), x)[:16]) {
		t.Errorf("session key %x", k)
	}
}

// ---- a fake device ----

type plug struct {
	key      []byte
	version  string
	device22 bool
	dps      string
	push     bool // a heartbeat before the answer
	got      chan string
}

func (p *plug) serve(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	p.got = make(chan string, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.conn(c)
		}
	}()
	return ln.Addr().String()
}

func (p *plug) conn(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	var buf []byte
	key := p.key
	v35 := p.version == "3.5"
	neg := p.version == "3.4" || v35
	next := func() (Frame, bool) {
		for {
			var f Frame
			var n int
			var err error
			switch {
			case v35:
				f, n, err = DecodeGCM(buf, key)
			case neg:
				f, n, err = Decode(buf, key)
			default:
				f, n, err = Decode(buf, nil)
			}
			if err != nil {
				p.got <- "bad frame: " + err.Error()
				return f, false
			} else if n > 0 {
				buf = buf[n:]
				return f, true
			}
			tmp := make([]byte, 1024)
			n, err = c.Read(tmp)
			if n == 0 && err != nil {
				return Frame{}, false
			}
			buf = append(buf, tmp[:n]...)
		}
	}
	rc := uint32(0)
	// write sends plain (3.5: encrypted inside the frame) or an already encrypted payload
	write := func(cmd uint32, plain []byte) {
		f := Frame{Seq: 1, Cmd: cmd, RetCode: &rc, Payload: plain}
		switch {
		case v35:
			b, _ := f.EncodeGCM(key, nil)
			c.Write(b)
		case neg:
			if plain != nil {
				f.Payload = ECBEncrypt(key, plain)
			}
			c.Write(f.EncodeHMAC(key))
		default:
			if plain != nil {
				f.Payload = ECBEncrypt(key, plain)
			}
			c.Write(f.EncodeCRC())
		}
	}
	open := func(pl []byte) ([]byte, bool) {
		if v35 {
			return pl, true
		}
		if bytes.HasPrefix(pl, []byte("3.3")) {
			pl = pl[15:]
		}
		plain, err := ECBDecrypt(key, pl)
		return plain, err == nil
	}
	if neg {
		f, ok := next()
		if !ok || f.Cmd != CmdSessKeyStart {
			p.got <- "no 0x03"
			return
		}
		local, ok := open(f.Payload)
		if !ok || len(local) != 16 {
			p.got <- "bad nonce"
			return
		}
		remote := []byte("ABCDEFGHIJKLMNOP")
		write(CmdSessKeyResp, append(append([]byte{}, remote...), hmacSHA256(key, local)...))
		f, ok = next()
		if !ok || f.Cmd != CmdSessKeyFinish {
			p.got <- "no 0x05"
			return
		}
		if sig, ok := open(f.Payload); !ok || !bytes.Equal(sig, hmacSHA256(key, remote)) {
			p.got <- "bad finish"
			return
		}
		if v35 {
			key = SessionKey35(p.key, local, remote)
		} else {
			key = SessionKey(p.key, local, remote)
		}
	}
	for {
		f, ok := next()
		if !ok {
			return
		}
		plain, ok := open(f.Payload)
		if !ok {
			p.got <- "undecryptable"
			return
		}
		if neg && len(plain) > 15 && plain[0] == '3' {
			plain = plain[15:]
		}
		p.got <- string(plain)
		if p.push {
			write(CmdHeartBeat, nil)
		}
		switch {
		case neg && f.Cmd == CmdDPQueryNew:
			write(CmdDPQueryNew, append(versionHeader(p.version), []byte(`{"protocol":4,"t":1,"data":{"dps":`+p.dps+`}}`)...))
			return
		case neg && f.Cmd == CmdControlNew:
			write(CmdControlNew, nil)
			write(CmdStatus, append(versionHeader(p.version), []byte(`{"protocol":4,"t":1,"data":{"dps":{"1":false}}}`)...))
			return
		case p.version == "3.3" && f.Cmd == CmdDPQuery && p.device22:
			write(CmdDPQuery, []byte("json obj data unvalid"))
		case p.version == "3.3" && (f.Cmd == CmdDPQuery || f.Cmd == CmdControlNew && p.device22):
			write(f.Cmd, []byte(`{"devId":"`+testID+`","dps":`+p.dps+`}`))
			return
		case p.version == "3.3" && f.Cmd == CmdControl:
			write(CmdStatus, []byte(`{"devId":"`+testID+`","dps":{"1":false}}`))
			return
		default:
			p.got <- "unexpected command"
			return
		}
	}
}

func TestStatusFakeDevice(t *testing.T) {
	dps := `{"1":true,"18":500,"19":1150,"20":2310}`
	for _, tc := range []struct {
		name string
		p    plug
	}{
		{"3.3", plug{version: "3.3", dps: dps}},
		{"3.3 push first", plug{version: "3.3", dps: dps, push: true}},
		{"3.3 device22", plug{version: "3.3", dps: dps, device22: true}},
		{"3.4", plug{version: "3.4", dps: dps}},
		{"3.4 push first", plug{version: "3.4", dps: dps, push: true}},
		{"3.5", plug{version: "3.5", dps: dps}},
		{"3.5 push first", plug{version: "3.5", dps: dps, push: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.p
			p.key = []byte(testKey)
			addr := p.serve(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			got, err := Status(ctx, Device{ID: testID, Key: testKey, IP: addr, Version: p.version})
			if err != nil {
				t.Fatalf("status: %v", err)
			}
			if got["1"] != true || got["19"] != float64(1150) {
				t.Errorf("dps %+v", got)
			}
			q := <-p.got
			if p.version == "3.3" {
				var m map[string]string
				if json.Unmarshal([]byte(q), &m) != nil || m["devId"] != testID || m["gwId"] != testID || m["t"] == "" {
					t.Errorf("query %q", q)
				}
			} else if q != "{}" {
				t.Errorf("query %q", q)
			}
		})
	}
}

func TestSetFakeDevice(t *testing.T) {
	for _, v := range []string{"3.3", "3.4", "3.5"} {
		t.Run(v, func(t *testing.T) {
			p := plug{version: v, key: []byte(testKey)}
			addr := p.serve(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			got, err := Set(ctx, Device{ID: testID, Key: testKey, IP: addr, Version: v}, map[string]any{"1": false})
			if err != nil {
				t.Fatalf("set: %v", err)
			}
			if v == "3.3" && got["1"] != false {
				t.Errorf("reported %+v", got)
			}
			q := <-p.got
			if !strings.Contains(q, `"dps":{"1":false}`) {
				t.Errorf("command %q", q)
			}
			if v != "3.3" && !strings.Contains(q, `"protocol":5`) {
				t.Errorf("command %q", q)
			}
		})
	}
}

func TestFrameGCM(t *testing.T) {
	key := []byte(testKey)
	rc := uint32(0)
	b, err := Frame{Seq: 9, Cmd: CmdDPQueryNew, RetCode: &rc, Payload: []byte(`{"dps":{}}`)}.EncodeGCM(key, []byte("123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint32(b) != prefix6699 || binary.BigEndian.Uint32(b[len(b)-4:]) != suffix9966 {
		t.Fatalf("frame %x", b)
	}
	in := append([]byte{9, 9}, b...)
	if _, n, err := DecodeGCM(in[:20], key); n != 0 || err != nil {
		t.Errorf("partial %d %v", n, err)
	}
	f, n, err := DecodeGCM(in, key)
	if err != nil || n != len(in) || f.Seq != 9 || f.Cmd != CmdDPQueryNew || f.RetCode == nil || string(f.Payload) != `{"dps":{}}` {
		t.Fatalf("decode %+v %d %v", f, n, err)
	}
	if _, _, err := DecodeGCM(b, []byte("fedcba9876543210")); !errors.Is(err, errBadCheck) {
		t.Errorf("wrong key: %v", err)
	}
}

func TestParseDPS(t *testing.T) {
	if r, err := ParseDPS([]byte(`{"devId":"x","dps":{"1":true,"20":"150"}}`)); err != nil || r["1"] != true || r["20"] != "150" {
		t.Errorf("3.3 shape: %+v %v", r, err)
	}
	if r, err := ParseDPS([]byte(`{"protocol":4,"t":1,"data":{"dps":{"19":150}}}`)); err != nil || r["19"] != float64(150) {
		t.Errorf("3.4 shape: %+v %v", r, err)
	}
	if r, err := ParseDPS([]byte(`{"devId":"x"}`)); err != nil || len(r) != 0 {
		t.Errorf("ack: %+v %v", r, err)
	}
	if _, err := ParseDPS([]byte("\x8f\x01garbage")); !errors.Is(err, ErrBadKey) {
		t.Errorf("garbage: %v", err)
	}
}

func TestCheck(t *testing.T) {
	ok := Device{ID: testID, Key: testKey, IP: "10.0.0.2", Version: "3.5"}
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []Device{
		{ID: testID, Key: testKey, Version: "3.3"},
		{Key: testKey, IP: "1.2.3.4", Version: "3.3"},
		{ID: testID, Key: "short", IP: "1.2.3.4", Version: "3.4"},
		{ID: testID, Key: testKey, IP: "1.2.3.4", Version: "3.6"},
	} {
		if err := d.Check(); err == nil {
			t.Errorf("%+v passed", d)
		}
	}
	_, err := Status(context.Background(), Device{ID: testID, Key: testKey, Version: "3.3"})
	if err == nil || strings.Contains(err.Error(), testKey) {
		t.Error("key in an error")
	}
}

func TestErrors(t *testing.T) {
	// wrong key: 3.3 can't decrypt the answer, 3.4's and 3.5's handshakes don't check out
	for _, v := range []string{"3.3", "3.4", "3.5"} {
		p := plug{version: v, key: []byte(testKey), dps: `{"19":10}`}
		addr := p.serve(t)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, err := Status(ctx, Device{ID: testID, Key: "fedcba9876543210", IP: addr, Version: v})
		cancel()
		if err == nil || strings.Contains(err.Error(), "fedcba9876543210") {
			t.Errorf("%s wrong key: %v", v, err)
		}
	}
	// nobody listening
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := ln.Addr().String()
	ln.Close()
	if _, err := Status(context.Background(), Device{ID: testID, Key: testKey, IP: dead, Version: "3.3"}); err == nil || !strings.Contains(err.Error(), "can't reach") {
		t.Errorf("unreachable: %v", err)
	}
	// connects, never answers: the context's deadline
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln2.Close()
	go func() {
		c, err := ln2.Accept()
		if err == nil {
			time.Sleep(time.Second)
			c.Close()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := Status(ctx, Device{ID: testID, Key: testKey, IP: ln2.Addr().String(), Version: "3.3"}); err == nil || !strings.Contains(err.Error(), "in time") {
		t.Errorf("silent: %v", err)
	}
}
