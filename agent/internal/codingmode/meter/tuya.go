// SPDX-License-Identifier: GPL-3.0-or-later

// Package meter is Coding mode's power meter (phase 2): a Tuya-type smart plug read over the home network (the
// local LAN protocol, no cloud), and the day's energy and its cost split between the cheap hours and the rest.
//
// The Tuya local protocol, as far as it matters here (versions 3.1, 3.3 and 3.4; 3.5 isn't supported):
//
//	frame   = 0x000055AA | seq u32 | cmd u32 | len u32 | [retcode u32, from the device] | payload | check | 0x0000AA55
//	len     = everything after the len field (retcode, payload, check, suffix)
//	check   = CRC-32 (IEEE) of everything before it (3.1, 3.3), or HMAC-SHA256 with the key (3.4)
//	payload = AES-128-ECB with PKCS#7 padding (3.3: the local key; 3.4: the session key), the JSON inside; 3.3 and
//	          3.4 put "3.x" and 12 zero bytes in front of some commands (not DP_QUERY: the plug sends it on pushes)
//
// 3.4 first agrees on a session key (cmds 0x03, 0x04, 0x05, each encrypted and signed with the local key): we send
// a 16-byte nonce, the plug answers its own nonce and HMAC(localKey, ours), we send HMAC(localKey, theirs), and the
// session key is AES-ECB(localKey, ourNonce XOR theirNonce). Then DP_QUERY_NEW (0x10) asks for the data points.
// The local key never goes into an error text or the log.
package meter

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// Commands used here.
const (
	CmdSessKeyStart  = 0x03
	CmdSessKeyResp   = 0x04
	CmdSessKeyFinish = 0x05
	CmdStatus        = 0x08 // a push with changed data points
	CmdHeartBeat     = 0x09
	CmdDPQuery       = 0x0a
	CmdControlNew    = 0x0d
	CmdDPQueryNew    = 0x10

	Port = 6668

	prefix55AA = 0x000055AA
	suffixAA55 = 0x0000AA55
	maxFrame   = 64 << 10
)

// Settings say which plug to read.
type Settings struct {
	DeviceID string
	LocalKey string // 16 characters, from the Tuya developer site (tinytuya wizard)
	IP       string // host or host:port (6668)
	Version  string // 3.1 | 3.3 | 3.4
}

// Reading is one answer of the plug.
type Reading struct {
	Watts float64            `json:"watts"`
	Volts *float64           `json:"volts,omitempty"`
	Amps  *float64           `json:"amps,omitempty"`
	DPS   map[string]any     `json:"dps,omitempty"`
	At    time.Time          `json:"at"`
	raw   map[string]float64 // the numeric data points
}

// Errors the settings page shows as they are.
var (
	ErrNoPower     = errors.New("the plug answered but sent no power reading (no data point 19 or 5): is it a plug with energy monitoring?")
	ErrBadKey      = errors.New("the plug's answer can't be read with this local key: check the local key and the version")
	ErrUnsupported = errors.New("unsupported version: use 3.1, 3.3 or 3.4")
)

// Check reports a setting that is missing or wrong, before any connection.
func (s Settings) Check() error {
	switch {
	case strings.TrimSpace(s.IP) == "":
		return errors.New("the plug's IP address is missing")
	case strings.TrimSpace(s.DeviceID) == "":
		return errors.New("the device ID is missing")
	case s.Version != "3.1" && len(s.LocalKey) != 16:
		return errors.New("the local key must be 16 characters")
	case s.Version != "3.1" && s.Version != "3.3" && s.Version != "3.4":
		return fmt.Errorf("version %q: %w", s.Version, ErrUnsupported)
	}
	return nil
}

func (s Settings) addr() string {
	if _, _, err := net.SplitHostPort(s.IP); err == nil {
		return s.IP
	}
	return net.JoinHostPort(strings.TrimSpace(s.IP), strconv.Itoa(Port))
}

