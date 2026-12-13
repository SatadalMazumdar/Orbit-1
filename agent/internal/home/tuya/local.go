// SPDX-License-Identifier: GPL-3.0-or-later

// Package tuya talks to Tuya-based smart devices (Smart Life, Wipro, most Indian brands): the local LAN protocol
// (local.go, no cloud), the Tuya IoT cloud's OpenAPI for the device list, local keys and cloud-only devices
// (cloud.go), and the LAN broadcasts that tell each device's address and version (discover.go). Coding mode's power
// meter (codingmode/meter) and Home (internal/home) both use it.
//
// The Tuya local protocol, as far as it matters here (versions 3.1 to 3.5):
//
//	frame   = 0x000055AA | seq u32 | cmd u32 | len u32 | [retcode u32, from the device] | payload | check | 0x0000AA55
//	len     = everything after the len field (retcode, payload, check, suffix)
//	check   = CRC-32 (IEEE) of everything before it (3.1, 3.3), or HMAC-SHA256 with the key (3.4)
//	payload = AES-128-ECB with PKCS#7 padding (3.3: the local key; 3.4: the session key), the JSON inside; 3.3 and
//	          3.4 put "3.x" and 12 zero bytes in front of some commands (not DP_QUERY: the device sends it on pushes)
//
// 3.5 frames are different: 0x00006699 | u16 0 | seq u32 | cmd u32 | len u32 | iv (12) | AES-GCM ciphertext |
// tag (16) | 0x00009966, where len counts the iv, the ciphertext and the tag, and the 14 bytes after the prefix are
// the GCM additional data. The device's frames carry their return code inside the plaintext.
//
// 3.4 and 3.5 first agree on a session key (cmds 0x03, 0x04, 0x05, each encrypted and signed with the local key): we
// send a 16-byte nonce, the device answers its own nonce and HMAC(localKey, ours), we send HMAC(localKey, theirs),
// and the session key is AES-ECB(localKey, ourNonce XOR theirNonce) (3.4), or the first 16 bytes of
// AES-GCM(localKey, iv = ourNonce[:12], ourNonce XOR theirNonce) (3.5). Then DP_QUERY_NEW (0x10) asks for the data
// points and CONTROL_NEW (0x0d) sets them; 3.1 and 3.3 use DP_QUERY (0x0a) and CONTROL (0x07).
// The local key never goes into an error text or the log.
package tuya

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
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
	CmdControl       = 0x07
	CmdStatus        = 0x08 // a push with changed data points
	CmdHeartBeat     = 0x09
	CmdDPQuery       = 0x0a
	CmdControlNew    = 0x0d
	CmdDPQueryNew    = 0x10

	Port = 6668

	prefix55AA = 0x000055AA
	suffixAA55 = 0x0000AA55
	prefix6699 = 0x00006699
	suffix9966 = 0x00009966
	maxFrame   = 64 << 10
)

// Device says which device to talk to on the home network.
type Device struct {
	ID      string
	Key     string // the local key, 16 characters (from the cloud, or the Tuya developer site)
	IP      string // host or host:port (6668)
	Version string // 3.1 | 3.2 | 3.3 | 3.4 | 3.5
}

// Errors shown as they are.
var (
	ErrBadKey      = errors.New("the device's answer can't be read with this local key: check the local key and the version")
	ErrUnsupported = errors.New("unsupported version: use 3.1, 3.3, 3.4 or 3.5")
)

// Versions lists the protocol versions spoken here.
var Versions = []string{"3.1", "3.2", "3.3", "3.4", "3.5"}

// Check reports a setting that is missing or wrong, before any connection.
func (d Device) Check() error {
	switch {
	case strings.TrimSpace(d.IP) == "":
		return errors.New("the device's IP address is missing")
	case strings.TrimSpace(d.ID) == "":
		return errors.New("the device ID is missing")
	case d.Version != "3.1" && len(d.Key) != 16:
		return errors.New("the local key must be 16 characters")
	case !validVersion(d.Version):
		return fmt.Errorf("version %q: %w", d.Version, ErrUnsupported)
	}
	return nil
}

