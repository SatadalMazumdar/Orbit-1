// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"

	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/tailscale"
	"time"
)

// homeEnv: a PC on nets, with ts as its Tailscale addresses (none = no Tailscale), the defaults of a new install
// (lanAuto on, nothing confirmed). Listen records the addresses the home network listener binds.
type homeEnv struct {
	*env
	mu    sync.Mutex
	nets  []platform.LANNet
	ts    []netip.Addr
	bound []string
}

func newHomeEnv(t *testing.T, ts []netip.Addr, nets ...platform.LANNet) *homeEnv {
	t.Helper()
	h := &homeEnv{nets: nets, ts: ts}
	h.env = setupEnv(t, &setupStubs{stErr: tailscale.ErrNotFound}, func(o *Options) {
		o.TailscaleIPs = func() []netip.Addr { h.mu.Lock(); defer h.mu.Unlock(); return slices.Clone(h.ts) }
		o.LANNets = func() []platform.LANNet { h.mu.Lock(); defer h.mu.Unlock(); return slices.Clone(h.nets) }
		o.LANFirewall = func(int) error { return nil }
		o.Listen = func(_, addr string) (net.Listener, error) {
			h.mu.Lock()
			h.bound = append(h.bound, addr)
			h.mu.Unlock()
			return net.Listen("tcp4", "127.0.0.1:0")
		}
		o.ListenRFCOMM = func(string, string) (net.Listener, error) { return nil, errors.New("no Bluetooth adapter") }
		o.Setup.Firewall = func(int) (string, string) { return "ok", "" }
	})
	h.cfg.Update(func(c *config.Config) error {
		c.LANAuto, c.Autostart, c.LAN = true, true, config.LAN{Port: config.DefaultLANPort, Networks: []string{}}
		return nil
	})
	t.Cleanup(func() { h.srv.stopAlt(context.Background()) })
	h.srv.syncAlt()
	return h
}

func (h *homeEnv) connections(t *testing.T) altState {
	t.Helper()
	w := h.req("GET", "/api/connections", local, "session", "")
	var st altState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &st) != nil {
		t.Fatalf("connections: %d %s", w.Code, w.Body)
	}
	return st
}

func (h *homeEnv) answer(t *testing.T, fix string) {
	t.Helper()
	if w := h.req("POST", "/api/setup/fix/"+fix, local, "session", "{}"); !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("%s: %d %s", fix, w.Code, w.Body)
	}
	h.srv.syncAlt()
}

var tsAddr = []netip.Addr{netip.MustParseAddr("100.64.0.1")}

// The one "has Tailscale" rule (hasTailscale) decides "Away from home" everywhere the PC reports it.
func TestAwayFromHomeRule(t *testing.T) {
	for _, ts := range [][]netip.Addr{nil, tsAddr} {
		h := newHomeEnv(t, ts, lanNet("Home", "wifi", "192.168.1.20/24"))
		want := ts != nil
		if h.srv.hasTailscale() != want {
			t.Fatalf("hasTailscale with %v: %v", ts, !want)
		}
		if st := h.connections(t); st.Tailscale.Active != want || !st.LAN.On {
			t.Fatalf("connections with %v: %+v", ts, st)
		}
		var out struct{ Away bool }
		if w := h.req("GET", "/api/setup", local, "session", ""); json.Unmarshal(w.Body.Bytes(), &out) != nil || out.Away != want {
			t.Fatalf("setup away with %v: %s", ts, w.Body)
		}
	}
}

// Home first: on a confirmed network the home network serves with Tailscale present too, and only there.
func TestHomeNetworkWithTailscale(t *testing.T) {
	h := newHomeEnv(t, tsAddr, lanNet("Home", "wifi", "192.168.1.20/24"))
	if lanInfo(h.env) != nil {
		t.Fatal("served before the network was confirmed")
	}
	st := h.connections(t)
	if !st.LAN.Ask || st.LAN.AskTag != netTag("Home") || st.LAN.Network != "Home" {
		t.Fatalf("no home question with Tailscale: %+v", st.LAN)
	}
	h.answer(t, "lan.trust."+netTag("Home"))
	if l := lanInfo(h.env); l == nil || !slices.Equal(l.IPs, []string{"192.168.1.20"}) {
		t.Fatalf("home network not serving with Tailscale present: %+v", l)
	}
	if st := h.connections(t); st.LAN.Ask || !st.LAN.Active || !st.Tailscale.Active {
		t.Fatalf("after yes: %+v", st)
	}
}

