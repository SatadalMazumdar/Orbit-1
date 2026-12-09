// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// Orbit Extensions (extensions.go, extensions_api.go, docs/EXTENSIONS.md). xreq and liveCards are agentlink_test.go's.

const demoManifest = `{"id":"dev.demo","name":"Demo","version":"1.0","permissions":["notify","island","commands","panel","bogus"]}`

type xtAsk struct {
	Request, Poll string
	ExpiresIn     int
}

// askExt posts a connect request and checks the 202.
func askExt(t *testing.T, e *env, manifest string) xtAsk {
	t.Helper()
	w := e.xreq("POST", "/api/x/v1/connect", "", manifest, "X-Orbit-Extension", "1")
	var c xtAsk
	json.Unmarshal(w.Body.Bytes(), &c)
	if w.Code != 202 || len(c.Request) != 16 || c.Poll == "" || c.ExpiresIn != 300 {
		t.Fatalf("connect: %d %s", w.Code, w.Body)
	}
	return c
}

// connectExt runs the connect flow (allowing perms) and returns the token.
func connectExt(t *testing.T, e *env, manifest string, perms []string) string {
	t.Helper()
	c := askExt(t, e, manifest)
	if w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, c.Poll, ""); w.Code != 202 || !strings.Contains(w.Body.String(), `"pending"`) {
		t.Fatalf("poll pending: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, "wrong-poll", ""); w.Code != 404 {
		t.Fatalf("poll with a wrong secret: %d", w.Code)
	}
	if w := e.req("GET", "/api/extensions", local, testKey, ""); !strings.Contains(w.Body.String(), `"request":"`+c.Request+`"`) {
		t.Fatalf("pending not listed: %s", w.Body)
	}
	body, _ := json.Marshal(map[string]any{"allow": true, "permissions": perms})
	if w := e.req("POST", "/api/extensions/pending/"+c.Request, local, testKey, string(body)); w.Code != 200 {
		t.Fatalf("allow: %d %s", w.Code, w.Body)
	}
	w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, c.Poll, "")
	var got struct{ State, ID, Token string }
	json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != 200 || got.State != "allowed" || !strings.HasPrefix(got.Token, "orbx_") || len(got.Token) != 48 {
		t.Fatalf("poll allowed: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, c.Poll, ""); w.Code != 404 {
		t.Fatalf("token handed out twice: %d", w.Code)
	}
	return got.Token
}

