// SPDX-License-Identifier: GPL-3.0-or-later

// Package hatest is a fake Home Assistant (REST and WebSocket API) for tests.
package hatest

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"orbit/internal/home/ha"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Token is the access token the fake accepts.
const Token = "good-token"

// Fake is a Home Assistant: REST (/api/, /api/states, /api/services) and the WebSocket API. Tests in other packages
// use it through NewFake.
type Fake struct {
	Srv    *httptest.Server
	mu     sync.Mutex
	States []ha.Entity
	Calls  []string // "domain.service {json}"
	push   chan ha.Entity
}

// NewFake starts a fake Home Assistant with states.
func NewFake(states []ha.Entity) *Fake {
	f := &Fake{States: states, push: make(chan ha.Entity, 16)}
	f.Srv = httptest.NewServer(f)
	return f
}

// Push sends a state_changed event to the connected WebSocket.
func (f *Fake) Push(e ha.Entity) { f.push <- e }

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/websocket" {
		f.serveWS(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Token {
		http.Error(w, "401: Unauthorized", http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/api/":
		io.WriteString(w, `{"message":"API running."}`)
	case r.URL.Path == "/api/states":
		json.NewEncoder(w).Encode(f.States)
	case r.URL.Path == "/api/states/light.redirect":
		http.Redirect(w, r, "http://169.254.169.254/", http.StatusFound)
	case strings.HasPrefix(r.URL.Path, "/api/states/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/states/")
		for _, e := range f.States {
			if e.EntityID == id {
				json.NewEncoder(w).Encode(e)
				return
			}
		}
		http.NotFound(w, r)
	case r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/api/services/"):
		b, _ := io.ReadAll(r.Body)
		f.Calls = append(f.Calls, strings.Replace(strings.TrimPrefix(r.URL.Path, "/api/services/"), "/", ".", 1)+" "+string(b))
		io.WriteString(w, `[]`)
	default:
		http.NotFound(w, r)
	}
}

// serverFrame writes an unmasked server frame.
func serverFrame(w io.Writer, op byte, p []byte) {
	h := []byte{0x80 | op}
	if len(p) < 126 {
		h = append(h, byte(len(p)))
	} else {
		h = append(h, 126, byte(len(p)>>8), byte(len(p)))
	}
	w.Write(append(h, p...))
}

// readClientFrame reads one masked client frame.
func readClientFrame(r *bufio.Reader) (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	n := int(h[1] & 0x7F)
	if n == 126 {
		var b [2]byte
		io.ReadFull(r, b[:])
		n = int(binary.BigEndian.Uint16(b[:]))
	}
	var mask [4]byte
	io.ReadFull(r, mask[:])
	p := make([]byte, n)
	if _, err := io.ReadFull(r, p); err != nil {
		return 0, nil, err
	}
	for i := range p {
		p[i] ^= mask[i%4]
	}
	return h[0] & 0x0F, p, nil
}

func (f *Fake) serveWS(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	conn, brw, err := w.(http.Hijacker).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	sum := sha1.Sum([]byte(key + wsGUID))
	brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
	brw.Flush()
	send := func(v any) { b, _ := json.Marshal(v); serverFrame(conn, 1, b) }
	send(map[string]string{"type": "auth_required"})
	_, p, err := readClientFrame(brw.Reader)
	if err != nil {
		return
	}
	var auth struct {
		AccessToken string `json:"access_token"`
	}
	json.Unmarshal(p, &auth)
	if auth.AccessToken != Token {
		send(map[string]string{"type": "auth_invalid", "message": "Invalid access token"})
		return
	}
	send(map[string]string{"type": "auth_ok"})
	_, p, _ = readClientFrame(brw.Reader)
	if !strings.Contains(string(p), `"subscribe_events"`) || !strings.Contains(string(p), `"state_changed"`) {
		return
	}
	serverFrame(conn, 9, []byte("hi")) // a ping first: the client must answer it
	if op, pong, err := readClientFrame(brw.Reader); err != nil || op != 0xA || string(pong) != "hi" {
		return
	}
	send(map[string]any{"id": 1, "type": "result", "success": true})
	go func() { // drain the client's pings
		for {
			if _, _, err := readClientFrame(brw.Reader); err != nil {
				return
			}
		}
	}()
	for e := range f.push {
		ev := map[string]any{"id": 1, "type": "event", "event": map[string]any{"event_type": "state_changed",
			"data": map[string]any{"entity_id": e.EntityID, "new_state": e}}}
		b, _ := json.Marshal(ev)
		// sent in two fragments, as a server may
		half := len(b) / 2
		conn.Write(append([]byte{0x01, 126, byte(half >> 8), byte(half)}, b[:half]...))
		rest := b[half:]
		conn.Write(append([]byte{0x80, 126, byte(len(rest) >> 8), byte(len(rest))}, rest...))
	}
}

// SetState replaces an entity's state for the REST API.
func (f *Fake) SetState(e ha.Entity) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.States {
		if f.States[i].EntityID == e.EntityID {
			f.States[i] = e
			return
		}
	}
	f.States = append(f.States, e)
}

// CallList is the services called so far.
func (f *Fake) CallList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Calls...)
}
