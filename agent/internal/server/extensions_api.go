// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"orbit/internal/auth"
	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/platform"
)

// The extensions' own API, /api/x/v1 (docs/EXTENSIONS.md 4, 5): loopback only, never from a web page (no Origin),
// a bearer token per extension. The paths it shares with Orbit's MCP server (agentlink.go) — connect, me, notify,
// island — go to the extension when the connect body names an extension id or the token is an extension's
// (xtSplit); everything else about Orbit MCP is unchanged.

// Rate limits per extension and minute (EXTENSIONS 5); connect requests per minute from every extension together.
const (
	xtRateNotify   = 10
	xtRateIsland   = 30
	xtRateCommands = 60
	xtRateConnect  = 10
)

var (
	xtButtonRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	xtItemRe   = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)
)

// xtRoutes are the routes only extensions use; connect, me, notify and island come through agentlink.go's routes.
func (s *Server) xtRoutes() {
	m := s.mux
	m.Handle("PUT /api/x/v1/commands", s.xtAuth(config.ExtPermCommands, true, s.xtPutCommands))
	m.Handle("GET /api/x/v1/devices", s.xtAuth(config.ExtPermDevices, true, s.xtDevices))
	m.Handle("GET /api/x/v1/events", s.xtAuth("", false, s.xtEvents))
}

type xtHandler func(w http.ResponseWriter, r *http.Request, e config.Extension)

// xtAuth resolves the extension by its token (loopback, no browser: linkGuard); enabled: a disabled one gets 403;
// perm "" = none needed. A wrong token gets 401 after the failure delay, counted with Orbit MCP's.
func (s *Server) xtAuth(perm string, enabled bool, h xtHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !linkGuard(w, r) {
			return
		}
		e, found := s.xtByToken(bearer(r))
		if !found {
			s.opt.Sleep(failDelay)
			if n := s.fails.Add("x:loopback", s.opt.Now()); n == maxFails {
				logf("extensions: %d requests with a wrong token in a minute", n)
			}
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !s.featureOn("extensions") { // extensions turned off here (PROTOCOL 48.5)
			writeErr(w, http.StatusForbidden, "module off")
			return
		}
		if !s.featureRoute(w, r) { // and what the route belongs to (Orbit Notes, AI agents)
			return
		}
		xtServe(w, r, e, perm, enabled, h)
	})
}

func xtServe(w http.ResponseWriter, r *http.Request, e config.Extension, perm string, enabled bool, h xtHandler) {
	if enabled && !e.Enabled {
		writeErr(w, http.StatusForbidden, "extension disabled")
		return
	}
	if perm != "" && !e.Has(perm) {
		writeErr(w, http.StatusForbidden, "permission \""+perm+"\" not granted")
		return
	}
	h(w, r, e)
}

// xtSplit serves a path extensions share with Orbit MCP: a request whose token is an extension's goes to h (with
// linkGuard: from another machine or a web page it gets 403; perm and enabled as in xtAuth), every other one to link,
// unchanged.
func (s *Server) xtSplit(perm string, enabled bool, h xtHandler, link http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e, found := s.xtByToken(bearer(r)); found {
			if !s.featureOn("extensions") { // extensions turned off here (PROTOCOL 48.5)
				writeErr(w, http.StatusForbidden, "module off")
				return
			}
			if !s.featureRoute(w, r) { // and what the route belongs to (Orbit Notes, AI agents)
				return
			}
			if linkGuard(w, r) {
				xtServe(w, r, e, perm, enabled, h)
			}
			return
		}
		link.ServeHTTP(w, r)
	})
}