func TestExtensionConnectFlow(t *testing.T) {
	e := newEnv(t, nil)
	cards := liveCards(t)
	// a web page can't: no custom header, an Origin, a cross-site fetch
	for _, h := range [][]string{nil, {"X-Orbit-Extension", "1", "Origin", "https://evil.example"},
		{"X-Orbit-Extension", "1", "Sec-Fetch-Site", "cross-site"}} {
		if w := e.xreq("POST", "/api/x/v1/connect", "", demoManifest, h...); w.Code != 403 {
			t.Fatalf("connect with %v: %d", h, w.Code)
		}
	}
	// Orbit starts no programs; reserved ids are Orbit's own or an agent machine's
	if w := e.xreq("POST", "/api/x/v1/connect", "", `{"id":"dev.x","name":"X","run":{"command":"x"}}`, "X-Orbit-Extension", "1"); w.Code != 400 ||
		!strings.Contains(errorOf(t, w), "run is not supported") {
		t.Fatalf("run: %d %s", w.Code, w.Body)
	}
	for _, id := range []string{"orbit.core", "ra-0123456789ab", "No Caps"} {
		if w := e.xreq("POST", "/api/x/v1/connect", "", `{"id":"`+id+`","name":"X"}`, "X-Orbit-Extension", "1"); w.Code != 400 {
			t.Fatalf("id %q: %d", id, w.Code)
		}
	}
	e.sameUser = false
	if w := e.xreq("POST", "/api/x/v1/connect", "", demoManifest, "X-Orbit-Extension", "1"); w.Code != 403 {
		t.Fatalf("another OS user: %d", w.Code)
	}
	e.sameUser = true
	if len(cards()) != 0 {
		t.Fatalf("a refused request showed a card: %+v", cards())
	}

	// the island asks, with Review and Deny
	c := askExt(t, e, demoManifest)
	if cs := cards(); len(cs) != 1 || cs[0].Title != "Demo" || cs[0].ID != "xc:"+c.Request || !cs[0].Sticky || len(cs[0].Buttons) != 2 {
		t.Fatalf("connect card: %+v", cs)
	}
	// the same id asking again replaces the request (and its card); allowed with two of the asked permissions
	tok := connectExt(t, e, demoManifest, []string{"notify", "island"})
	if len(cards()) != 0 {
		t.Fatalf("cards left: %+v", cards())
	}
	if w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, c.Poll, ""); w.Code != 404 {
		t.Fatalf("the replaced request: %d", w.Code)
	}
	w := e.xreq("GET", "/api/x/v1/me", tok, "")
	var me struct {
		ID, Name, Kind string
		Enabled        bool
		Permissions    []string
		Orbit          struct{ Version, Device, Name string }
	}
	json.Unmarshal(w.Body.Bytes(), &me)
	if w.Code != 200 || me.ID != "dev.demo" || me.Name != "Demo" || me.Kind != "service" || !me.Enabled ||
		strings.Join(me.Permissions, ",") != "notify,island" || me.Orbit.Device != "self1" || me.Orbit.Version != "1.2.3" {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	// stored as a hash only, never in GET /api/config; unknown and gone permissions dropped
	x, _ := e.cfg.Get().Extension("dev.demo")
	if x.Token == tok || len(x.Token) != 64 || strings.Join(x.Manifest.Permissions, ",") != "notify,island,commands" {
		t.Fatalf("stored %+v", x)
	}
	if w := e.req("GET", "/api/config", local, testKey, ""); w.Code != 200 || strings.Contains(w.Body.String(), x.Token) ||
		strings.Contains(w.Body.String(), "dev.demo") {
		t.Fatalf("config leaks the extension: %s", w.Body)
	}

	// denied (from the island's Deny)
	c = askExt(t, e, `{"id":"dev.other","name":"Other"}`)
	e.srv.cardClicked("xc:"+c.Request, "deny")
	if w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, c.Poll, ""); w.Code != 403 || !strings.Contains(w.Body.String(), "denied") {
		t.Fatalf("denied: %d %s", w.Code, w.Body)
	}
	if w := e.req("POST", "/api/extensions/pending/"+c.Request, local, testKey, `{"allow":true}`); w.Code != 404 {
		t.Fatalf("answered twice: %d", w.Code)
	}
	if _, found := e.cfg.Get().Extension("dev.other"); found {
		t.Fatal("a denied extension was saved")
	}

	// expired: neither the poll nor Allow finds it
	c = askExt(t, e, `{"id":"dev.late","name":"Late"}`)
	x2 := e.srv.xt()
	x2.mu.Lock()
	for _, rq := range x2.pending {
		if rq.id == c.Request {
			rq.exp = time.Now().Add(-time.Second)
		}
	}
	x2.mu.Unlock()
	if w := e.xreq("GET", "/api/x/v1/connect/"+c.Request, c.Poll, ""); w.Code != 404 {
		t.Fatalf("expired poll: %d", w.Code)
	}
	if w := e.req("POST", "/api/extensions/pending/"+c.Request, local, testKey, `{"allow":true}`); w.Code != 404 {
		t.Fatalf("expired allow: %d", w.Code)
	}

	// at most 4 waiting: a 5th drops the oldest (and its card)
	var asks []xtAsk
	for _, id := range []string{"dev.a1", "dev.a2", "dev.a3", "dev.a4", "dev.a5"} {
		asks = append(asks, askExt(t, e, `{"id":"`+id+`","name":"`+id+`"}`))
	}
	l := e.srv.xtList()
	has := func(request string) bool {
		return slices.ContainsFunc(cards(), func(c platform.IslandCard) bool { return c.ID == "xc:"+request })
	}
	if len(l.Pending) != 4 || l.Pending[0].Request != asks[1].Request || has(asks[0].Request) || !has(asks[4].Request) {
		t.Fatalf("pending %+v cards %+v", l.Pending, cards())
	}
	if w := e.xreq("GET", "/api/x/v1/connect/"+asks[0].Request, asks[0].Poll, ""); w.Code != 404 {
		t.Fatalf("the dropped request: %d", w.Code)
	}
}