// Read connects to the plug, asks for its data points once and closes (ctx bounds the whole exchange).
func Read(ctx context.Context, s Settings) (Reading, error) {
	if err := s.Check(); err != nil {
		return Reading{}, err
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", s.addr())
	if err != nil {
		if ctx.Err() != nil {
			return Reading{}, fmt.Errorf("the plug at %s didn't answer in time: is it on and on this network?", s.addr())
		}
		return Reading{}, fmt.Errorf("can't reach the plug at %s: is it on and on this network? (%s)", s.addr(), shortErr(err))
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()
	c := &session{conn: conn, s: s, key: []byte(s.LocalKey)}
	r, err := c.query()
	if err != nil {
		if ctx.Err() != nil || isTimeout(err) {
			return Reading{}, fmt.Errorf("the plug at %s connected but didn't answer in time: check the version and local key", s.addr())
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || isReset(err) {
			return Reading{}, errors.New("the plug closed the connection: check the device ID, local key and version (or another app is connected to it)")
		}
		return Reading{}, err
	}
	return r, nil
}

func shortErr(err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	return err.Error()
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func isReset(err error) bool {
	return strings.Contains(err.Error(), "reset by peer") || strings.Contains(err.Error(), "forcibly closed")
}

// session is one connection.
type session struct {
	conn io.ReadWriter
	s    Settings
	key  []byte // the local key, then the 3.4 session key
	seq  uint32
	buf  []byte
}

func (c *session) v34() bool { return c.s.Version == "3.4" }

func (c *session) query() (Reading, error) {
	if c.v34() {
		if err := c.negotiate(); err != nil {
			return Reading{}, err
		}
	}
	cmd, body, header := c.queryPayload(false)
	if err := c.send(cmd, body, header); err != nil {
		return Reading{}, err
	}
	for range 6 { // the plug may push a status or a heartbeat first
		f, err := c.recv()
		if err != nil {
			return Reading{}, err
		}
		if len(f.Payload) == 0 {
			continue
		}
		plain, err := c.open(f.Payload)
		if err != nil {
			return Reading{}, err
		}
		if bytes.Contains(plain, []byte("data unvalid")) && cmd == CmdDPQuery && c.s.Version == "3.3" {
			// "device22" plugs (22-character ids) refuse DP_QUERY: ask with CONTROL_NEW and the power points instead
			cmd, body, header = c.queryPayload(true)
			if err := c.send(cmd, body, header); err != nil {
				return Reading{}, err
			}
			continue
		}
		r, err := ParseDPS(plain)
		if err != nil {
			return Reading{}, err
		}
		if len(r.DPS) == 0 {
			continue
		}
		return r, nil
	}
	return Reading{}, errors.New("the plug didn't send its data points")
}

// queryPayload is the command, the JSON that asks for the data points and whether it carries the version header.
func (c *session) queryPayload(device22 bool) (uint32, []byte, bool) {
	id := c.s.DeviceID
	t := strconv.FormatInt(time.Now().Unix(), 10)
	switch {
	case c.v34():
		return CmdDPQueryNew, []byte("{}"), false
	case device22:
		b, _ := json.Marshal(map[string]any{"devId": id, "uid": id, "t": t,
			"dps": map[string]any{"1": nil, "18": nil, "19": nil, "20": nil}})
		return CmdControlNew, b, true
	default:
		b, _ := json.Marshal(map[string]any{"gwId": id, "devId": id, "uid": id, "t": t})
		return CmdDPQuery, b, false
	}
}

// versionHeader is "3.x" and 12 zero bytes.
func versionHeader(v string) []byte { return append([]byte(v), make([]byte, 12)...) }

// send encrypts body and writes one frame. header puts "3.x" and 12 zero bytes in front: in the clear before the
// ciphertext in 3.3, inside the plaintext in 3.4.
func (c *session) send(cmd uint32, body []byte, header bool) error {
	c.seq++
	var payload []byte
	switch {
	case c.s.Version == "3.1":
		payload = body // DP_QUERY goes in the clear in 3.1
	case c.v34():
		if header {
			body = append(versionHeader(c.s.Version), body...)
		}
		payload = ECBEncrypt(c.key, body)
	default:
		payload = ECBEncrypt(c.key, body)
		if header {
			payload = append(versionHeader(c.s.Version), payload...)
		}
	}
	f := Frame{Seq: c.seq, Cmd: cmd, Payload: payload}
	var b []byte
	if c.v34() {
		b = f.EncodeHMAC(c.key)
	} else {
		b = f.EncodeCRC()
	}
	_, err := c.conn.Write(b)
	return err
}

// recv reads one frame and checks it.
func (c *session) recv() (Frame, error) {
	for {
		if f, n, err := c.parse(); err != nil {
			return Frame{}, err
		} else if n > 0 {
			c.buf = c.buf[n:]
			return f, nil
		}
		tmp := make([]byte, 4096)
		n, err := c.conn.Read(tmp)
		c.buf = append(c.buf, tmp[:n]...)
		if err != nil && n == 0 {
			return Frame{}, err
		}
	}
}

func (c *session) parse() (Frame, int, error) {
	if c.v34() {
		return Decode(c.buf, c.key)
	}
	return Decode(c.buf, nil)
}

// open turns a payload from the plug into its JSON.
func (c *session) open(p []byte) ([]byte, error) {
	if len(p) > 0 && p[0] == '{' {
		return p, nil
	}
	if c.s.Version == "3.1" { // "3.1" + 16 hex of an MD5 + base64 of the ciphertext
		if !bytes.HasPrefix(p, []byte("3.1")) || len(p) < 19 {
			return nil, ErrBadKey
		}
		raw, err := base64.StdEncoding.DecodeString(string(p[19:]))
		if err != nil {
			return nil, ErrBadKey
		}
		return decryptJSON(c.key, raw)
	}
	if len(p) >= 15 && p[0] == '3' && p[1] == '.' { // a push with the version header in the clear (3.3)
		p = p[15:]
	}
	plain, err := decryptJSON(c.key, p)
	if err != nil {
		return nil, err
	}
	if len(plain) >= 15 && plain[0] == '3' && plain[1] == '.' { // 3.4: the header inside
		plain = plain[15:]
	}
	return plain, nil
}

func decryptJSON(key, p []byte) ([]byte, error) {
	plain, err := ECBDecrypt(key, p)
	if err != nil {
		return nil, ErrBadKey
	}
	return plain, nil
}

// negotiate agrees on the 3.4 session key and makes it c.key.
func (c *session) negotiate() error {
	local := make([]byte, 16)
	rand.Read(local)
	if err := c.send(CmdSessKeyStart, local, false); err != nil {
		return err
	}
	var resp Frame
	for {
		f, err := c.recv()
		if err != nil {
			if errors.Is(err, errBadCheck) {
				return ErrBadKey
			}
			return err
		}
		if f.Cmd == CmdSessKeyResp {
			resp = f
			break
		}
	}
	plain, err := ECBDecrypt(c.key, resp.Payload)
	if err != nil || len(plain) < 48 {
		return ErrBadKey
	}
	remote, sig := plain[:16], plain[16:48]
	if !hmac.Equal(sig, hmacSHA256(c.key, local)) {
		return ErrBadKey
	}
	if err := c.send(CmdSessKeyFinish, hmacSHA256(c.key, remote), false); err != nil {
		return err
	}
	c.key = SessionKey(c.key, local, remote)
	return nil
}

// SessionKey is the 3.4 session key: AES-ECB(localKey, local XOR remote), no padding.
func SessionKey(localKey, local, remote []byte) []byte {
	x := make([]byte, 16)
	for i := range x {
		x[i] = local[i] ^ remote[i]
	}
	b, _ := aes.NewCipher(localKey)
	out := make([]byte, 16)
	b.Encrypt(out, x)
	return out
}

func hmacSHA256(key, msg []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	return m.Sum(nil)
}

// ---- frames ----

// Frame is one 0x55AA message.
type Frame struct {
	Seq, Cmd uint32
	RetCode  *uint32 // in frames from the device
	Payload  []byte
}

var errBadCheck = errors.New("a frame from the plug failed its check: check the local key")

func (f Frame) head(checkLen int) []byte {
	n := len(f.Payload) + checkLen + 4
	if f.RetCode != nil {
		n += 4
	}
	b := make([]byte, 16, 16+n)
	binary.BigEndian.PutUint32(b[0:], prefix55AA)
	binary.BigEndian.PutUint32(b[4:], f.Seq)
	binary.BigEndian.PutUint32(b[8:], f.Cmd)
	binary.BigEndian.PutUint32(b[12:], uint32(n))
	if f.RetCode != nil {
		b = binary.BigEndian.AppendUint32(b, *f.RetCode)
	}
	return append(b, f.Payload...)
}

// EncodeCRC is the frame with a CRC-32 (3.1, 3.3).
func (f Frame) EncodeCRC() []byte {
	b := f.head(4)
	b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
	return binary.BigEndian.AppendUint32(b, suffixAA55)
}

// EncodeHMAC is the frame with an HMAC-SHA256 under key (3.4).
func (f Frame) EncodeHMAC(key []byte) []byte {
	b := f.head(32)
	b = append(b, hmacSHA256(key, b)...)
	return binary.BigEndian.AppendUint32(b, suffixAA55)
}

// Decode reads the first frame in b: hmacKey nil checks a CRC-32, else an HMAC-SHA256 under it. n is the bytes
// used, 0 when b holds no whole frame yet (bytes before a prefix are skipped as they come).
func Decode(b []byte, hmacKey []byte) (f Frame, n int, err error) {
	start := bytes.Index(b, []byte{0, 0, 0x55, 0xAA})
	if start < 0 {
		return f, 0, nil
	}
	b = b[start:]
	if len(b) < 16 {
		return f, 0, nil
	}
	length := int(binary.BigEndian.Uint32(b[12:]))
	checkLen := 4
	if hmacKey != nil {
		checkLen = 32
	}
	if length < checkLen+4 || length > maxFrame {
		return f, 0, fmt.Errorf("a frame from the plug has a bad length (%d)", length)
	}
	if len(b) < 16+length {
		return f, 0, nil
	}
	whole := b[:16+length]
	body := whole[:len(whole)-4-checkLen]
	check := whole[len(whole)-4-checkLen : len(whole)-4]
	if binary.BigEndian.Uint32(whole[len(whole)-4:]) != suffixAA55 {
		return f, 0, errors.New("a frame from the plug has no end mark")
	}
	if hmacKey != nil {
		if !hmac.Equal(check, hmacSHA256(hmacKey, body)) {
			return f, 0, errBadCheck
		}
	} else if binary.BigEndian.Uint32(check) != crc32.ChecksumIEEE(body) {
		return f, 0, errors.New("a frame from the plug failed its CRC")
	}
	f.Seq = binary.BigEndian.Uint32(b[4:])
	f.Cmd = binary.BigEndian.Uint32(b[8:])
	data := body[16:]
	// a return code comes first in the device's frames: 4 bytes whose top three are zero (a payload starts with
	// '{', "3.x" or ciphertext, which almost never has three zero bytes first)
	if len(data) >= 4 && data[0] == 0 && data[1] == 0 && data[2] == 0 {
		rc := binary.BigEndian.Uint32(data)
		f.RetCode = &rc
		data = data[4:]
	}
	f.Payload = bytes.Clone(data)
	return f, start + 16 + length, nil
}

// ---- AES-128-ECB with PKCS#7 ----

// ECBEncrypt pads plain (PKCS#7) and encrypts it block by block.
func ECBEncrypt(key, plain []byte) []byte {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil
	}
	pad := 16 - len(plain)%16
	in := append(bytes.Clone(plain), bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(in))
	for i := 0; i < len(in); i += 16 {
		b.Encrypt(out[i:i+16], in[i:i+16])
	}
	return out
}

// ECBDecrypt decrypts and takes the PKCS#7 padding off (an error if there's none: the wrong key).
func ECBDecrypt(key, enc []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(enc) == 0 || len(enc)%16 != 0 {
		return nil, errors.New("not whole AES blocks")
	}
	out := make([]byte, len(enc))
	for i := 0; i < len(enc); i += 16 {
		b.Decrypt(out[i:i+16], enc[i:i+16])
	}
	pad := int(out[len(out)-1])
	if pad < 1 || pad > 16 || !bytes.Equal(out[len(out)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		return nil, errors.New("bad padding")
	}
	return out[:len(out)-pad], nil
}

// ---- data points ----

// layouts are where plugs keep power (deci-watts), current (mA) and voltage (deci-volts): most plugs use 19/18/20
// (17 is energy added), older ones 5/4/6.
var layouts = [][3]string{{"19", "18", "20"}, {"5", "4", "6"}}

// ParseDPS reads the data points out of the plug's JSON ({"dps":{…}} or 3.4's {"data":{"dps":{…}}}). A reading
// without any data point has empty DPS and no error (an acknowledgement); one with data points but no power is
// ErrNoPower.
func ParseDPS(plain []byte) (Reading, error) {
	var msg struct {
		DPS  map[string]json.RawMessage `json:"dps"`
		Data struct {
			DPS map[string]json.RawMessage `json:"dps"`
		} `json:"data"`
	}
	plain = bytes.TrimRight(plain, "\x00")
	if err := json.Unmarshal(plain, &msg); err != nil {
		if len(bytes.TrimSpace(plain)) == 0 {
			return Reading{}, nil
		}
		return Reading{}, ErrBadKey
	}
	dps := msg.DPS
	if len(dps) == 0 {
		dps = msg.Data.DPS
	}
	r := Reading{At: time.Now(), DPS: map[string]any{}, raw: map[string]float64{}}
	for k, v := range dps {
		var x any
		json.Unmarshal(v, &x)
		r.DPS[k] = x
		if f, ok := number(x); ok {
			r.raw[k] = f
		}
	}
	if len(r.DPS) == 0 {
		return r, nil
	}
	for _, l := range layouts {
		p, ok := r.raw[l[0]]
		if !ok {
			continue
		}
		r.Watts = p / 10
		if a, ok := r.raw[l[1]]; ok {
			a /= 1000
			r.Amps = &a
		}
		if v, ok := r.raw[l[2]]; ok {
			v /= 10
			r.Volts = &v
		}
		return r, nil
	}
	return r, ErrNoPower
}

func number(x any) (float64, bool) {
	switch v := x.(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	}
	return 0, false
}