// xtRate counts a call of kind against limit per minute; false = 429 written.
func (s *Server) xtRate(w http.ResponseWriter, id, kind string, limit int) bool {
	now := s.opt.Now()
	x := s.xt()
	x.mu.Lock()
	l := x.liveLocked(id)
	if l.rate == nil {
		l.rate = map[string][]time.Time{}
	}
	hits := slices.DeleteFunc(l.rate[kind], func(t time.Time) bool { return now.Sub(t) >= time.Minute })
	okay := len(hits) < limit
	wait := time.Duration(0)
	if okay {
		hits = append(hits, now)
	} else {
		wait = time.Minute - now.Sub(hits[0])
	}
	l.rate[kind] = hits
	x.mu.Unlock()
	if !okay {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
		writeErr(w, http.StatusTooManyRequests, "too many requests — at most "+strconv.Itoa(limit)+" a minute")
	}
	return okay
}

// ---- connect flow (EXTENSIONS 4) --------------------------------------------------------------------------

// xtConnectBody reads POST /api/x/v1/connect's body for linkConnect, which has already checked loopback, no
// browser, X-Orbit-Extension and the same OS user: a manifest with an "id" (other than Orbit MCP's) is an extension
// asking; anything else is Orbit MCP. done = the answer is written (an extension's request, or a body too large).
func (s *Server) xtConnectBody(w http.ResponseWriter, r *http.Request) (done bool) {
	body, err := io.ReadAll(http.MaxBytesReader(baseWriter(w), r.Body, maxBody))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "request too large")
		return true
	}
	var probe struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(body, &probe) != nil || probe.ID == "" || probe.ID == linkID {
		return false
	}
	var m config.Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return true
	}
	s.xtConnect(w, m)
	return true
}

// xtConnect: an extension's POST /api/x/v1/connect (its manifest) → 202 {request, poll, expiresIn}.
func (s *Server) xtConnect(w http.ResponseWriter, m config.Manifest) {
	m, err := config.NormalizeManifest(m)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	now := s.now()
	poll := auth.NewToken()
	rq := &xtRequest{id: config.RandomHex(8), poll: auth.HashToken(poll), manifest: m, at: now, exp: now.Add(xtRequestTTL),
		state: "pending"}
	x := s.xt()
	var drop []string
	x.mu.Lock()
	x.connect = slices.DeleteFunc(x.connect, func(t time.Time) bool { return now.Sub(t) >= time.Minute })
	if len(x.connect) >= xtRateConnect {
		x.mu.Unlock()
		w.Header().Set("Retry-After", "60")
		writeErr(w, http.StatusTooManyRequests, "too many connect requests — try again in a minute")
		return
	}
	x.connect = append(x.connect, now)
	x.pruneLocked(now)
	x.pending = slices.DeleteFunc(x.pending, func(o *xtRequest) bool { // the same id asking again replaces it
		if o.manifest.ID == m.ID && o.state == "pending" {
			drop = append(drop, o.id)
			return true
		}
		return false
	})
	x.pending = append(x.pending, rq)
	pendingN := func() (n int) {
		for _, o := range x.pending {
			if o.state == "pending" {
				n++
			}
		}
		return n
	}
	for pendingN() > xtMaxPending { // the oldest pending request goes
		i := slices.IndexFunc(x.pending, func(o *xtRequest) bool { return o.state == "pending" })
		drop = append(drop, x.pending[i].id)
		x.pending = slices.Delete(x.pending, i, i+1)
	}
	for len(x.pending) > xtMaxRequests { // answered ones nobody collected
		drop = append(drop, x.pending[0].id)
		x.pending = x.pending[1:]
	}
	x.mu.Unlock()
	for _, id := range drop {
		s.HideCard(xtConnectCard(id))
	}
	logf("extensions: %s asks to connect", m.ID)
	s.ShowCard(platform.IslandCard{ID: xtConnectCard(rq.id), Kind: "info", Icon: islandIcon(m.Icon), Title: m.Name,
		Text: "wants to connect to Orbit", Sticky: true, Until: time.Now().Add(xtRequestTTL),
		Buttons: []platform.IslandButton{{ID: "review", Label: "Review", Primary: true}, {ID: "deny", Label: "Deny"}}},
		func(button string) {
			switch button {
			case "review": // the permissions are switches: the person answers in Settings → Extensions
				s.Show(SheetIntent("settings", "extensions"))
			case "deny":
				if err := s.xtAnswer(rq.id, false, nil); err != nil {
					logf("extensions: deny: %v", err)
				}
			}
		})
	s.xtChanged()
	time.AfterFunc(xtRequestTTL+time.Second, s.xtChanged) // the dashboard drops it when it expires
	writeJSON(w, http.StatusAccepted, map[string]any{"request": rq.id, "poll": poll, "expiresIn": int(xtRequestTTL.Seconds())})
}