func TestExtensionAuthAndPermissions(t *testing.T) {
	e := newEnv(t, nil)
	liveCards(t)
	tok := connectExt(t, e, `{"id":"dev.demo","name":"Demo","permissions":["notify","broadcast","island","commands","devices"]}`, []string{"notify"})
	sleeps := e.sleeps
	if w := e.xreq("GET", "/api/x/v1/devices", "orbx_"+strings.Repeat("A", 43), ""); w.Code != 401 || e.sleeps != sleeps+1 {
		t.Fatalf("wrong token: %d (sleeps %d)", w.Code, e.sleeps-sleeps)
	}
	if w := e.xreq("GET", "/api/x/v1/me", "", ""); w.Code != 401 {
		t.Fatalf("no token: %d", w.Code)
	}
	for _, rt := range [][2]string{{"GET", "/api/x/v1/me"}, {"GET", "/api/x/v1/events"}, {"PUT", "/api/x/v1/commands"}} {
		if w := e.xreq(rt[0], rt[1], tok, "[]", "Origin", "http://127.0.0.1:47800"); w.Code != 403 {
			t.Fatalf("%s with Origin: %d", rt[1], w.Code)
		}
	}
	// not from loopback: a tailnet peer (even a paired one) and the home network get 403 on every route
	for _, rt := range [][2]string{{"GET", "/api/x/v1/me"}, {"POST", "/api/x/v1/notify"}, {"PUT", "/api/x/v1/island/a"},
		{"PUT", "/api/x/v1/commands"}, {"GET", "/api/x/v1/devices"}, {"GET", "/api/x/v1/events"}} {
		r := httptest.NewRequest(rt[0], "http://100.64.1.2:47800"+rt[1], strings.NewReader(`{"title":"x"}`))
		r.RemoteAddr = tsPeer
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("tailnet %s: %d", rt[1], w.Code)
		}
		r = httptest.NewRequest(rt[0], "http://192.168.1.4:47801"+rt[1], strings.NewReader(`{"title":"x"}`))
		r.RemoteAddr = "192.168.1.20:5000"
		r = r.WithContext(context.WithValue(r.Context(), viaKey{}, viaLAN))
		r.Header.Set("Authorization", "Bearer "+tok)
		w = httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("home network %s: %d", rt[1], w.Code)
		}
	}

	// every route's permission
	if w := e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Hi"}`); w.Code != 200 {
		t.Fatalf("notify: %d %s", w.Code, w.Body)
	}
	refused := map[string][3]string{
		"island":    {"PUT", "/api/x/v1/island/deploy", `{"title":"Deploy"}`},
		"island ":   {"DELETE", "/api/x/v1/island/deploy", ``},
		"commands":  {"PUT", "/api/x/v1/commands", `[]`},
		"devices":   {"GET", "/api/x/v1/devices", ``},
		"broadcast": {"POST", "/api/x/v1/notify", `{"title":"x","devices":"all"}`},
	}
	for perm, rq := range refused {
		if w := e.xreq(rq[0], rq[1], tok, rq[2]); w.Code != 403 || errorOf(t, w) != `permission "`+strings.TrimSpace(perm)+`" not granted` {
			t.Fatalf("%s without permission: %d %s", rq[1], w.Code, w.Body)
		}
	}
	e.req("PATCH", "/api/extensions/dev.demo", local, testKey, `{"permissions":["notify","island","commands","devices","broadcast"]}`)
	if w := e.xreq("GET", "/api/x/v1/devices", tok, ""); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "[") {
		t.Fatalf("devices: %d %s", w.Code, w.Body)
	}
	// disabled: 403 on everything but /me and /events
	if w := e.req("PATCH", "/api/extensions/dev.demo", local, testKey, `{"enabled":false}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"off"`) {
		t.Fatalf("disable: %d %s", w.Code, w.Body)
	}
	for _, rq := range [][3]string{{"POST", "/api/x/v1/notify", `{"title":"x"}`}, {"PUT", "/api/x/v1/island/a", `{"title":"x"}`},
		{"DELETE", "/api/x/v1/island/a", ``}, {"PUT", "/api/x/v1/commands", `[]`}, {"GET", "/api/x/v1/devices", ``}} {
		if w := e.xreq(rq[0], rq[1], tok, rq[2]); w.Code != 403 || errorOf(t, w) != "extension disabled" {
			t.Fatalf("disabled %s %s: %d %s", rq[0], rq[1], w.Code, w.Body)
		}
	}
	if w := e.xreq("GET", "/api/x/v1/me", tok, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("disabled me: %d %s", w.Code, w.Body)
	}
	// only the dashboard reads /api/extensions
	if w := e.xreq("GET", "/api/extensions", tok, ""); w.Code == 200 {
		t.Fatalf("an extension reading /api/extensions: %d", w.Code)
	}
}

