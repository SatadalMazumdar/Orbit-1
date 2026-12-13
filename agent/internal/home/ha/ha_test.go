// SPDX-License-Identifier: GPL-3.0-or-later

package ha_test

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	. "orbit/internal/home/ha"
	"orbit/internal/home/ha/hatest"
)

func clientFor(f *hatest.Fake, tok string) *Client {
	u, _ := url.Parse(f.Srv.URL)
	return NewClient(u, tok, (&net.Dialer{}).DialContext)
}

func TestParseURL(t *testing.T) {
	good := map[string]string{
		"192.168.1.10:8123":                "http://192.168.1.10:8123",
		"http://homeassistant.local:8123/": "http://homeassistant.local:8123",
		"https://home.example.com":         "https://home.example.com",
		"http://127.0.0.1:8123":            "http://127.0.0.1:8123",
		"http://hass:8123":                 "http://hass:8123",
		"HTTPS://Home.Example.com:443":     "https://home.example.com:443",
	}
	for in, want := range good {
		u, err := ParseURL(in)
		if err != nil || u.String() != want {
			t.Errorf("%s → %v %v", in, u, err)
		}
	}
	for _, bad := range []string{"", "ftp://x", "http://example.com", "http://8.8.8.8:8123", "https://u:p@h.com", "https://h.com/api",
		"https://h.com/?a=1", "http://"} {
		if _, err := ParseURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestREST(t *testing.T) {
	f := hatest.NewFake([]Entity{{EntityID: "light.desk", State: "on", Attributes: map[string]any{"friendly_name": "Desk", "brightness": 128.0}}})
	defer f.Srv.Close()
	ctx := context.Background()
	if err := clientFor(f, "bad").Check(ctx); !errors.Is(err, ErrToken) {
		t.Fatalf("bad token: %v", err)
	}
	c := clientFor(f, hatest.Token)
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := c.States(ctx)
	if err != nil || len(st) != 1 || st[0].Name() != "Desk" || st[0].Domain() != "light" {
		t.Fatalf("states %+v %v", st, err)
	}
	if b, ok := st[0].Num("brightness"); !ok || b != 128 {
		t.Fatal("brightness")
	}
	if e, err := c.State(ctx, "light.desk"); err != nil || e.State != "on" {
		t.Fatalf("state %+v %v", e, err)
	}
	if _, err := c.State(ctx, "../config"); err == nil {
		t.Fatal("bad entity id")
	}
	if err := c.Call(ctx, "light", "turn_on", map[string]any{"entity_id": "light.desk", "brightness_pct": 40}); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(ctx, "light/../x", "turn_on", nil); err == nil {
		t.Fatal("bad domain")
	}
	if len(f.CallList()) != 1 || f.CallList()[0] != `light.turn_on {"brightness_pct":40,"entity_id":"light.desk"}` {
		t.Fatalf("calls %q", f.CallList())
	}
	// Redirects are not followed.
	if _, err := c.State(ctx, "light.redirect"); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("redirect: %v", err)
	}
	if !ValidEntityID("binary_sensor.front_door") || ValidEntityID("light") || ValidEntityID("Light.x") || ValidEntityID("a.b/c") {
		t.Fatal("entity ids")
	}
}

func TestWatch(t *testing.T) {
	f := hatest.NewFake(nil)
	defer f.Srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := clientFor(f, "bad").Watch(ctx, nil, func(string, *Entity) {}); !errors.Is(err, ErrToken) {
		t.Fatalf("bad token: %v", err)
	}
	got := make(chan Entity, 4)
	connected := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- clientFor(f, hatest.Token).Watch(ctx, func() { close(connected) }, func(id string, e *Entity) { got <- *e })
	}()
	select {
	case <-connected:
	case err := <-done:
		t.Fatalf("watch ended: %v", err)
	case <-ctx.Done():
		t.Fatal("never connected")
	}
	big := strings.Repeat("x", 300) // longer than 125 bytes: the 16-bit length
	f.Push(Entity{EntityID: "binary_sensor.hall", State: "on", Attributes: map[string]any{"device_class": "motion", "note": big}})
	select {
	case e := <-got:
		if e.EntityID != "binary_sensor.hall" || e.State != "on" || e.Str("device_class") != "motion" {
			t.Fatalf("event %+v", e)
		}
	case <-ctx.Done():
		t.Fatal("no event")
	}
	cancel()
	if err := <-done; err == nil {
		t.Fatal("watch should end with the context")
	}
}
