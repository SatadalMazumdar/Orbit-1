// SPDX-License-Identifier: GPL-3.0-or-later

package meter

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

func TestParseDPS(t *testing.T) {
	r, err := ParseDPS([]byte(`{"devId":"x","dps":{"1":true,"17":3,"18":412,"19":962,"20":2301}}`))
	if err != nil || r.Watts != 96.2 || *r.Amps != 0.412 || *r.Volts != 230.1 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err := ParseDPS([]byte(`{"protocol":4,"t":1,"data":{"dps":{"19":"150"}}}`)); err != nil || r.Watts != 15 || r.Volts != nil {
		t.Errorf("3.4 shape: %+v %v", r, err)
	}
	if r, err := ParseDPS([]byte(`{"dps":{"1":true,"5":1200,"6":2300}}`)); err != nil || r.Watts != 120 {
		t.Errorf("old layout: %+v %v", r, err)
	}
	if _, err := ParseDPS([]byte(`{"dps":{"1":true}}`)); !errors.Is(err, ErrNoPower) {
		t.Errorf("no power: %v", err)
	}
	if r, err := ParseDPS([]byte(`{"devId":"x"}`)); err != nil || len(r.DPS) != 0 {
		t.Errorf("ack: %+v %v", r, err)
	}
	if _, err := ParseDPS([]byte("\x8f\x01garbage")); !errors.Is(err, ErrBadKey) {
		t.Errorf("garbage: %v", err)
	}
}

func TestCheck(t *testing.T) {
	ok := Settings{DeviceID: testID, LocalKey: testKey, IP: "10.0.0.2", Version: "3.3"}
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []Settings{
		{DeviceID: testID, LocalKey: testKey, Version: "3.3"},
		{LocalKey: testKey, IP: "1.2.3.4", Version: "3.3"},
		{DeviceID: testID, LocalKey: "short", IP: "1.2.3.4", Version: "3.4"},
		{DeviceID: testID, LocalKey: testKey, IP: "1.2.3.4", Version: "3.5"},
	} {
		if err := s.Check(); err == nil {
			t.Errorf("%+v passed", s)
		}
	}
	if err := (Settings{DeviceID: testID, LocalKey: testKey, IP: "1.2.3.4", Version: "3.5"}).Check(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("3.5: %v", err)
	}
	if strings.Contains(fmtErr(Read(context.Background(), Settings{DeviceID: testID, LocalKey: testKey, Version: "3.3"})), testKey) {
		t.Error("key in an error")
	}
}

func fmtErr(_ Reading, err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ---- a fake plug ----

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
	hm := func() []byte {
		if p.version == "3.4" {
			return key
		}
		return nil
	}
	next := func() (Frame, bool) {
		for {
			if f, n, err := Decode(buf, hm()); err != nil {
				p.got <- "bad frame: " + err.Error()
				return f, false
			} else if n > 0 {
				buf = buf[n:]
				return f, true
			}
			tmp := make([]byte, 1024)
			n, err := c.Read(tmp)
			if n == 0 && err != nil {
				return Frame{}, false
			}
			buf = append(buf, tmp[:n]...)
		}
	}
	rc := uint32(0)
	write := func(cmd uint32, payload []byte) {
		f := Frame{Seq: 1, Cmd: cmd, RetCode: &rc, Payload: payload}
		if p.version == "3.4" {
			c.Write(f.EncodeHMAC(key))
		} else {
			c.Write(f.EncodeCRC())
		}
	}
	if p.version == "3.4" {
		f, ok := next()
		if !ok || f.Cmd != CmdSessKeyStart {
			p.got <- "no 0x03"
			return
		}
		local, err := ECBDecrypt(key, f.Payload)
		if err != nil || len(local) != 16 {
			p.got <- "bad nonce"
			return
		}
		remote := []byte("ABCDEFGHIJKLMNOP")
		write(CmdSessKeyResp, ECBEncrypt(key, append(append([]byte{}, remote...), hmacSHA256(key, local)...)))
		f, ok = next()
		if !ok || f.Cmd != CmdSessKeyFinish {
			p.got <- "no 0x05"
			return
		}
		if sig, err := ECBDecrypt(key, f.Payload); err != nil || !bytes.Equal(sig, hmacSHA256(key, remote)) {
			p.got <- "bad finish"
			return
		}
		key = SessionKey(p.key, local, remote)
	}
	for {
		f, ok := next()
		if !ok {
			return
		}
		pl := f.Payload
		if bytes.HasPrefix(pl, []byte("3.3")) {
			pl = pl[15:]
		}
		plain, err := ECBDecrypt(key, pl)
		if err != nil {
			p.got <- "undecryptable"
			return
		}
		p.got <- string(plain)
		if p.push {
			write(CmdHeartBeat, nil)
		}
		switch {
		case p.version == "3.4" && f.Cmd == CmdDPQueryNew:
			body := append(append([]byte("3.4"), make([]byte, 12)...), []byte(`{"protocol":4,"t":1,"data":{"dps":`+p.dps+`}}`)...)
			write(CmdDPQueryNew, ECBEncrypt(key, body))
			return
		case p.version == "3.3" && f.Cmd == CmdDPQuery && p.device22:
			write(CmdDPQuery, ECBEncrypt(key, []byte("json obj data unvalid")))
		case p.version == "3.3" && (f.Cmd == CmdDPQuery || f.Cmd == CmdControlNew && p.device22):
			write(f.Cmd, ECBEncrypt(key, []byte(`{"devId":"`+testID+`","dps":`+p.dps+`}`)))
			return
		default:
			p.got <- "unexpected command"
			return
		}
	}
}

func TestReadFakePlug(t *testing.T) {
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.p
			p.key = []byte(testKey)
			addr := p.serve(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			r, err := Read(ctx, Settings{DeviceID: testID, LocalKey: testKey, IP: addr, Version: p.version})
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if r.Watts != 115 || r.Volts == nil || *r.Volts != 231 || r.Amps == nil || *r.Amps != 0.5 {
				t.Errorf("reading %+v", r)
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

func TestReadErrors(t *testing.T) {
	// wrong key: 3.3 can't decrypt the answer, 3.4's handshake doesn't check out
	for _, v := range []string{"3.3", "3.4"} {
		p := plug{version: v, key: []byte(testKey), dps: `{"19":10}`}
		addr := p.serve(t)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, err := Read(ctx, Settings{DeviceID: testID, LocalKey: "fedcba9876543210", IP: addr, Version: v})
		cancel()
		if err == nil || strings.Contains(err.Error(), "fedcba9876543210") {
			t.Errorf("%s wrong key: %v", v, err)
		}
	}
	// a plug without energy monitoring
	p := plug{version: "3.3", key: []byte(testKey), dps: `{"1":true}`}
	addr := p.serve(t)
	if _, err := Read(context.Background(), Settings{DeviceID: testID, LocalKey: testKey, IP: addr, Version: "3.3"}); !errors.Is(err, ErrNoPower) {
		t.Errorf("no power: %v", err)
	}
	// nobody listening
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	dead := ln.Addr().String()
	ln.Close()
	if _, err := Read(context.Background(), Settings{DeviceID: testID, LocalKey: testKey, IP: dead, Version: "3.3"}); err == nil || !strings.Contains(err.Error(), "can't reach") {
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
	if _, err := Read(ctx, Settings{DeviceID: testID, LocalKey: testKey, IP: ln2.Addr().String(), Version: "3.3"}); err == nil || !strings.Contains(err.Error(), "in time") {
		t.Errorf("silent: %v", err)
	}
}