// Extensions and Orbit MCP share /api/x/v1 and keep apart: each connect flow, token and route answers its own.
func TestExtensionNextToOrbitMCP(t *testing.T) {
	e := newEnv(t, nil)
	cards := liveCards(t)
	mcp := connectAgent(t, e) // {} as the body: Orbit MCP
	// the manifest of 4.7's Orbit MCP is Orbit MCP too, not an extension
	if w := e.xreq("POST", "/api/x/v1/connect", "", `{"id":"orbit-mcp","name":"AI agents (MCP)"}`, "X-Orbit-Extension", "1"); w.Code != 202 ||
		len(cards()) != 1 || cards()[0].ID != linkCard {
		t.Fatalf("orbit-mcp manifest: %d %+v", w.Code, cards())
	}
	tok := connectExt(t, e, demoManifest, []string{"notify", "island", "commands"})
	if w := e.xreq("GET", "/api/x/v1/me", mcp, ""); !strings.Contains(w.Body.String(), `"id":"orbit-mcp"`) {
		t.Fatalf("mcp me: %s", w.Body)
	}
	if w := e.xreq("GET", "/api/x/v1/me", tok, ""); !strings.Contains(w.Body.String(), `"id":"dev.demo"`) {
		t.Fatalf("extension me: %s", w.Body)
	}
	// an extension token is no agent token, and the other way round
	if w := e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"alert","title":"x"}`); w.Code != 401 {
		t.Fatalf("extension on agent messages: %d", w.Code)
	}
	if w := e.xreq("PUT", "/api/x/v1/commands", mcp, `[]`); w.Code != 401 {
		t.Fatalf("mcp on commands: %d", w.Code)
	}
	// cards and notifications carry the right owner
	e.xreq("PUT", "/api/x/v1/island/same", mcp, `{"title":"From MCP"}`)
	e.xreq("PUT", "/api/x/v1/island/same", tok, `{"title":"From Demo"}`)
	var ids []string
	for _, c := range cards() {
		ids = append(ids, c.ID)
	}
	if !slices.Contains(ids, "x:orbit-mcp:same") || !slices.Contains(ids, "x:dev.demo:same") {
		t.Fatalf("cards %v", ids)
	}
	// Revoke takes Orbit MCP away only
	e.req("DELETE", "/api/agentlink", local, testKey, "")
	if w := e.xreq("GET", "/api/x/v1/me", mcp, ""); w.Code != 401 {
		t.Fatalf("mcp after revoke: %d", w.Code)
	}
	if w := e.xreq("GET", "/api/x/v1/me", tok, ""); w.Code != 200 {
		t.Fatalf("extension after revoke: %d", w.Code)
	}
}

func TestExtensionNotify(t *testing.T) {
	e := newEnv(t, nil)
	liveCards(t)
	e.phone(t, "android-1")
	tok := connectExt(t, e, `{"id":"dev.demo","name":"Demo","open":"http://127.0.0.1:4100","permissions":["notify","broadcast"]}`, []string{"notify"})
	if w := e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Deployed","body":"orbit\u0007 is live","id":"n1"}`); w.Code != 200 {
		t.Fatalf("notify: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Deployed again","id":"n1","open":"link"}`); w.Code != 200 {
		t.Fatalf("notify again: %d %s", w.Code, w.Body)
	}
	e.srv.feedMu.Lock()
	var mine int
	for _, it := range e.srv.feed {
		if it.From == "x:dev.demo" {
			mine++
			if it.App != "Demo" || it.Key != "n1" || it.Title != "Deployed again" {
				t.Errorf("feed item %+v", it)
			}
		}
	}
	e.srv.feedMu.Unlock()
	if mine != 1 {
		t.Fatalf("feed items: %d", mine)
	}
	e.desk.mu.Lock()
	notes := slices.Clone(e.desk.notes)
	e.desk.mu.Unlock()
	if len(notes) != 2 || notes[0].Device != "Demo" || notes[0].Args != platform.ToastPrefix+"x:dev.demo:n1" || strings.ContainsRune(notes[0].Text, 7) {
		t.Fatalf("toasts %+v", notes)
	}
	// the toast's click: the action, then the manifest's link (and only that link)
	if !e.srv.linkToast("x:dev.demo:n1") {
		t.Fatal("toast not handled")
	}
	e.desk.mu.Lock()
	opened := slices.Clone(e.desk.opened)
	e.desk.mu.Unlock()
	if len(opened) != 1 || opened[0] != "http://127.0.0.1:4100" {
		t.Fatalf("opened %v", opened)
	}
	for _, bad := range []string{`{"title":""}`, `{"title":"x","devices":"everywhere"}`, `{"title":"x","id":"a b"}`, `{"title":"x","open":"file:///etc"}`} {
		if w := e.xreq("POST", "/api/x/v1/notify", tok, bad); w.Code != 400 {
			t.Fatalf("%s: %d", bad, w.Code)
		}
	}
	// all devices with broadcast: an Orbit alert to every paired device, named after the extension
	e.req("PATCH", "/api/extensions/dev.demo", local, testKey, `{"permissions":["notify","broadcast"]}`)
	if w := e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Build finished","devices":"all"}`); w.Code != 200 {
		t.Fatalf("all: %d %s", w.Code, w.Body)
	}
	e.srv.bg.Wait()
	a := ofType(e.inbox(t, "android-1"), model.MsgAlert)
	var b model.AlertBody
	if len(a) == 1 {
		json.Unmarshal(a[0].Body, &b)
	}
	if len(a) != 1 || b.Title != "Demo: Build finished" || b.App != "Demo" || b.Kind != model.AlertApp {
		t.Fatalf("alerts %+v %+v", a, b)
	}
	// 10 a minute
	for range 7 {
		e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"spam"}`)
	}
	if w := e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"one too many"}`); w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d", w.Code)
	}
}