// "Is this your home network?" is asked once per network: "Not here" stops it for that network, serves nothing,
// and a request from that network is still refused; another network is asked about again.
func TestHomeQuestionOncePerNetwork(t *testing.T) {
	h := newHomeEnv(t, nil, lanNet("Cafe", "wifi", "192.168.5.20/24"))
	c := checksOf(t, h.req("GET", "/api/setup", local, "session", ""))["lan"]
	if c.No == nil || c.No.ID != "lan.nothome."+netTag("Cafe") || c.Network != "Cafe" || c.State != stWarn {
		t.Fatalf("question: %+v", c)
	}
	h.answer(t, c.No.ID)
	if l := h.cfg.Get().LAN; !slices.Equal(l.NotHome, []string{"Cafe"}) || len(l.Networks) != 0 {
		t.Fatalf("not here stored as %+v", l)
	}
	if st := h.connections(t); st.LAN.Ask || st.LAN.Active {
		t.Fatalf("asked again or serving after not here: %+v", st.LAN)
	}
	if c := checksOf(t, h.req("GET", "/api/setup", local, "session", ""))["lan"]; c.No != nil || c.Fix != nil {
		t.Fatalf("still asking: %+v", c)
	}
	if lanInfo(h.env) != nil || len(h.bound) != 0 || h.srv.inTrustedSubnet(netip.MustParseAddr("192.168.5.7")) {
		t.Fatalf("serving on a network the user didn't confirm: %v", h.bound)
	}
	// a client that doesn't know notHome keeps the answers
	if w := h.req("PUT", "/api/config", local, "session", `{"lan":{"enabled":false,"port":17801,"networks":[]}}`); w.Code != 200 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if !slices.Equal(h.cfg.Get().LAN.NotHome, []string{"Cafe"}) {
		t.Fatal("PUT without notHome dropped the answers")
	}
	// home, next to the café's adapter: asked, confirmed, and served on the home adapter only
	h.mu.Lock()
	h.nets = []platform.LANNet{lanNet("Home", "wifi", "192.168.1.20/24"), lanNet("Cafe", "ethernet", "192.168.5.20/24")}
	h.mu.Unlock()
	if st := h.connections(t); !st.LAN.Ask || st.LAN.AskTag != netTag("Home") {
		t.Fatalf("new network not asked about: %+v", st.LAN)
	}
	h.answer(t, "lan.trust."+netTag("Home"))
	if l := lanInfo(h.env); l == nil || !slices.Equal(l.IPs, []string{"192.168.1.20"}) {
		t.Fatalf("listener %+v", l)
	}
	if slices.ContainsFunc(h.bound, func(a string) bool { return strings.HasPrefix(a, "192.168.5.") }) {
		t.Fatalf("bound the unconfirmed network: %v", h.bound)
	}
	if h.srv.inTrustedSubnet(netip.MustParseAddr("192.168.5.7")) || !h.srv.inTrustedSubnet(netip.MustParseAddr("192.168.1.7")) {
		t.Fatal("trusted subnets wrong")
	}
	// a PC token from the unconfirmed network is refused, even with a pinned certificate on the record
	tok := h.pair(t, "pcX", "pc", "100.64.7.7")
	if w := h.viaReq(viaLAN, "GET", "/api/status", "192.168.5.7:1", tok, ""); w.Code != 401 {
		t.Fatalf("PC token from the unconfirmed network: %d", w.Code)
	}
	// the Home network switch off: nothing served, nothing asked
	h.cfg.Update(func(c *config.Config) error { c.LANAuto, c.LAN.Enabled = false, false; return nil })
	h.srv.syncAlt()
	if lanInfo(h.env) != nil || h.connections(t).LAN.On {
		t.Fatal("switched off but still serving")
	}
}

// No Tailscale and a confirmed home network: setup is all set (the Tailscale checks are optional).
func TestSetupAllSetWithoutTailscale(t *testing.T) {
	h := newHomeEnv(t, nil, lanNet("Home", "wifi", "192.168.1.20/24"))
	h.SetupOSPermsAllGranted()
	var out struct {
		Ready, Away bool
		Checks      []setupCheck
	}
	get := func() {
		w := h.req("GET", "/api/setup", local, "session", "")
		if json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatalf("setup: %s", w.Body)
		}
	}
	get()
	if out.Ready {
		t.Fatal("all set before the home network was confirmed")
	}
	h.answer(t, "lan.trust."+netTag("Home"))
	get()
	for _, c := range out.Checks {
		if strings.HasPrefix(c.ID, "tailscale.") || c.ID == "listen.tailscale" {
			if !c.Optional {
				t.Errorf("%s isn't optional", c.ID)
			}
		} else if !c.Optional && c.State != stOK && c.ID != "phone.paired" {
			t.Errorf("not ok: %+v", c)
		}
	}
	if !out.Ready || out.Away {
		t.Fatalf("no Tailscale + confirmed home network: ready %v away %v", out.Ready, out.Away)
	}
}