// xtPoll answers GET /api/x/v1/connect/{request} for an extension's request (linkPoll asks first, after linkGuard):
// 202 pending, 200 allowed + token (once), 403 denied. false = not an extension's request (unknown, expired or
// collected: Orbit MCP's answer, 404, follows).
func (s *Server) xtPoll(w http.ResponseWriter, r *http.Request) bool {
	id := r.PathValue("request")
	x := s.xt()
	x.mu.Lock()
	x.pruneLocked(s.now())
	i := slices.IndexFunc(x.pending, func(rq *xtRequest) bool { return rq.id == id })
	if i < 0 {
		x.mu.Unlock()
		return false
	}
	var rq xtRequest
	found := subtleEq(x.pending[i].poll, auth.HashToken(bearer(r)))
	if found {
		rq = *x.pending[i]
		if rq.state == "allowed" {
			x.pending = slices.Delete(x.pending, i, i+1)
		}
	}
	x.mu.Unlock()
	switch {
	case !found:
		s.opt.Sleep(failDelay)
		writeErr(w, http.StatusNotFound, "unknown or expired request")
	case rq.state == "allowed":
		writeJSON(w, http.StatusOK, map[string]string{"state": "allowed", "id": rq.manifest.ID, "token": rq.token})
	case rq.state == "denied":
		writeJSON(w, http.StatusForbidden, map[string]string{"state": "denied"})
	default:
		writeJSON(w, http.StatusAccepted, map[string]string{"state": "pending"})
	}
	return true
}

// ---- extension API (EXTENSIONS 5) -------------------------------------------------------------------------

func (s *Server) xtMe(w http.ResponseWriter, r *http.Request, e config.Extension) {
	cfg := s.cfg.Get()
	writeJSON(w, http.StatusOK, map[string]any{"id": e.ID, "name": e.Manifest.Name, "version": e.Manifest.Version,
		"kind": config.ExtService, "enabled": e.Enabled, "permissions": nonNil(e.Permissions),
		"orbit": map[string]string{"version": s.opt.Version, "device": cfg.ID, "name": cfg.Name}})
}