func TestExtensionCards(t *testing.T) {
	e := newEnv(t, nil)
	cards := liveCards(t)
	tok := connectExt(t, e, demoManifest, []string{"island"})
	find := func(id string) *platform.IslandCard {
		for _, c := range cards() {
			if c.ID == id {
				return &c
			}
		}
		return nil
	}
	w := e.xreq("PUT", "/api/x/v1/island/build", tok, `{"title":"Building\u0000 orbit","text":"`+strings.Repeat("y", 200)+`","progress":0,
		"ends":"2030-01-01T10:00:00Z","sticky":true,"accent":"live","buttons":[{"id":"stop","label":"Stop","primary":true}]}`)
	c := find("x:dev.demo:build")
	if w.Code != 200 || c == nil || c.Title != "Demo: Building orbit" || c.Kind != "info" || c.Icon != "puzzle" || len([]rune(c.Text)) != 120 ||
		c.Progress != xtProgressMin || !c.Sticky || c.Accent != "live" || c.Ends.IsZero() || len(c.Buttons) != 1 {
		t.Fatalf("card: %d %s %+v", w.Code, w.Body, c)
	}
	// the same card again: updated in place (one card, same title: the island doesn't announce it again)
	e.xreq("PUT", "/api/x/v1/island/build", tok, `{"title":"Building orbit","text":"step 2","progress":0.5,"icon":"terminal"}`)
	if c = find("x:dev.demo:build"); len(cards()) != 1 || c.Progress != 0.5 || c.Title != "Demo: Building orbit" || c.Icon != "terminal" {
		t.Fatalf("update: %+v", cards())
	}
	// a title that already names the extension isn't named twice
	e.xreq("PUT", "/api/x/v1/island/build", tok, `{"title":"Demo finished","progress":1}`)
	if c = find("x:dev.demo:build"); c.Title != "Demo finished" || c.Progress != 1 {
		t.Fatalf("named title: %+v", c)
	}
	for _, bad := range []string{`{"title":"x","progress":1.2}`, `{"title":"x","progress":-0.1}`, `{"title":"x","ttl":2}`,
		`{"title":"x","accent":"pink"}`, `{"title":"x","ends":"tomorrow"}`, `{"title":""}`,
		`{"title":"x","buttons":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"},{"id":"d","label":"D"}]}`,
		`{"title":"x","buttons":[{"id":"a b","label":"A"}]}`} {
		if w := e.xreq("PUT", "/api/x/v1/island/bad", tok, bad); w.Code != 400 {
			t.Fatalf("%s: %d", bad, w.Code)
		}
	}
	if w := e.xreq("PUT", "/api/x/v1/island/bad.card", tok, `{"title":"x"}`); w.Code != 400 {
		t.Fatalf("bad card id: %d", w.Code)
	}
	// at most 3 showing: the oldest goes
	for _, n := range []string{"a", "b", "c"} {
		e.xreq("PUT", "/api/x/v1/island/"+n, tok, `{"title":"`+n+`"}`)
	}
	if find("x:dev.demo:build") != nil || len(cards()) != 3 {
		t.Fatalf("cards %+v", cards())
	}
	if w := e.xreq("DELETE", "/api/x/v1/island/a", tok, ""); w.Code != 200 || find("x:dev.demo:a") != nil {
		t.Fatalf("delete: %d", w.Code)
	}
	// 30 a minute
	for range 30 {
		e.xreq("PUT", "/api/x/v1/island/c", tok, `{"title":"c"}`)
	}
	if w := e.xreq("PUT", "/api/x/v1/island/c", tok, `{"title":"c"}`); w.Code != 429 {
		t.Fatalf("rate limit: %d", w.Code)
	}
}

// sseReader reads events from an open stream.
type sseReader struct {
	t  *testing.T
	ch chan [2]string
}

