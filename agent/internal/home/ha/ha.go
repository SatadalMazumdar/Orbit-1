// SPDX-License-Identifier: GPL-3.0-or-later

// Package ha talks to the user's Home Assistant (docs/PROTOCOL.md 54.9) with a long-lived access token: the REST API
// for the entities' states and for calling services, and the WebSocket API for live state changes. Home Assistant
// brings what Orbit doesn't speak itself: Matter, Zigbee, Z-Wave and every integration the user already has there.
package ha

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ErrToken: Home Assistant refused the token.
var ErrToken = errors.New("Home Assistant refused the access token: make a new long-lived token in your profile")

const maxStates = 16 << 20 // GET /api/states of a big installation

// Entity is one entity's state.
type Entity struct {
	EntityID    string         `json:"entity_id"`
	State       string         `json:"state"`
	Attributes  map[string]any `json:"attributes"`
	LastChanged string         `json:"last_changed,omitempty"`
}

// Domain is the part of the entity id before the dot.
func (e Entity) Domain() string { d, _, _ := strings.Cut(e.EntityID, "."); return d }

// Name is the friendly name, or the entity id.
func (e Entity) Name() string {
	if s, ok := e.Attributes["friendly_name"].(string); ok && strings.TrimSpace(s) != "" {
		return s
	}
	return e.EntityID
}

// Str and Num read an attribute.
func (e Entity) Str(k string) string { s, _ := e.Attributes[k].(string); return s }
func (e Entity) Num(k string) (float64, bool) {
	f, ok := e.Attributes[k].(float64)
	return f, ok
}

// Client is one Home Assistant.
type Client struct {
	Base  *url.URL // scheme://host[:port]
	Token string
	HTTP  *http.Client
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
}

// ParseURL checks a Home Assistant address the user typed: http or https, a host, no user, path, query or fragment.
// Plain http is only for this PC or the home network (a private address, a .local, .lan or .home.arpa name, or a name
// without dots), so the token never crosses the internet unencrypted.
func ParseURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("type Home Assistant's address, such as http://192.168.1.10:8123 or https://home.example.com")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("Home Assistant's address starts with http:// or https://")
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("just the address, without a path: such as http://homeassistant.local:8123")
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" && !homeNetworkHost(host) {
		return nil, errors.New("use https:// for a Home Assistant outside your home network, so the token is encrypted")
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host)}, nil
}

func homeNetworkHost(host string) bool {
	if a, err := netip.ParseAddr(host); err == nil {
		a = a.Unmap()
		return a.IsPrivate() || a.IsLoopback()
	}
	return !strings.Contains(host, ".") || host == "localhost" || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home.arpa") || strings.HasSuffix(host, ".internal")
}

// NewClient makes a client. dial, when set, makes every connection (the caller refuses link-local and metadata
// addresses there, after DNS). Redirects are never followed.
func NewClient(base *url.URL, token string, dial func(ctx context.Context, network, addr string) (net.Conn, error)) *Client {
	tr := &http.Transport{TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 15 * time.Second, Proxy: nil, MaxIdleConnsPerHost: 2}
	if dial != nil {
		tr.DialContext = dial
	}
	return &Client{Base: base, Token: token, dial: dial, HTTP: &http.Client{Transport: tr, Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any, limit int64) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	u := *c.Base
	u.Path = path
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Home Assistant can't be reached: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrToken
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fmt.Errorf("Home Assistant answered with a redirect (%s): use the address it redirects to", resp.Status)
	case resp.StatusCode == http.StatusNotFound:
		return errors.New("Home Assistant doesn't know that entity or service")
	case resp.StatusCode == http.StatusBadRequest:
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Home Assistant refused it: %s", strings.TrimSpace(string(msg)))
	case resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated:
		return fmt.Errorf("Home Assistant answered %s", resp.Status)
	}
	if out == nil {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, limit)).Decode(out); err != nil {
		return fmt.Errorf("Home Assistant's answer can't be read: %w", err)
	}
	return nil
}

// Check makes sure the address is a Home Assistant that takes the token (GET /api/).
func (c *Client) Check(ctx context.Context) error {
	var out struct {
		Message string `json:"message"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/", nil, &out, 4096); err != nil {
		return err
	}
	if out.Message == "" {
		return errors.New("that address doesn't answer like Home Assistant")
	}
	return nil
}

// States lists every entity's state (GET /api/states).
func (c *Client) States(ctx context.Context) ([]Entity, error) {
	var out []Entity
	if err := c.do(ctx, http.MethodGet, "/api/states", nil, &out, maxStates); err != nil {
		return nil, err
	}
	return out, nil
}

// State reads one entity (GET /api/states/<entity_id>).
func (c *Client) State(ctx context.Context, id string) (Entity, error) {
	var e Entity
	if !ValidEntityID(id) {
		return e, errors.New("not an entity id")
	}
	return e, c.do(ctx, http.MethodGet, "/api/states/"+id, nil, &e, 1<<20)
}

// Call calls a service (POST /api/services/<domain>/<service>) with data (entity_id and the service's fields).
func (c *Client) Call(ctx context.Context, domain, service string, data map[string]any) error {
	if !validSlug(domain) || !validSlug(service) {
		return errors.New("not a service")
	}
	return c.do(ctx, http.MethodPost, "/api/services/"+domain+"/"+service, data, nil, 0)
}

func validSlug(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// ValidEntityID: domain.object_id, lower-case letters, digits and underscores.
func ValidEntityID(id string) bool {
	d, o, ok := strings.Cut(id, ".")
	return ok && len(id) <= 255 && validSlug(d) && o != "" && validSlugLong(o)
}

func validSlugLong(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}