func (s *Server) xtDevices(w http.ResponseWriter, r *http.Request, e config.Extension) {
	type battery struct {
		Level    int  `json:"level"`
		Charging bool `json:"charging"`
	}
	type dev struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		Kind    string   `json:"kind"`
		Online  bool     `json:"online"`
		Battery *battery `json:"battery,omitempty"`
	}
	out := []dev{}
	if s.reg != nil {
		for _, d := range s.reg.Snapshot(false) {
			if d.Hidden || slices.ContainsFunc(out, func(o dev) bool { return o.ID == d.ID }) {
				continue
			}
			v := dev{ID: d.ID, Name: d.Name, Kind: d.Kind, Online: d.Online}
			if d.Battery != nil {
				v.Battery = &battery{Level: d.Battery.Level, Charging: d.Battery.Charging}
			}
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// xtNotify: POST /api/x/v1/notify {title, body?, id?, open?, devices?, agent?} → a system notification and an entry
// in the list; devices "all" (needs "broadcast") also sends an Orbit alert to every paired PC and phone. In the
// agents' quiet time, gaming mode, or when the extension (or the agent it names) is muted, only the entry in the
// list: the answer says "quiet" (agentquiet.go).
func (s *Server) xtNotify(w http.ResponseWriter, r *http.Request, e config.Extension) {
	var in struct {
		Agent   string `json:"agent"` // the agent behind the extension, as its messages name it (for muting)
		Title   string `json:"title"`
		Body    string `json:"body"`
		ID      string `json:"id"`
		Open    string `json:"open"`
		Devices string `json:"devices"`
	}
	if !decode(w, r, &in) {
		return
	}
	title, body := platform.CleanDisplay(in.Title, 80), platform.CleanDisplay(in.Body, 300)
	switch {
	case title == "":
		writeErr(w, http.StatusBadRequest, "title is required")
		return
	case in.ID != "" && !xtItemRe.MatchString(in.ID):
		writeErr(w, http.StatusBadRequest, "id must be 1–64 characters of A–Z, a–z, 0–9, _ . : -")
		return
	case in.Open != "" && in.Open != "list" && in.Open != "panel" && in.Open != "link":
		writeErr(w, http.StatusBadRequest, `open must be "list" or "link"`)
		return
	case in.Open == "link" && e.Manifest.Open == "":
		writeErr(w, http.StatusBadRequest, `open "link" needs "open" in the manifest`)
		return
	case in.Devices != "" && in.Devices != "here" && in.Devices != "all":
		writeErr(w, http.StatusBadRequest, `devices must be "here" or "all"`)
		return
	case in.Devices == "all" && !e.Has(config.ExtPermBroadcast):
		writeErr(w, http.StatusForbidden, "permission \""+config.ExtPermBroadcast+"\" not granted")
		return
	}
	if !s.xtRate(w, e.ID, "notify", xtRateNotify) {
		return
	}
	nid := in.ID
	if nid == "" {
		nid = config.RandomHex(6)
	}
	open := ""
	if in.Open == "link" {
		open = "link"
	}
	x := s.xt()
	x.mu.Lock()
	l := x.liveLocked(e.ID)
	if l.notifs == nil {
		l.notifs = map[string]string{}
	}
	if _, seen := l.notifs[nid]; !seen {
		l.notifOrder = append(l.notifOrder, nid)
	}
	l.notifs[nid] = open
	for len(l.notifOrder) > xtMaxNotifs {
		delete(l.notifs, l.notifOrder[0])
		l.notifOrder = l.notifOrder[1:]
	}
	x.mu.Unlock()
	name := e.Manifest.Name
	it := s.addFeed(model.Msg{From: "x:" + e.ID, FromName: name, Time: s.now()},
		model.NotificationBody{Key: nid, App: name, Title: title, Text: body})
	s.events.PublishLocal("notify", it)
	hushed, _, until := s.agentHush(cleanText(in.Agent, 60), name, s.opt.Now())
	if on, _ := s.focusOn(); !on && !hushed { // quiet during focus; s.notify keeps a pause and Do Not Disturb
		s.notify(platform.Note{Device: name, Title: title, Text: body, Args: platform.ToastPrefix + "x:" + e.ID + ":" + nid})
	}
	if in.Devices == "all" && !hushed { // other PCs and phones show it as "<this PC>: <extension>: <title>"
		s.send(s.newMsg(model.MsgAlert, model.MsgToAll, model.AlertBody{Title: agentAlertTitle(name, title), Text: body,
			DeviceID: s.cfg.ID(), Kind: model.AlertApp, App: name})) // an app-like notification: "In Orbit only" applies (PROTOCOL 33)
	}
	s.okQuiet(w, hushed, until)
}

// xtToast handles "orbit:x:<ext>:<notification>" toast clicks on an extension's notification: the extension gets
// the action, and the manifest's link opens (open "link") or the notification list. false = not an extension's.
func (s *Server) xtToast(rest string) bool {
	rest, isX := strings.CutPrefix(rest, "x:")
	if !isX {
		return false
	}
	id, nid, _ := strings.Cut(rest, ":")
	e, found := s.cfg.Get().Extension(id)
	if !found {
		return false
	}
	if !e.Enabled || !xtItemRe.MatchString(nid) {
		return true
	}
	x := s.xt()
	x.mu.Lock()
	open := ""
	if l := x.live[id]; l != nil {
		open = l.notifs[nid]
	}
	x.mu.Unlock()
	s.xtSend(id, "action", map[string]string{"source": "notification", "notification": nid})
	if open == "link" && config.ExtOpenLink(e.Manifest.Open) && !s.opt.Demo {
		if err := s.opt.Desktop.OpenURL(e.Manifest.Open); err != nil {
			logf("extensions: open %s: %v", id, err)
		}
		return true
	}
	s.Show(IntentNotifs)
	return true
}

type xtButton struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Primary bool   `json:"primary,omitempty"`
}

// cleanButtons checks ids (unique, [A-Za-z0-9_-]{1,32}) and cuts labels to 24.
func cleanButtons(in []xtButton, max int) ([]xtButton, error) {
	if len(in) > max {
		return nil, errors.New("at most " + strconv.Itoa(max) + " buttons")
	}
	out := make([]xtButton, 0, len(in))
	for _, b := range in {
		if !xtButtonRe.MatchString(b.ID) {
			return nil, errors.New("a button id must be 1–32 characters of A–Z, a–z, 0–9, _ -")
		}
		if slices.ContainsFunc(out, func(o xtButton) bool { return o.ID == b.ID }) {
			return nil, errors.New("button " + b.ID + " twice")
		}
		label := platform.CleanDisplay(b.Label, 24)
		if label == "" {
			return nil, errors.New("button " + b.ID + " has no label")
		}
		out = append(out, xtButton{ID: b.ID, Label: label, Primary: b.Primary})
	}
	return out, nil
}

// islandIcon: the island draws icon names only; a data: icon (or none) falls back to "puzzle".
func islandIcon(i string) string {
	if config.ValidIconName(i) {
		return i
	}
	return "puzzle"
}

func xtCardID(ext, card string) string { return "x:" + ext + ":" + card }

// xtCardTitle is a card's first line: the extension's name in front of its title (so nobody takes it for Orbit's
// own card), unless the title already starts with it.
func xtCardTitle(name, title string) string {
	return platform.CleanDisplay(agentAlertTitle(name, title), 80)
}

// xtProgressMin is what progress 0 becomes: the island draws no bar for 0 (platform.cardProgress), and an
// extension that says 0 wants an empty bar.
const xtProgressMin = 0.001

// xtPutCard: PUT /api/x/v1/island/{card}. The same card again updates it in place (the island only announces a card
// whose title changed). Hushed like xtNotify: no card, and the answer says "quiet".
func (s *Server) xtPutCard(w http.ResponseWriter, r *http.Request, e config.Extension) {
	card := r.PathValue("card")
	var in struct {
		Agent    string     `json:"agent"` // as in xtNotify
		Title    string     `json:"title"`
		Text     string     `json:"text"`
		Icon     string     `json:"icon"`
		Accent   string     `json:"accent"`
		TTL      *int       `json:"ttl"`
		Ends     string     `json:"ends"`
		Sticky   bool       `json:"sticky"`
		Progress *float64   `json:"progress"`
		Buttons  []xtButton `json:"buttons"`
	}
	if !linkCardRe.MatchString(card) {
		writeErr(w, http.StatusBadRequest, "card must be 1–40 characters of A–Z, a–z, 0–9, _ -")
		return
	}
	if !decode(w, r, &in) {
		return
	}
	title := platform.CleanDisplay(in.Title, 60)
	ttl := 600
	if in.TTL != nil {
		ttl = *in.TTL
	}
	var ends time.Time
	var err error
	if in.Ends != "" {
		ends, err = time.Parse(time.RFC3339, in.Ends)
	}
	buttons, berr := cleanButtons(in.Buttons, 3)
	switch {
	case title == "":
		writeErr(w, http.StatusBadRequest, "title is required")
		return
	case in.Accent != "" && in.Accent != "live" && in.Accent != "warn" && in.Accent != "bad":
		writeErr(w, http.StatusBadRequest, `accent must be "", "live", "warn" or "bad"`)
		return
	case ttl < 5 || ttl > 86400:
		writeErr(w, http.StatusBadRequest, "ttl must be 5–86400 seconds")
		return
	case err != nil:
		writeErr(w, http.StatusBadRequest, "ends must be an RFC 3339 time")
		return
	case in.Progress != nil && !(*in.Progress >= 0 && *in.Progress <= 1):
		writeErr(w, http.StatusBadRequest, "progress must be 0–1")
		return
	case berr != nil:
		writeErr(w, http.StatusBadRequest, "buttons: "+berr.Error())
		return
	}
	if !s.xtRate(w, e.ID, "island", xtRateIsland) {
		return
	}
	if hushed, _, until := s.agentHush(cleanText(in.Agent, 60), e.Manifest.Name, s.opt.Now()); hushed {
		s.okQuiet(w, true, until)
		return
	}
	icon := islandIcon(e.Manifest.Icon)
	if config.ValidIconName(in.Icon) {
		icon = in.Icon
	}
	until := time.Now().Add(time.Duration(ttl) * time.Second) // the island's clock
	c := platform.IslandCard{ID: xtCardID(e.ID, card), Kind: "info", Icon: icon, Title: xtCardTitle(e.Manifest.Name, title),
		Text: platform.CleanDisplay(in.Text, 120), Accent: in.Accent, Until: until, Ends: ends, Sticky: in.Sticky}
	if in.Progress != nil {
		c.Progress = max(*in.Progress, xtProgressMin)
	}
	for _, b := range buttons {
		c.Buttons = append(c.Buttons, platform.IslandButton{ID: b.ID, Label: b.Label, Primary: b.Primary})
	}
	x := s.xt()
	var drop []string
	x.mu.Lock()
	l := x.liveLocked(e.ID)
	now := time.Now()
	l.cards = slices.DeleteFunc(l.cards, func(o xtCardRef) bool { return o.name == card || !now.Before(o.until) })
	l.cards = append(l.cards, xtCardRef{name: card, until: until})
	for len(l.cards) > xtMaxCards {
		drop = append(drop, l.cards[0].name)
		l.cards = l.cards[1:]
	}
	x.mu.Unlock()
	for _, d := range drop {
		s.HideCard(xtCardID(e.ID, d))
	}
	id := e.ID
	s.ShowCard(c, func(button string) { // a button only ever tells the extension: Orbit opens nothing for it
		x.mu.Lock()
		if l := x.live[id]; l != nil {
			l.cards = slices.DeleteFunc(l.cards, func(o xtCardRef) bool { return o.name == card })
		}
		x.mu.Unlock()
		s.xtSend(id, "action", map[string]string{"source": "island", "card": card, "button": button})
	})
	ok(w)
}

// xtDeleteCard: DELETE /api/x/v1/island/{card}.
func (s *Server) xtDeleteCard(w http.ResponseWriter, r *http.Request, e config.Extension) {
	card := r.PathValue("card")
	if !linkCardRe.MatchString(card) {
		writeErr(w, http.StatusBadRequest, "card must be 1–40 characters of A–Z, a–z, 0–9, _ -")
		return
	}
	x := s.xt()
	x.mu.Lock()
	if l := x.live[e.ID]; l != nil {
		l.cards = slices.DeleteFunc(l.cards, func(o xtCardRef) bool { return o.name == card })
	}
	x.mu.Unlock()
	s.HideCard(xtCardID(e.ID, card))
	ok(w)
}

// ---- commands ---------------------------------------------------------------------------------------------

type xtCommand struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Hint     string   `json:"hint"`
	Icon     string   `json:"icon"`
	Keywords []string `json:"keywords"`
}

