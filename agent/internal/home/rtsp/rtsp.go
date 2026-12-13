// SPDX-License-Identifier: GPL-3.0-or-later

// Package rtsp is a small RTSP 1.0 client for one camera's video: DESCRIBE (Basic or Digest auth), SETUP of the
// first H.264 or H.265 track with RTP interleaved on the RTSP connection (TCP, so no ports to open and no losses on
// Wi-Fi), PLAY, then RTP depacketised into access units (RFC 6184, RFC 7798). Keep-alives (OPTIONS) go every half
// session timeout. Audio and other tracks aren't set up.
//
// Credentials are passed apart from the address and never put in it, an error text or the log; every control
// address the camera hands back is pinned to the host the user configured.
package rtsp

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"orbit/internal/home/media"
	"orbit/internal/home/onvif"
)

// Track is the video track being played.
type Track struct {
	Codec     string // media.H264 | media.H265
	Payload   uint8
	ClockRate int
	Control   string
	Params    media.Params // from the SDP (sprop-…), then updated from the stream
}

// Session is one playing stream.
type Session struct {
	conn    net.Conn
	r       *bufio.Reader
	base    *url.URL // the aggregate control address
	host    string   // configured host:port
	user    string
	pass    string
	auth    string // the challenge, once the camera asked
	cseq    int
	session string
	timeout time.Duration
	wmu     sync.Mutex
	Video   Track
	closed  chan struct{}
	once    sync.Once
}

// ErrAuth: the camera refused the user name or password.
var ErrAuth = errors.New("the camera refused the user name or password for its video")

// Dial connects to address (rtsp://host[:port]/path, no credentials), sets up the video track and starts playing.
// ctx bounds the setup only; the session lives until Close.
func Dial(ctx context.Context, address, user, pass string) (*Session, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "rtsp" || u.Hostname() == "" {
		return nil, errors.New("the camera's video address isn't an rtsp:// address")
	}
	u.User = nil
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "554")
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("can't reach the camera's video at %s: %s", host, shortErr(err))
	}
	s := &Session{conn: conn, r: bufio.NewReaderSize(conn, 256<<10), base: u, host: host, user: user, pass: pass,
		timeout: 60 * time.Second, closed: make(chan struct{})}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	err = s.setup()
	stop()
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, errors.New("the camera's video didn't start in time")
		}
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	go s.keepAlive()
	return s, nil
}

func shortErr(err error) string {
	var op *net.OpError
	if errors.As(err, &op) && op.Err != nil {
		return op.Err.Error()
	}
	return err.Error()
}

// pin keeps the path of a control address but puts the configured host in.
func (s *Session) pin(u *url.URL) *url.URL {
	c := *u
	c.User = nil
	c.Scheme = "rtsp"
	if c.Port() == "" && s.base.Port() == "" {
		c.Host = s.base.Hostname()
	} else {
		c.Host = s.base.Host
	}
	return &c
}

func (s *Session) setup() error {
	resp, err := s.request("DESCRIBE", s.base.String(), map[string]string{"Accept": "application/sdp"}, true)
	if err != nil {
		return err
	}
	if cb := resp.header["content-base"]; cb != "" {
		if u, err := url.Parse(cb); err == nil && u.Scheme == "rtsp" {
			s.base = s.pin(u)
		}
	} else if cl := resp.header["content-location"]; cl != "" {
		if u, err := url.Parse(cl); err == nil && u.Scheme == "rtsp" {
			s.base = s.pin(u)
		}
	}
	desc, err := ParseSDP(string(resp.body))
	if err != nil {
		return err
	}
	if desc.Control != "" && desc.Control != "*" {
		s.base = s.control(desc.Control)
	}
	tr, ok := desc.VideoTrack()
	if !ok {
		return errors.New("the camera's stream has no H.264 or H.265 video")
	}
	s.Video = tr
	setupURL := s.control(tr.Control)
	resp, err = s.request("SETUP", setupURL.String(), map[string]string{"Transport": "RTP/AVP/TCP;unicast;interleaved=0-1"}, true)
	if err != nil {
		return err
	}
	sess := resp.header["session"]
	if sess == "" {
		return errors.New("the camera didn't start a video session")
	}
	id, rest, _ := strings.Cut(sess, ";")
	s.session = strings.TrimSpace(id)
	if _, v, ok := strings.Cut(rest, "timeout="); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(strings.Split(v, ";")[0])); err == nil && n >= 10 && n <= 600 {
			s.timeout = time.Duration(n) * time.Second
		}
	}
	if t := resp.header["transport"]; t != "" && !strings.Contains(strings.ToUpper(t), "TCP") {
		return errors.New("the camera won't send its video over TCP")
	}
	_, err = s.request("PLAY", s.base.String(), map[string]string{"Range": "npt=0.000-"}, true)
	return err
}

// control resolves a track's control attribute against the aggregate address.
func (s *Session) control(c string) *url.URL {
	if c == "" || c == "*" {
		return s.base
	}
	if u, err := url.Parse(c); err == nil && u.Scheme == "rtsp" {
		return s.pin(u)
	}
	b := *s.base
	if !strings.HasSuffix(b.Path, "/") {
		b.Path += "/"
	}
	b.Path += strings.TrimPrefix(c, "/")
	b.RawPath = ""
	return &b
}

type response struct {
	status int
	header map[string]string
	body   []byte
}

