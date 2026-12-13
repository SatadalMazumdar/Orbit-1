// SPDX-License-Identifier: GPL-3.0-or-later

package ha

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Home Assistant's WebSocket API (/api/websocket): authenticate with the token, subscribe to state_changed events and
// hand each new state over. A small RFC 6455 client: text frames, fragments, ping and pong, close; nothing else is
// needed here and Orbit adds no module for it.

const (
	maxWSMessage = 4 << 20
	wsPing       = 30 * time.Second
	wsGUID       = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
)

type wsConn struct {
	c   net.Conn
	r   *bufio.Reader
	wmu sync.Mutex
}

// dialWS opens the WebSocket at path on the client's server.
func (c *Client) dialWS(ctx context.Context, path string) (*wsConn, error) {
	host := c.Base.Host
	port := c.Base.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[c.Base.Scheme]
		host = net.JoinHostPort(c.Base.Hostname(), port)
	}
	dial := c.dial
	if dial == nil {
		dial = (&net.Dialer{Timeout: 8 * time.Second}).DialContext
	}
	raw, err := dial(ctx, "tcp", host)
	if err != nil {
		return nil, fmt.Errorf("Home Assistant can't be reached: %w", err)
	}
	conn := raw
	if c.Base.Scheme == "https" {
		tc := tls.Client(raw, &tls.Config{ServerName: c.Base.Hostname(), NextProtos: []string{"http/1.1"}})
		if err := tc.HandshakeContext(ctx); err != nil {
			raw.Close()
			return nil, err
		}
		conn = tc
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(15 * time.Second))
	}
	keyB := make([]byte, 16)
	rand.Read(keyB)
	key := base64.StdEncoding.EncodeToString(keyB)
	req := "GET " + path + " HTTP/1.1\r\nHost: " + c.Base.Host + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + key + "\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		conn.Close()
		return nil, err
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		conn.Close()
		return nil, err
	}
	resp.Body.Close()
	sum := sha1.Sum([]byte(key + wsGUID))
	if resp.StatusCode != http.StatusSwitchingProtocols || !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") ||
		resp.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(sum[:]) {
		conn.Close()
		return nil, fmt.Errorf("Home Assistant's WebSocket answered %s", resp.Status)
	}
	conn.SetDeadline(time.Time{})
	return &wsConn{c: conn, r: br}, nil
}

func (w *wsConn) Close() error { return w.c.Close() }

// writeFrame sends one masked frame (clients must mask).
func (w *wsConn) writeFrame(op byte, payload []byte) error {
	w.wmu.Lock()
	defer w.wmu.Unlock()
	h := []byte{0x80 | op}
	n := len(payload)
	switch {
	case n < 126:
		h = append(h, 0x80|byte(n))
	case n < 1<<16:
		h = append(h, 0x80|126, byte(n>>8), byte(n))
	default:
		h = append(h, 0x80|127)
		h = binary.BigEndian.AppendUint64(h, uint64(n))
	}
	var mask [4]byte
	rand.Read(mask[:])
	h = append(h, mask[:]...)
	b := make([]byte, n)
	for i := range payload {
		b[i] = payload[i] ^ mask[i%4]
	}
	w.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := w.c.Write(append(h, b...))
	return err
}

func (w *wsConn) writeJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return w.writeFrame(1, b)
}

// readMessage reads the next text or binary message (fragments joined); pings are answered on the way.
func (w *wsConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(w.r, h[:]); err != nil {
			return nil, err
		}
		fin, op := h[0]&0x80 != 0, h[0]&0x0F
		masked := h[1]&0x80 != 0
		n := uint64(h[1] & 0x7F)
		switch n {
		case 126:
			var b [2]byte
			if _, err := io.ReadFull(w.r, b[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			if _, err := io.ReadFull(w.r, b[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(b[:])
		}
		if n > maxWSMessage || uint64(len(msg))+n > maxWSMessage {
			return nil, errors.New("a WebSocket message is too big")
		}
		var mask [4]byte
		if masked {
			if _, err := io.ReadFull(w.r, mask[:]); err != nil {
				return nil, err
			}
		}
		p := make([]byte, n)
		if _, err := io.ReadFull(w.r, p); err != nil {
			return nil, err
		}
		if masked {
			for i := range p {
				p[i] ^= mask[i%4]
			}
		}
		switch op {
		case 0x8: // close
			return nil, io.EOF
		case 0x9: // ping
			if err := w.writeFrame(0xA, p); err != nil {
				return nil, err
			}
			continue
		case 0xA: // pong
			continue
		case 0x0, 0x1, 0x2:
			msg = append(msg, p...)
			if fin {
				return msg, nil
			}
		default:
			return nil, fmt.Errorf("unknown WebSocket frame %d", op)
		}
	}
}

// wsMsg is the part of Home Assistant's messages Orbit reads.
type wsMsg struct {
	ID      int    `json:"id"`
	Type    string `json:"type"`
	Success *bool  `json:"success"`
	Message string `json:"message"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error"`
	Event *struct {
		EventType string `json:"event_type"`
		Data      struct {
			EntityID string  `json:"entity_id"`
			NewState *Entity `json:"new_state"`
		} `json:"data"`
	} `json:"event"`
}

// Watch connects to the WebSocket API, authenticates and calls onState with every state change (a nil entity: it was
// removed) until ctx ends or the connection fails. connected is called once the subscription is in place.
func (c *Client) Watch(ctx context.Context, connected func(), onState func(id string, e *Entity)) error {
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	ws, err := c.dialWS(dctx, "/api/websocket")
	cancel()
	if err != nil {
		return err
	}
	defer ws.Close()
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	read := func() (wsMsg, error) {
		ws.c.SetReadDeadline(time.Now().Add(2*wsPing + 10*time.Second))
		b, err := ws.readMessage()
		if err != nil {
			return wsMsg{}, err
		}
		var m wsMsg
		if err := json.Unmarshal(b, &m); err != nil {
			return wsMsg{}, fmt.Errorf("Home Assistant sent something unreadable: %w", err)
		}
		return m, nil
	}
	m, err := read()
	if err != nil {
		return err
	}
	if m.Type != "auth_required" {
		return errors.New("that address doesn't answer like Home Assistant")
	}
	if err := ws.writeJSON(map[string]string{"type": "auth", "access_token": c.Token}); err != nil {
		return err
	}
	if m, err = read(); err != nil {
		return err
	}
	switch m.Type {
	case "auth_ok":
	case "auth_invalid":
		return ErrToken
	default:
		return fmt.Errorf("Home Assistant: %s", m.Type)
	}
	if err := ws.writeJSON(map[string]any{"id": 1, "type": "subscribe_events", "event_type": "state_changed"}); err != nil {
		return err
	}
	pings := time.NewTicker(wsPing)
	defer pings.Stop()
	go func() {
		id := 2
		for {
			select {
			case <-ctx.Done():
				return
			case <-pings.C:
				if ws.writeJSON(map[string]any{"id": id, "type": "ping"}) != nil {
					return
				}
				id++
			}
		}
	}()
	for {
		m, err := read()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		switch {
		case m.Type == "result" && m.ID == 1:
			if m.Success == nil || !*m.Success {
				msg := "the subscription was refused"
				if m.Error != nil {
					msg = m.Error.Message
				}
				return errors.New("Home Assistant: " + msg)
			}
			if connected != nil {
				connected()
			}
		case m.Type == "event" && m.Event != nil && m.Event.EventType == "state_changed":
			id := m.Event.Data.EntityID
			if ValidEntityID(id) {
				onState(id, m.Event.Data.NewState)
			}
		}
	}
}