func cleanCommands(in []xtCommand) ([]xtCommand, error) {
	if len(in) > 50 {
		return nil, errors.New("at most 50 commands")
	}
	out := make([]xtCommand, 0, len(in))
	for _, c := range in {
		if !xtItemRe.MatchString(c.ID) {
			return nil, errors.New("a command id must be 1–64 characters of A–Z, a–z, 0–9, _ . : -")
		}
		if slices.ContainsFunc(out, func(o xtCommand) bool { return o.ID == c.ID }) {
			return nil, errors.New("command " + c.ID + " twice")
		}
		nc := xtCommand{ID: c.ID, Title: platform.CleanDisplay(c.Title, 60), Hint: platform.CleanDisplay(c.Hint, 80),
			Keywords: []string{}}
		if config.ValidIconName(c.Icon) {
			nc.Icon = c.Icon
		}
		if nc.Title == "" {
			return nil, errors.New("command " + c.ID + " has no title")
		}
		for _, k := range c.Keywords {
			if k = platform.CleanDisplay(k, 40); k != "" && len(nc.Keywords) < 16 && !slices.Contains(nc.Keywords, k) {
				nc.Keywords = append(nc.Keywords, k)
			}
		}
		out = append(out, nc)
	}
	return out, nil
}

// xtPutCommands: PUT /api/x/v1/commands [{id, title, hint?, icon?, keywords?}] → {"ok"}: replaces the list (in
// memory: send it again after connecting).
func (s *Server) xtPutCommands(w http.ResponseWriter, r *http.Request, e config.Extension) {
	var in []xtCommand
	if !decode(w, r, &in) {
		return
	}
	cmds, err := cleanCommands(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.xtRate(w, e.ID, "commands", xtRateCommands) {
		return
	}
	x := s.xt()
	x.mu.Lock()
	x.liveLocked(e.ID).commands = cmds
	x.mu.Unlock()
	s.xtChanged()
	ok(w)
}

// ---- event stream -----------------------------------------------------------------------------------------

// xtEvents: GET /api/x/v1/events — one stream per extension (a new one ends the old).
func (s *Server) xtEvents(w http.ResponseWriter, r *http.Request, e config.Extension) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	_ = rc.SetReadDeadline(time.Time{})
	st := &xtStream{ch: make(chan Event, eventBuffer), done: make(chan struct{})}
	x := s.xt()
	x.mu.Lock()
	l := x.liveLocked(e.ID)
	if l.stream != nil {
		l.stream.end()
	}
	l.stream, l.connectedAt = st, s.now()
	x.mu.Unlock()
	s.xtChanged()
	defer func() {
		x.mu.Lock()
		if l := x.live[e.ID]; l != nil && l.stream == st {
			l.stream, l.connectedAt = nil, time.Time{}
		}
		x.mu.Unlock()
		st.end()
		s.xtChanged()
	}()
	write := func(ev Event) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(eventWriteWait))
		if writeEvent(w, ev) != nil {
			return false
		}
		return rc.Flush() == nil
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if !write(Event{Type: "hello", Data: map[string]any{"id": e.ID, "enabled": e.Enabled, "permissions": nonNil(e.Permissions)}}) {
		return
	}
	tick := time.NewTicker(eventKeepAlive)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-st.done:
			for { // what was queued before the end ("removed")
				select {
				case ev := <-st.ch:
					if !write(ev) {
						return
					}
				default:
					return
				}
			}
		case ev := <-st.ch:
			if !write(ev) {
				return
			}
		case <-tick.C:
			_ = rc.SetWriteDeadline(time.Now().Add(eventWriteWait))
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func subtleEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