func xtOpenStream(t *testing.T, base, tok string) *sseReader {
	t.Helper()
	req, _ := http.NewRequest("GET", base+"/api/x/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("events: %d", resp.StatusCode)
	}
	t.Cleanup(func() { resp.Body.Close() })
	rd := &sseReader{t: t, ch: make(chan [2]string, 32)}
	go func() {
		defer close(rd.ch)
		sc := bufio.NewScanner(resp.Body)
		var typ string
		for sc.Scan() {
			line := sc.Text()
			if v, ok := strings.CutPrefix(line, "event: "); ok {
				typ = v
			} else if v, ok := strings.CutPrefix(line, "data: "); ok {
				rd.ch <- [2]string{typ, v}
			}
		}
	}()
	return rd
}

func (rd *sseReader) next() (string, string) {
	rd.t.Helper()
	select {
	case ev, ok := <-rd.ch:
		if !ok {
			return "", ""
		}
		return ev[0], ev[1]
	case <-time.After(3 * time.Second):
		rd.t.Fatal("no event")
		return "", ""
	}
}

// Events: an action from each source (island button, dismissal, notification, palette / launcher command, voice
// command), then permissions, enabled and removed, with the cards and commands gone at once.
func TestExtensionEventsAndActions(t *testing.T) {
	e := newEnv(t, nil)
	cards := liveCards(t)
	tok := connectExt(t, e, demoManifest, []string{"notify", "island", "commands"})
	ts := httptest.NewServer(e.srv.Handler())
	defer ts.Close()
	put := func(body string) {
		t.Helper()
		if w := e.xreq("PUT", "/api/x/v1/commands", tok, body); w.Code != 200 {
			t.Fatalf("commands: %d %s", w.Code, w.Body)
		}
	}
	put(`[{"id":"new-task","title":"New task","hint":"in Inbox","keywords":["todo","todo"]}]`)
	if w := e.xreq("PUT", "/api/x/v1/commands", tok, `[{"id":"a"}]`); w.Code != 400 {
		t.Fatalf("command without a title: %d", w.Code)
	}
	// not connected yet: a command is refused
	if w := e.req("POST", "/api/extensions/dev.demo/action", local, testKey, `{"source":"command","command":"new-task"}`); w.Code != 409 {
		t.Fatalf("action while not connected: %d", w.Code)
	}
	rd := xtOpenStream(t, ts.URL, tok)
	if typ, data := rd.next(); typ != "hello" || data != `{"enabled":true,"id":"dev.demo","permissions":["notify","island","commands"]}` {
		t.Fatalf("hello: %s %s", typ, data)
	}
	waitUntil(t, func() bool { return e.srv.xtList().Extensions[0].State == "connected" })

	expect := func(what, want string) {
		t.Helper()
		if typ, data := rd.next(); typ != "action" || data != want {
			t.Fatalf("%s: %s %s", what, typ, data)
		}
	}
	e.xreq("PUT", "/api/x/v1/island/deploy", tok, `{"title":"Deploying","buttons":[{"id":"open","label":"Open"}]}`)
	e.srv.cardClicked("x:dev.demo:deploy", "open")
	expect("island button", `{"button":"open","card":"deploy","source":"island"}`)
	e.xreq("PUT", "/api/x/v1/island/deploy", tok, `{"title":"Deploying"}`)
	e.srv.cardClicked("x:dev.demo:deploy", "")
	expect("dismissed", `{"button":"","card":"deploy","source":"island"}`)
	e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Done","id":"n1"}`)
	e.srv.linkToast("x:dev.demo:n1")
	expect("notification", `{"notification":"n1","source":"notification"}`)
	if w := e.req("POST", "/api/extensions/dev.demo/action", local, testKey, `{"source":"command","command":"new-task"}`); w.Code != 200 {
		t.Fatalf("command: %d %s", w.Code, w.Body)
	}
	expect("command", `{"command":"new-task","source":"command"}`)
	if w := e.req("POST", "/api/extensions/dev.demo/action", local, testKey, `{"source":"command","command":"gone"}`); w.Code != 409 {
		t.Fatalf("unknown command: %d", w.Code)
	}
	// voice: "Orbit, new task" finds the command the launcher lists, and runs it the same way
	run, _ := voice.Decide(voice.Rank("new task", e.srv.xtVoiceTargets()))
	if run == nil || run.ID != "ext|dev.demo|new-task" || run.Label != "New task (Demo)" {
		t.Fatalf("voice: %+v", run)
	}
	if text, mine, err := e.srv.xtVoiceRun(run.ID); !mine || err != nil || text != "Sent to Demo" {
		t.Fatalf("voice run: %q %v %v", text, mine, err)
	}
	expect("voice", `{"command":"new-task","source":"command"}`)
	if _, mine, _ := e.srv.xtVoiceRun("intent|pause"); mine {
		t.Fatal("a built-in voice target taken for an extension's")
	}

	// permissions changed → event; the cards go with "island", the commands stay
	e.xreq("PUT", "/api/x/v1/island/keep", tok, `{"title":"Keep"}`)
	e.req("PATCH", "/api/extensions/dev.demo", local, testKey, `{"permissions":["notify","commands"]}`)
	if typ, data := rd.next(); typ != "permissions" || data != `{"permissions":["notify","commands"]}` {
		t.Fatalf("permissions: %s %s", typ, data)
	}
	if len(cards()) != 0 || len(e.srv.xtList().Extensions[0].Commands) != 1 {
		t.Fatalf("after revoking island: cards %+v list %+v", cards(), e.srv.xtList().Extensions[0])
	}
	// disabled → event; commands gone at once (the palette, the launcher and voice lose them)
	e.req("PATCH", "/api/extensions/dev.demo", local, testKey, `{"permissions":["notify","island","commands"]}`)
	rd.next()
	e.xreq("PUT", "/api/x/v1/island/keep", tok, `{"title":"Keep"}`)
	e.req("PATCH", "/api/extensions/dev.demo", local, testKey, `{"enabled":false}`)
	if typ, data := rd.next(); typ != "enabled" || data != `{"enabled":false}` {
		t.Fatalf("enabled: %s %s", typ, data)
	}
	if len(cards()) != 0 || e.srv.xtList().Extensions[0].Commands != nil || len(e.srv.xtVoiceTargets()) != 0 {
		t.Fatalf("after disabling: cards %+v list %+v", cards(), e.srv.xtList().Extensions[0])
	}
	if w := e.req("POST", "/api/extensions/dev.demo/action", local, testKey, `{"source":"command","command":"new-task"}`); w.Code != 409 {
		t.Fatalf("command while disabled: %d", w.Code)
	}

	// delete → removed, stream ends, token dead
	if w := e.req("DELETE", "/api/extensions/dev.demo", local, testKey, ""); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	if typ, _ := rd.next(); typ != "removed" {
		t.Fatalf("removed: %s", typ)
	}
	if typ, _ := rd.next(); typ != "" {
		t.Fatalf("stream still open: %s", typ)
	}
	if w := e.xreq("GET", "/api/x/v1/me", tok, ""); w.Code != 401 {
		t.Fatalf("token after delete: %d", w.Code)
	}
}