// request sends one request and reads its answer (only while no RTP flows: during setup).
func (s *Session) request(method, uri string, hdr map[string]string, retry bool) (response, error) {
	if err := s.write(method, uri, hdr); err != nil {
		return response{}, err
	}
	for {
		b, err := s.r.Peek(1)
		if err != nil {
			return response{}, s.readErr(err)
		}
		if b[0] == '$' { // RTP before the answer: drop it
			if _, _, err := s.readInterleaved(); err != nil {
				return response{}, s.readErr(err)
			}
			continue
		}
		resp, err := s.readResponse()
		if err != nil {
			return response{}, s.readErr(err)
		}
		if resp.status == 401 && retry && s.user != "" {
			s.auth = resp.header["www-authenticate"]
			return s.request(method, uri, hdr, false)
		}
		switch {
		case resp.status == 401:
			return resp, ErrAuth
		case resp.status != 200:
			return resp, fmt.Errorf("the camera answered %d to %s", resp.status, method)
		}
		return resp, nil
	}
}

func (s *Session) readErr(err error) error {
	if errors.Is(err, io.EOF) {
		return errors.New("the camera closed the video connection")
	}
	return fmt.Errorf("the camera's video connection broke: %s", shortErr(err))
}

func (s *Session) write(method, uri string, hdr map[string]string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.cseq++
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s RTSP/1.0\r\nCSeq: %d\r\nUser-Agent: Orbit\r\n", method, uri, s.cseq)
	if s.session != "" {
		fmt.Fprintf(&b, "Session: %s\r\n", s.session)
	}
	if s.auth != "" {
		if strings.HasPrefix(strings.ToLower(s.auth), "digest") {
			fmt.Fprintf(&b, "Authorization: %s\r\n", onvif.DigestAuth(s.auth, s.user, s.pass, method, uri))
		} else {
			fmt.Fprintf(&b, "Authorization: Basic %s\r\n", base64.StdEncoding.EncodeToString([]byte(s.user+":"+s.pass)))
		}
	}
	for k, v := range hdr {
		fmt.Fprintf(&b, "%s: %s\r\n", k, v)
	}
	b.WriteString("\r\n")
	_, err := io.WriteString(s.conn, b.String())
	return err
}

func (s *Session) readResponse() (response, error) {
	line, err := s.r.ReadString('\n')
	if err != nil {
		return response{}, err
	}
	parts := strings.Fields(line)
	if len(parts) < 2 || !strings.HasPrefix(parts[0], "RTSP/") {
		return response{}, fmt.Errorf("not an RTSP answer")
	}
	resp := response{header: map[string]string{}}
	resp.status, _ = strconv.Atoi(parts[1])
	for {
		l, err := s.r.ReadString('\n')
		if err != nil {
			return resp, err
		}
		l = strings.TrimRight(l, "\r\n")
		if l == "" {
			break
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if k == "www-authenticate" && resp.header[k] != "" && !strings.HasPrefix(strings.ToLower(v), "digest") {
			continue // prefer Digest over Basic
		}
		resp.header[k] = v
	}
	if n, err := strconv.Atoi(resp.header["content-length"]); err == nil && n > 0 {
		if n > 1<<20 {
			return resp, errors.New("the camera's answer is too long")
		}
		resp.body = make([]byte, n)
		if _, err := io.ReadFull(s.r, resp.body); err != nil {
			return resp, err
		}
	}
	return resp, nil
}

// readInterleaved reads one $-framed packet: its channel and payload.
func (s *Session) readInterleaved() (byte, []byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(s.r, h[:]); err != nil {
		return 0, nil, err
	}
	n := int(binary.BigEndian.Uint16(h[2:]))
	p := make([]byte, n)
	if _, err := io.ReadFull(s.r, p); err != nil {
		return 0, nil, err
	}
	return h[1], p, nil
}

func (s *Session) keepAlive() {
	t := time.NewTicker(s.timeout / 2)
	defer t.Stop()
	for {
		select {
		case <-s.closed:
			return
		case <-t.C:
			if s.write("OPTIONS", s.base.String(), nil) != nil {
				return
			}
		}
	}
}

// Read reads the stream until it ends or Close, calling f with each access unit. Pictures after a lost packet are
// skipped until the next key frame; key frames carry the parameter sets in front.
func (s *Session) Read(f func(media.AU)) error {
	d := newDepack(s.Video)
	for {
		s.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		b, err := s.r.Peek(1)
		if err != nil {
			return s.endErr(err)
		}
		if b[0] != '$' {
			if _, err := s.readResponse(); err != nil { // a keep-alive's answer
				return s.endErr(err)
			}
			continue
		}
		ch, p, err := s.readInterleaved()
		if err != nil {
			return s.endErr(err)
		}
		if ch != 0 {
			continue // RTCP
		}
		for _, au := range d.push(p) {
			f(au)
		}
		s.Video.Params = d.params
	}
}

func (s *Session) endErr(err error) error {
	select {
	case <-s.closed:
		return nil
	default:
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return errors.New("the camera stopped sending video")
	}
	return s.readErr(err)
}

// Close tears the session down.
func (s *Session) Close() {
	s.once.Do(func() {
		close(s.closed)
		s.conn.SetWriteDeadline(time.Now().Add(time.Second))
		s.write("TEARDOWN", s.base.String(), nil)
		s.conn.Close()
	})
}