func validVersion(v string) bool {
	for _, x := range Versions {
		if x == v {
			return true
		}
	}
	return false
}

func (d Device) addr() string {
	if _, _, err := net.SplitHostPort(d.IP); err == nil {
		return d.IP
	}
	return net.JoinHostPort(strings.TrimSpace(d.IP), strconv.Itoa(Port))
}

// Status connects to the device, asks for its data points once and closes (ctx bounds the whole exchange). The map
// holds every data point the device sent, by its number ("1", "20", …).
func Status(ctx context.Context, d Device) (map[string]any, error) {
	var out map[string]any
	err := exchange(ctx, d, func(c *session) error {
		var err error
		out, err = c.query()
		return err
	})
	return out, err
}

// Set connects, sets the data points dps (by number) and closes. It returns the data points the device reported
// back, which may be empty: a device that only acknowledges still did it.
func Set(ctx context.Context, d Device, dps map[string]any) (map[string]any, error) {
	if len(dps) == 0 {
		return nil, errors.New("nothing to set")
	}
	var out map[string]any
	err := exchange(ctx, d, func(c *session) error {
		var err error
		out, err = c.set(dps)
		return err
	})
	return out, err
}

// exchange dials the device, runs f on the session and turns network errors into plain words.
func exchange(ctx context.Context, d Device, f func(c *session) error) error {
	if err := d.Check(); err != nil {
		return err
	}
	var dl net.Dialer
	conn, err := dl.DialContext(ctx, "tcp", d.addr())
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("the device at %s didn't answer in time: is it on and on this network?", d.addr())
		}
		return fmt.Errorf("can't reach the device at %s: is it on and on this network? (%s)", d.addr(), shortErr(err))
	}
	defer conn.Close()
	if t, ok := ctx.Deadline(); ok {
		conn.SetDeadline(t)
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()
	c := &session{conn: conn, d: d, key: []byte(d.Key)}
	if c.negotiated() {
		if err = c.negotiate(); err == nil {
			err = f(c)
		}
	} else {
		err = f(c)
	}
	if err != nil {
		if ctx.Err() != nil || isTimeout(err) {
			return fmt.Errorf("the device at %s connected but didn't answer in time: check the version and local key", d.addr())
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || isReset(err) {
			return errors.New("the device closed the connection: check the device ID, local key and version (or another app is connected to it)")
		}
		return err
	}
	return nil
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
	d    Device
	key  []byte // the local key, then the 3.4 / 3.5 session key
	seq  uint32
	buf  []byte
}

func (c *session) v34() bool        { return c.d.Version == "3.4" }
func (c *session) v35() bool        { return c.d.Version == "3.5" }
func (c *session) negotiated() bool { return c.v34() || c.v35() }

// query asks for the data points and returns the first answer that has some.
func (c *session) query() (map[string]any, error) {
	cmd, body, header := c.queryPayload(false)
	if err := c.send(cmd, body, header); err != nil {
		return nil, err
	}
	for range 6 { // the device may push a status or a heartbeat first
		plain, err := c.next()
		if err != nil {
			return nil, err
		}
		if plain == nil {
			continue
		}
		if bytes.Contains(plain, []byte("data unvalid")) && cmd == CmdDPQuery && (c.d.Version == "3.3" || c.d.Version == "3.2") {
			// "device22" devices (22-character ids) refuse DP_QUERY: ask with CONTROL_NEW and a few points instead
			cmd, body, header = c.queryPayload(true)
			if err := c.send(cmd, body, header); err != nil {
				return nil, err
			}
			continue
		}
		dps, err := ParseDPS(plain)
		if err != nil {
			return nil, err
		}
		if len(dps) == 0 {
			continue
		}
		return dps, nil
	}
	return nil, errors.New("the device didn't send its data points")
}

// set sends one control command and waits for the device's acknowledgement (or its status push).
func (c *session) set(dps map[string]any) (map[string]any, error) {
	t := strconv.FormatInt(time.Now().Unix(), 10)
	var cmd uint32 = CmdControl
	var body []byte
	if c.negotiated() {
		cmd = CmdControlNew
		body, _ = json.Marshal(map[string]any{"protocol": 5, "t": time.Now().Unix(), "data": map[string]any{"dps": dps}})
	} else {
		body, _ = json.Marshal(map[string]any{"devId": c.d.ID, "uid": c.d.ID, "t": t, "dps": dps})
	}
	if err := c.send(cmd, body, c.d.Version != "3.1"); err != nil {
		return nil, err
	}
	for range 6 {
		f, plain, err := c.nextFrame()
		if err != nil {
			return nil, err
		}
		if f.Cmd == CmdHeartBeat {
			continue
		}
		if f.RetCode != nil && *f.RetCode != 0 && plain == nil {
			return nil, errors.New("the device refused the command")
		}
		if plain == nil { // an empty acknowledgement: the status push may follow, or not
			if f.Cmd == cmd {
				return map[string]any{}, nil
			}
			continue
		}
		got, err := ParseDPS(plain)
		if err != nil {
			if bytes.Contains(plain, []byte("unvalid")) || bytes.Contains(plain, []byte("error")) {
				return nil, errors.New("the device refused the command: " + clip(string(plain), 80))
			}
			return nil, err
		}
		return got, nil
	}
	return map[string]any{}, nil
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// queryPayload is the command, the JSON that asks for the data points and whether it carries the version header.
func (c *session) queryPayload(device22 bool) (uint32, []byte, bool) {
	id := c.d.ID
	t := strconv.FormatInt(time.Now().Unix(), 10)
	switch {
	case c.negotiated():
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
func versionHeader(v string) []byte {
	if v == "3.2" {
		v = "3.3" // 3.2 devices speak 3.3 with the device22 quirk
	}
	return append([]byte(v), make([]byte, 12)...)
}

// send encrypts body and writes one frame. header puts "3.x" and 12 zero bytes in front: in the clear before the
// ciphertext in 3.3, inside the plaintext in 3.4 and 3.5.
func (c *session) send(cmd uint32, body []byte, header bool) error {
	c.seq++
	if c.v35() {
		if header {
			body = append(versionHeader(c.d.Version), body...)
		}
		b, err := Frame{Seq: c.seq, Cmd: cmd, Payload: body}.EncodeGCM(c.key, nil)
		if err != nil {
			return err
		}
		_, err = c.conn.Write(b)
		return err
	}
	var payload []byte
	switch {
	case c.d.Version == "3.1" && cmd != CmdControl:
		payload = body // DP_QUERY goes in the clear in 3.1
	case c.d.Version == "3.1": // CONTROL: "3.1" + md5 hex [8:24] of data=…||lpv=3.1||key + base64 of the ciphertext
		enc := base64.StdEncoding.EncodeToString(ECBEncrypt(c.key, body))
		sum := md5.Sum([]byte("data=" + enc + "||lpv=3.1||" + string(c.key)))
		payload = append([]byte("3.1"+hex.EncodeToString(sum[:])[8:24]), enc...)
	case c.v34():
		if header {
			body = append(versionHeader(c.d.Version), body...)
		}
		payload = ECBEncrypt(c.key, body)
	default:
		payload = ECBEncrypt(c.key, body)
		if header {
			payload = append(versionHeader(c.d.Version), payload...)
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

// next reads one frame and returns its JSON (nil for an empty frame such as a heartbeat).
func (c *session) next() ([]byte, error) {
	_, plain, err := c.nextFrame()
	return plain, err
}

func (c *session) nextFrame() (Frame, []byte, error) {
	f, err := c.recv()
	if err != nil {
		return f, nil, err
	}
	if len(f.Payload) == 0 {
		return f, nil, nil
	}
	plain, err := c.open(f.Payload)
	if err != nil {
		return f, nil, err
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(bytes.TrimSpace(plain)) == 0 {
		return f, nil, nil
	}
	return f, plain, nil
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
	switch {
	case c.v35():
		return DecodeGCM(c.buf, c.key)
	case c.v34():
		return Decode(c.buf, c.key)
	}
	return Decode(c.buf, nil)
}

// open turns a payload from the device into its JSON.
func (c *session) open(p []byte) ([]byte, error) {
	if c.v35() { // decrypted by DecodeGCM already; the header may be inside
		if len(p) >= 15 && p[0] == '3' && p[1] == '.' {
			p = p[15:]
		}
		return p, nil
	}
	if len(p) > 0 && p[0] == '{' {
		return p, nil
	}
	if c.d.Version == "3.1" { // "3.1" + 16 hex of an MD5 + base64 of the ciphertext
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

// negotiate agrees on the 3.4 / 3.5 session key and makes it c.key.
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
	plain := resp.Payload
	if !c.v35() {
		var err error
		if plain, err = ECBDecrypt(c.key, resp.Payload); err != nil {
			return ErrBadKey
		}
	}
	if len(plain) < 48 {
		return ErrBadKey
	}
	remote, sig := plain[:16], plain[16:48]
	if !hmac.Equal(sig, hmacSHA256(c.key, local)) {
		return ErrBadKey
	}
	if err := c.send(CmdSessKeyFinish, hmacSHA256(c.key, remote), false); err != nil {
		return err
	}
	if c.v35() {
		c.key = SessionKey35(c.key, local, remote)
	} else {
		c.key = SessionKey(c.key, local, remote)
	}
	return nil
}

func xor16(a, b []byte) []byte {
	x := make([]byte, 16)
	for i := range x {
		x[i] = a[i] ^ b[i]
	}
	return x
}

// SessionKey is the 3.4 session key: AES-ECB(localKey, local XOR remote), no padding.
func SessionKey(localKey, local, remote []byte) []byte {
	b, _ := aes.NewCipher(localKey)
	out := make([]byte, 16)
	b.Encrypt(out, xor16(local, remote))
	return out
}

// SessionKey35 is the 3.5 session key: the ciphertext of AES-GCM(localKey, iv = local[:12], local XOR remote).
func SessionKey35(localKey, local, remote []byte) []byte {
	b, _ := aes.NewCipher(localKey)
	g, _ := cipher.NewGCM(b)
	return g.Seal(nil, local[:12], xor16(local, remote), nil)[:16]
}

func hmacSHA256(key, msg []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	return m.Sum(nil)
}

// ---- frames ----

// Frame is one 0x55AA (or 3.5 0x6699) message.
type Frame struct {
	Seq, Cmd uint32
	RetCode  *uint32 // in frames from the device
	Payload  []byte
}

var errBadCheck = errors.New("a frame from the device failed its check: check the local key")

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

// EncodeGCM is the 3.5 frame: the payload (with the return code in front when RetCode is set) encrypted with
// AES-GCM under key. iv nil = a random one.
func (f Frame) EncodeGCM(key, iv []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	if iv == nil {
		iv = make([]byte, 12)
		rand.Read(iv)
	}
	plain := f.Payload
	if f.RetCode != nil {
		plain = binary.BigEndian.AppendUint32(nil, *f.RetCode)
		plain = append(plain, f.Payload...)
	}
	h := make([]byte, 18)
	binary.BigEndian.PutUint32(h[0:], prefix6699)
	binary.BigEndian.PutUint32(h[6:], f.Seq)
	binary.BigEndian.PutUint32(h[10:], f.Cmd)
	binary.BigEndian.PutUint32(h[14:], uint32(12+len(plain)+16))
	out := append(h, iv...)
	out = g.Seal(out, iv, plain, h[4:18])
	return binary.BigEndian.AppendUint32(out, suffix9966), nil
}

// DecodeGCM reads the first 3.5 frame in b, decrypting its payload with key (n = 0: no whole frame yet).
func DecodeGCM(b []byte, key []byte) (f Frame, n int, err error) {
	start := bytes.Index(b, []byte{0, 0, 0x66, 0x99})
	if start < 0 {
		return f, 0, nil
	}
	b = b[start:]
	if len(b) < 18 {
		return f, 0, nil
	}
	length := int(binary.BigEndian.Uint32(b[14:]))
	if length < 28 || length > maxFrame {
		return f, 0, fmt.Errorf("a frame from the device has a bad length (%d)", length)
	}
	if len(b) < 18+length+4 {
		return f, 0, nil
	}
	if binary.BigEndian.Uint32(b[18+length:]) != suffix9966 {
		return f, 0, errors.New("a frame from the device has no end mark")
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return f, 0, err
	}
	g, err := cipher.NewGCM(blk)
	if err != nil {
		return f, 0, err
	}
	iv, sealed := b[18:30], b[30:18+length]
	plain, err := g.Open(nil, iv, sealed, b[4:18])
	if err != nil {
		return f, 0, errBadCheck
	}
	f.Seq = binary.BigEndian.Uint32(b[6:])
	f.Cmd = binary.BigEndian.Uint32(b[10:])
	if len(plain) >= 4 && plain[0] == 0 && plain[1] == 0 && plain[2] == 0 {
		rc := binary.BigEndian.Uint32(plain)
		f.RetCode = &rc
		plain = plain[4:]
	}
	f.Payload = plain
	return f, start + 18 + length + 4, nil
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
		return f, 0, fmt.Errorf("a frame from the device has a bad length (%d)", length)
	}
	if len(b) < 16+length {
		return f, 0, nil
	}
	whole := b[:16+length]
	body := whole[:len(whole)-4-checkLen]
	check := whole[len(whole)-4-checkLen : len(whole)-4]
	if binary.BigEndian.Uint32(whole[len(whole)-4:]) != suffixAA55 {
		return f, 0, errors.New("a frame from the device has no end mark")
	}
	if hmacKey != nil {
		if !hmac.Equal(check, hmacSHA256(hmacKey, body)) {
			return f, 0, errBadCheck
		}
	} else if binary.BigEndian.Uint32(check) != crc32.ChecksumIEEE(body) {
		return f, 0, errors.New("a frame from the device failed its CRC")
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

// ParseDPS reads the data points out of the device's JSON ({"dps":{…}} or 3.4's {"data":{"dps":{…}}}). An answer
// without any data point gives an empty map and no error (an acknowledgement).
func ParseDPS(plain []byte) (map[string]any, error) {
	var msg struct {
		DPS  map[string]json.RawMessage `json:"dps"`
		Data struct {
			DPS map[string]json.RawMessage `json:"dps"`
		} `json:"data"`
	}
	plain = bytes.TrimRight(plain, "\x00")
	if err := json.Unmarshal(plain, &msg); err != nil {
		if len(bytes.TrimSpace(plain)) == 0 {
			return map[string]any{}, nil
		}
		return nil, ErrBadKey
	}
	dps := msg.DPS
	if len(dps) == 0 {
		dps = msg.Data.DPS
	}
	out := make(map[string]any, len(dps))
	for k, v := range dps {
		var x any
		json.Unmarshal(v, &x)
		out[k] = x
	}
	return out, nil
}

// Number reads a data point as a number (numbers come as JSON numbers or, from some devices, as strings).
func Number(x any) (float64, bool) {
	switch v := x.(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil
	}
	return 0, false
}