// Quiet rules (docs/NOTES.md 6): muted (by the extension's name or the agent it names), gaming mode and the quiet
// hours keep the toast and the card back and answer "quiet"; the entry stays in the list. A pause shows nothing.
func TestExtensionQuiet(t *testing.T) {
	e := newEnv(t, nil)
	cards := liveCards(t)
	tok := connectExt(t, e, demoManifest, []string{"notify", "island"})
	toasts := func() int { e.desk.mu.Lock(); defer e.desk.mu.Unlock(); return len(e.desk.notes) }
	set := func(f func(c *config.Config)) {
		e.cfg.Update(func(c *config.Config) error {
			c.Agents = config.AgentPrefs{}
			c.Privacy.PausedUntil = nil
			f(c)
			return nil
		})
	}
	quiet := func(what, body string, wantUntil bool) {
		t.Helper()
		n := toasts()
		w := e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Hi"`+body+`}`)
		if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, `"quiet":true`) || strings.Contains(b, `"until"`) != wantUntil || toasts() != n {
			t.Fatalf("%s notify: %d %s (toasts %d → %d)", what, w.Code, b, n, toasts())
		}
		w = e.xreq("PUT", "/api/x/v1/island/q", tok, `{"title":"Hi"`+body+`}`)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"quiet":true`) || len(cards()) != 0 {
			t.Fatalf("%s card: %d %s %+v", what, w.Code, w.Body, cards())
		}
	}
	set(func(c *config.Config) { c.Agents.Muted = []string{"Demo"} })
	quiet("muted extension", ``, false)
	set(func(c *config.Config) { c.Agents.Muted = []string{"Codex"} })
	quiet("muted agent", `,"agent":"Codex"`, false)
	until := time.Now().Add(time.Hour)
	set(func(c *config.Config) { c.Agents.Gaming.Until = &until })
	quiet("gaming", ``, true)
	now := e.srv.opt.Now()
	from, to := now.Add(-time.Hour).Format("15:04"), now.Add(time.Hour).Format("15:04")
	set(func(c *config.Config) { c.Agents.Quiet = config.Quiet{Hours: true, From: from, To: to} })
	quiet("quiet hours", ``, true)
	// the entries are still in the list
	e.srv.feedMu.Lock()
	var mine int
	for _, it := range e.srv.feed {
		if it.From == "x:dev.demo" {
			mine++
		}
	}
	e.srv.feedMu.Unlock()
	if mine == 0 {
		t.Fatal("quiet notifications left the list")
	}
	// a pause: nothing pops up (no toast, no card)
	set(func(c *config.Config) {})
	if w := e.req("PUT", "/api/pause", local, testKey, `{"hours":1}`); w.Code != 200 {
		t.Fatalf("pause: %d", w.Code)
	}
	n := toasts()
	e.xreq("POST", "/api/x/v1/notify", tok, `{"title":"Hi"}`)
	e.xreq("PUT", "/api/x/v1/island/q", tok, `{"title":"Hi"}`)
	if toasts() != n || len(cards()) != 0 {
		t.Fatalf("paused: toasts %d → %d, cards %+v", n, toasts(), cards())
	}
	// nothing quiet: shown
	e.req("DELETE", "/api/pause", local, testKey, "")
	set(func(c *config.Config) {})
	if w := e.xreq("PUT", "/api/x/v1/island/q", tok, `{"title":"Hi"}`); strings.Contains(w.Body.String(), "quiet") || len(cards()) != 1 {
		t.Fatalf("not quiet: %s %+v", w.Body, cards())
	}
}

// Add manually: a pasted manifest, installed enabled with what it asks for; the token comes back once and a new one
// kills it.
func TestExtensionAddManually(t *testing.T) {
	e := newEnv(t, nil)
	if w := e.req("POST", "/api/extensions/add", local, testKey, `{"manifest":{"id":"dev.svc","name":"Svc","run":{"command":"svc"}}}`); w.Code != 400 {
		t.Fatalf("run: %d", w.Code)
	}
	w := e.req("POST", "/api/extensions/add", local, testKey, `{"manifest":{"id":"dev.svc","name":"Svc","permissions":["devices","notes"],"icon":"data:nope","open":"file:///x"}}`)
	if w.Code != 400 {
		t.Fatalf("file link: %d", w.Code)
	}
	w = e.req("POST", "/api/extensions/add", local, testKey, `{"manifest":{"id":"dev.svc","name":"Svc","permissions":["devices","notes"],"icon":"data:nope"}}`)
	var out struct {
		Extension xtView
		Token     string
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || out.Extension.Kind != "service" || !out.Extension.Enabled || out.Extension.Icon != "puzzle" ||
		strings.Join(out.Extension.Permissions, ",") != "devices" || !strings.HasPrefix(out.Token, "orbx_") {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("GET", "/api/x/v1/devices", out.Token, ""); w.Code != 200 {
		t.Fatalf("devices: %d %s", w.Code, w.Body)
	}
	w = e.req("POST", "/api/extensions/dev.svc/token", local, testKey, "")
	var nt struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &nt)
	if w.Code != 200 || nt.Token == out.Token {
		t.Fatalf("new token: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("GET", "/api/x/v1/me", out.Token, ""); w.Code != 401 {
		t.Fatalf("old token: %d", w.Code)
	}
	if w := e.xreq("GET", "/api/x/v1/me", nt.Token, ""); w.Code != 200 {
		t.Fatalf("new token: %d", w.Code)
	}
}

// The config keeps at most 32 valid extensions and drops broken and reserved ones.
func TestExtensionConfigNormalise(t *testing.T) {
	var list config.Extensions
	hash := strings.Repeat("ab", 32)
	for i := range 40 {
		id := "dev.x" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		list = append(list, config.Extension{ID: id, Kind: "service", Enabled: true, Token: hash,
			Manifest: config.Manifest{ID: id, Name: "X", Permissions: []string{"notify"}}, Permissions: []string{"notify", "island"}})
	}
	list = append(list[:1], append(config.Extensions{{ID: "orbit.x", Kind: "service", Token: hash, Manifest: config.Manifest{ID: "orbit.x", Name: "T"}}}, list[1:]...)...)
	st := config.Memory(config.Config{Extensions: list})
	got := st.Get().Extensions
	if len(got) != config.MaxExtensions || got[1].ID == "orbit.x" || strings.Join(got[0].Permissions, ",") != "notify" {
		t.Fatalf("normalised: %d %+v", len(got), got[:2])
	}
}