// SetupOSPermsAllGranted makes every OS permission granted (the stubs leave Screen Recording off).
func (h *homeEnv) SetupOSPermsAllGranted() {
	h.srv.opt.OSPerms = func() []platform.OSPerm {
		return []platform.OSPerm{{ID: "accessibility", Label: "Accessibility", Granted: true}}
	}
}

// A phone pairs by QR (and by the typed 16-character code) over the home network with no Tailscale on the PC; with
// neither, the dialog says what to do in home network words.
func TestPairPhoneWithoutTailscale(t *testing.T) {
	h := newHomeEnv(t, nil, lanNet("Home", "wifi", "192.168.1.20/24"))
	if w := h.req("POST", "/api/pair/code", local, "session", ""); w.Code != 503 || !strings.Contains(w.Body.String(), "home Wi-Fi") ||
		strings.Contains(w.Body.String(), "isn't connected") {
		t.Fatalf("no way in: %d %s", w.Code, w.Body)
	}
	h.answer(t, "lan.trust."+netTag("Home"))
	w := h.req("POST", "/api/pair/code", local, "session", "")
	var c struct{ Code, URI, Host, LanCode string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &c) != nil {
		t.Fatalf("code: %d %s", w.Code, w.Body)
	}
	pin := lanInfo(h.env).Pin
	if c.Host != "" || !strings.Contains(c.URI, "&host=&") || !strings.Contains(c.URI, "&lan=192.168.1.20&lport=17801&pin="+pin) ||
		len(c.LanCode) != 19 || c.LanCode[10:] != lanCheck(c.Code, pin)[:4]+"-"+lanCheck(c.Code, pin)[4:] {
		t.Fatalf("pairing code without Tailscale: %+v", c)
	}
	if w := h.viaReq(viaLAN, "POST", "/api/pair", lanPhone, "", pairBody(c.Code, "android-home", "phone")); w.Code != 200 {
		t.Fatalf("phone pairing over the home network: %d %s", w.Code, w.Body)
	}
	if d, ok := h.cfg.Get().Device("android-home"); !ok || d.NodeID != "" {
		t.Fatalf("record %+v", d)
	}
}

// Two PCs, neither with Tailscale, on the default settings (lanAuto, nothing but "Yes" to the home question), pair by
// the short code and reach each other.
func TestPairPCsWithoutTailscale(t *testing.T) {
	a := newLanPC(t, "pcA", "Desk", "192.168.1.20/24")
	b := newLanPC(t, "pcB", "Laptop", "192.168.1.30/24")
	for _, p := range []*lanPC{a, b} {
		p.cfg.Update(func(c *config.Config) error { c.LAN.Enabled, c.LANAuto, c.LAN.Allowed = false, true, true; return nil })
		p.srv.syncAlt()
		if p.srv.hasTailscale() || lanInfo(p.env) == nil {
			t.Fatalf("%s: tailscale %v, home network %+v", p.cfg.ID(), p.srv.hasTailscale(), lanInfo(p.env))
		}
	}
	dialMap(t, map[string]string{"192.168.1.20:17801": a.addr, "192.168.1.30:17801": b.addr})
	_, lan := pairCodes(t, a)
	a.from(b.ip)
	b.srv.lp.ask = func(context.Context, time.Duration) []lanAnswer { return []lanAnswer{a.answer()} }
	if w := b.req("POST", "/api/pair/agent", local, "session", `{"code":"`+lan+`"}`); w.Code != 200 {
		t.Fatalf("pair: %d %s", w.Code, w.Body)
	}
	if da, _ := b.cfg.Get().Device("pcA"); da.Pin != a.srv.alt.pin || da.OutToken == "" {
		t.Fatalf("B's record of A: %+v", da)
	}
	if db, _ := a.cfg.Get().Device("pcB"); db.Pin != b.srv.alt.pin {
		t.Fatalf("A's record of B: %+v", db)
	}
}
