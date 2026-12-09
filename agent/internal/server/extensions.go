// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"orbit/internal/auth"
	"orbit/internal/config"
	"orbit/internal/voice"
)

// Orbit Extensions (docs/EXTENSIONS.md): other programs on this PC — a script, a build tool, a timer, somebody's
// open-source app — that the user allowed put notifications, island cards and commands into Orbit and hear back what
// the user clicks. Orbit runs none of them and adds nothing to its own size: each one runs by itself and talks to
// /api/x/v1 over loopback. This file holds the state, the dashboard API (/api/extensions, EXTENSIONS 6) and what the
// launcher and voice commands see; extensions_api.go is the extensions' own API (EXTENSIONS 4–5), which shares
// /api/x/v1 with Orbit's MCP server (agentlink.go): the connect body and the token say which one a request is for.

const (
	xtTokenPrefix  = "orbx_" // the same prefix as Orbit MCP's token; the stored hash says whose a token is
	xtRequestTTL   = 5 * time.Minute
	xtMaxPending   = 4  // pending connect requests (oldest dropped)
	xtMaxRequests  = 16 // pending + answered requests waiting for their poll
	xtMaxCards     = 3  // island cards per extension (oldest goes)
	xtPublishDelay = 250 * time.Millisecond
	xtMaxNotifs    = 64 // remembered notification ids per extension (their "open")
)

type xtState struct {
	mu      sync.Mutex
	pending []*xtRequest
	live    map[string]*xtLive
	connect []time.Time // connect requests in the last minute
	pubT    *time.Timer
}

// xtRequest is a connect request (EXTENSIONS 4).
type xtRequest struct {
	id       string
	poll     string // SHA-256 of the poll secret
	manifest config.Manifest
	at, exp  time.Time
	state    string // pending | answering | allowed | denied
	token    string // allowed: the new token, handed out once
}

// xtLive is what an extension put into Orbit; it lives in memory only.
type xtLive struct {
	commands    []xtCommand
	stream      *xtStream
	connectedAt time.Time
	cards       []xtCardRef
	rate        map[string][]time.Time
	notifs      map[string]string // notification id → "" (the notification list) | "link"
	notifOrder  []string
}

type xtCardRef struct {
	name  string
	until time.Time
}

type xtStream struct {
	ch   chan Event
	done chan struct{}
	once sync.Once
}

func (st *xtStream) end() { st.once.Do(func() { close(st.done) }) }

var xtOf sync.Map // *Server → *xtState

func (s *Server) xt() *xtState {
	v, _ := xtOf.LoadOrStore(s, &xtState{})
	return v.(*xtState)
}

// liveLocked is id's live state, created on first use. Caller holds x.mu.
func (x *xtState) liveLocked(id string) *xtLive {
	if x.live == nil {
		x.live = map[string]*xtLive{}
	}
	l := x.live[id]
	if l == nil {
		l = &xtLive{}
		x.live[id] = l
	}
	return l
}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		m, local := s.mux, s.localOnly
		m.Handle("GET /api/extensions", local(s.getExtensions))
		m.Handle("POST /api/extensions/add", local(s.addExtension))
		m.Handle("POST /api/extensions/{a}/{b}", local(s.postExtensionSub)) // pending/{request}, {id}/token|action
		m.Handle("PATCH /api/extensions/{id}", local(s.patchExtension))
		m.Handle("DELETE /api/extensions/{id}", local(s.deleteExtension))
		s.xtRoutes()
		s.cfg.Watch(s.xtConfig)
	})
	snapshotParts = append(snapshotParts, func(s *Server, r *http.Request, snap map[string]any) {
		if p := peerOf(r); p != nil && p.Local {
			snap["extensions"] = s.xtList()
		}
	})
}

// ---- views ------------------------------------------------------------------------------------------------

type xtView struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Version     string      `json:"version"`
	Description string      `json:"description"`
	Author      string      `json:"author"`
	Homepage    string      `json:"homepage,omitempty"`
	Icon        string      `json:"icon"`
	Open        string      `json:"open,omitempty"`
	Kind        string      `json:"kind"`
	Enabled     bool        `json:"enabled"`
	Asked       []string    `json:"asked"`
	Permissions []string    `json:"permissions"`
	State       string      `json:"state"` // connected | idle | off
	ConnectedAt *time.Time  `json:"connectedAt,omitempty"`
	Commands    []xtCommand `json:"commands,omitempty"`
	Cards       int         `json:"cards,omitempty"` // island cards showing now
	AddedAt     time.Time   `json:"addedAt"`
}

type xtPendingView struct {
	Request  string          `json:"request"`
	Manifest config.Manifest `json:"manifest"`
	At       time.Time       `json:"at"`
}

type xtListView struct {
	Extensions []xtView        `json:"extensions"`
	Pending    []xtPendingView `json:"pending"`
}

func (s *Server) xtView(e config.Extension) xtView {
	m := e.Manifest
	v := xtView{ID: e.ID, Name: m.Name, Version: m.Version, Description: m.Description, Author: m.Author,
		Homepage: m.Homepage, Icon: m.Icon, Open: m.Open, Kind: config.ExtService, Enabled: e.Enabled,
		Asked: nonNil(slices.Clone(m.Permissions)), Permissions: nonNil(slices.Clone(e.Permissions)), AddedAt: e.AddedAt}
	if v.Icon == "" {
		v.Icon = "puzzle"
	}
	x := s.xt()
	now := time.Now()
	x.mu.Lock()
	l := x.live[e.ID]
	streaming := l != nil && l.stream != nil
	if streaming {
		t := l.connectedAt.UTC()
		v.ConnectedAt = &t
	}
	if l != nil && e.Enabled {
		if e.Has(config.ExtPermCommands) && len(l.commands) > 0 {
			v.Commands = slices.Clone(l.commands)
		}
		for _, c := range l.cards {
			if now.Before(c.until) {
				v.Cards++
			}
		}
	}
	x.mu.Unlock()
	switch {
	case !e.Enabled:
		v.State = "off"
	case streaming:
		v.State = "connected"
	default:
		v.State = "idle"
	}
	return v
}

// xtList is GET /api/extensions and the dashboard's "extensions" event.
func (s *Server) xtList() xtListView {
	cfg := s.cfg.Get()
	out := xtListView{Extensions: []xtView{}, Pending: []xtPendingView{}}
	for _, e := range cfg.Extensions {
		out.Extensions = append(out.Extensions, s.xtView(e))
	}
	x := s.xt()
	now := s.now()
	x.mu.Lock()
	x.pruneLocked(now)
	for _, rq := range x.pending {
		if rq.state == "pending" {
			m := rq.manifest
			m.Permissions = slices.Clone(m.Permissions)
			out.Pending = append(out.Pending, xtPendingView{Request: rq.id, Manifest: m, At: rq.at})
		}
	}
	x.mu.Unlock()
	return out
}

// xtChanged sends the dashboard the new list, at most every 250 ms.
func (s *Server) xtChanged() {
	x := s.xt()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.pubT != nil {
		return
	}
	x.pubT = time.AfterFunc(xtPublishDelay, func() {
		x.mu.Lock()
		x.pubT = nil
		x.mu.Unlock()
		s.events.PublishLocal("extensions", s.xtList())
	})
}

// ---- events to an extension -------------------------------------------------------------------------------

// xtSend queues an event on id's stream; false = no stream open.
func (s *Server) xtSend(id, typ string, data any) bool {
	x := s.xt()
	x.mu.Lock()
	defer x.mu.Unlock()
	l := x.live[id]
	if l == nil || l.stream == nil {
		return false
	}
	e := Event{Type: typ, Data: data}
	select {
	case l.stream.ch <- e:
	default: // full: drop the oldest
		select {
		case <-l.stream.ch:
		default:
		}
		select {
		case l.stream.ch <- e:
		default:
		}
	}
	return true
}

// xtConnected: id's event stream is open.
func (s *Server) xtConnected(id string) bool {
	x := s.xt()
	x.mu.Lock()
	defer x.mu.Unlock()
	l := x.live[id]
	return l != nil && l.stream != nil
}

// xtClear drops what an extension put into Orbit (commands, cards) at once; keep says what stays.
func (s *Server) xtClear(id string, keepCommands, keepCards bool) {
	x := s.xt()
	x.mu.Lock()
	l := x.live[id]
	var cards []xtCardRef
	if l != nil {
		if !keepCommands {
			l.commands = nil
		}
		if !keepCards {
			cards, l.cards = l.cards, nil
		}
	}
	x.mu.Unlock()
	for _, c := range cards {
		s.HideCard(xtCardID(id, c.name))
	}
}

// xtEndStream ends id's event stream (its token changed: it must reconnect with the new one).
func (s *Server) xtEndStream(id string) {
	x := s.xt()
	x.mu.Lock()
	if l := x.live[id]; l != nil && l.stream != nil {
		l.stream.end()
		l.stream = nil
	}
	x.mu.Unlock()
}

// xtConfig follows config changes: enabled / permissions events, cleanup of what was switched off, "removed", and
// the streams of replaced tokens.
func (s *Server) xtConfig(old, new config.Config) {
	if reflect.DeepEqual(old.Extensions, new.Extensions) {
		return
	}
	for _, o := range old.Extensions {
		n, ok := new.Extension(o.ID)
		if !ok {
			s.xtSend(o.ID, "removed", struct{}{})
			s.xtClear(o.ID, false, false)
			x := s.xt()
			x.mu.Lock()
			if l := x.live[o.ID]; l != nil && l.stream != nil {
				l.stream.end()
			}
			delete(x.live, o.ID)
			x.mu.Unlock()
			continue
		}
		if o.Token != n.Token {
			s.xtEndStream(o.ID)
		}
		if o.Enabled != n.Enabled {
			s.xtSend(o.ID, "enabled", map[string]bool{"enabled": n.Enabled})
			if !n.Enabled {
				s.xtClear(o.ID, false, false)
			}
		}
		if !slices.Equal(o.Permissions, n.Permissions) {
			s.xtSend(o.ID, "permissions", map[string][]string{"permissions": nonNil(n.Permissions)})
			s.xtClear(o.ID, n.Has(config.ExtPermCommands), n.Has(config.ExtPermIsland))
		}
	}
	s.xtChanged()
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// xtStop runs at Shutdown: the extensions' event streams end.
func (s *Server) xtStop() {
	x := s.xt()
	x.mu.Lock()
	for _, l := range x.live {
		if l.stream != nil {
			l.stream.end()
			l.stream = nil
		}
	}
	x.mu.Unlock()
}

// ---- tokens -----------------------------------------------------------------------------------------------

func newXtToken() string { return xtTokenPrefix + auth.NewToken() }

func validXtToken(t string) bool {
	rest, ok := strings.CutPrefix(t, xtTokenPrefix)
	return ok && len(rest) == 43 && validToken(rest)
}

// xtByToken finds the extension holding tok (every record compared, in constant time per record).
func (s *Server) xtByToken(tok string) (config.Extension, bool) {
	if !validXtToken(tok) {
		return config.Extension{}, false
	}
	h := []byte(auth.HashToken(tok))
	var found config.Extension
	ok := false
	for _, e := range s.cfg.Get().Extensions {
		if subtle.ConstantTimeCompare(h, []byte(e.Token)) == 1 {
			found, ok = e, true
		}
	}
	return found, ok
}

// ---- dashboard API (EXTENSIONS 6) -------------------------------------------------------------------------

func (s *Server) getExtensions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.xtList())
}

var errTooManyExt = errors.New("too many extensions (at most 32)")

// xtSave installs or updates an extension with a new token hash. keep: an existing one keeps enabled (connect flow);
// perms nil = the granted ones still asked (all asked for a new one).
func (s *Server) xtSave(m config.Manifest, hash string, perms []string, keep bool) (config.Extension, error) {
	var saved config.Extension
	_, err := s.cfg.Update(func(c *config.Config) error {
		i := slices.IndexFunc(c.Extensions, func(e config.Extension) bool { return e.ID == m.ID })
		if i < 0 {
			if len(c.Extensions) >= config.MaxExtensions {
				return errTooManyExt
			}
			c.Extensions = append(c.Extensions, config.Extension{ID: m.ID, Enabled: true, AddedAt: s.now().UTC()})
			i = len(c.Extensions) - 1
			if perms == nil {
				perms = m.Permissions
			}
		}
		e := &c.Extensions[i]
		if perms == nil {
			perms = e.Permissions
		}
		if !keep {
			e.Enabled = true
		}
		e.Kind, e.Manifest, e.Token = config.ExtService, m, hash
		e.Permissions = []string{}
		for _, p := range m.Permissions {
			if slices.Contains(perms, p) {
				e.Permissions = append(e.Permissions, p)
			}
		}
		saved = *e
		return nil
	})
	return saved, err
}

// postExtensionSub: POST /api/extensions/pending/{request} and /api/extensions/{id}/token|action (one pattern: the
// router can't tell "pending/x" from "{id}/token" apart).
func (s *Server) postExtensionSub(w http.ResponseWriter, r *http.Request) {
	a, b := r.PathValue("a"), r.PathValue("b")
	switch {
	case b == "token":
		s.postExtensionToken(w, r, a)
	case b == "action":
		s.postExtensionAction(w, r, a)
	case a == "pending":
		s.postExtensionPending(w, r, b)
	default:
		writeErr(w, http.StatusNotFound, "not found")
	}
}

// postExtensionPending: POST /api/extensions/pending/{request} {allow, permissions?} → {"ok"} (404 gone).
func (s *Server) postExtensionPending(w http.ResponseWriter, r *http.Request, id string) {
	var in struct {
		Allow       bool      `json:"allow"`
		Permissions *[]string `json:"permissions"`
	}
	if !decode(w, r, &in) {
		return
	}
	var perms []string
	if in.Permissions != nil {
		perms = nonNil(*in.Permissions)
	}
	switch err := s.xtAnswer(id, in.Allow, perms); {
	case errors.Is(err, errLinkGone):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errTooManyExt):
		writeErr(w, http.StatusConflict, err.Error())
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	default:
		ok(w)
	}
}

// xtAnswer allows (with perms; nil = every asked one) or denies the pending request id.
func (s *Server) xtAnswer(id string, allow bool, perms []string) error {
	x := s.xt()
	x.mu.Lock()
	x.pruneLocked(s.now())
	i := slices.IndexFunc(x.pending, func(rq *xtRequest) bool { return rq.id == id && rq.state == "pending" })
	var rq *xtRequest
	if i >= 0 {
		rq = x.pending[i]
		rq.state = "answering"
	}
	x.mu.Unlock()
	if rq == nil {
		return errLinkGone
	}
	s.HideCard(xtConnectCard(id))
	defer s.xtChanged()
	deny := func() {
		x.mu.Lock()
		rq.state = "denied"
		x.mu.Unlock()
	}
	if !allow {
		deny()
		logf("extensions: %s: connect denied", rq.manifest.ID)
		return nil
	}
	tok := newXtToken()
	if _, err := s.xtSave(rq.manifest, auth.HashToken(tok), perms, true); err != nil {
		deny()
		return err
	}
	x.mu.Lock()
	rq.state, rq.token = "allowed", tok
	x.mu.Unlock()
	logf("extensions: %s: connected", rq.manifest.ID)
	return nil
}

// addExtension: POST /api/extensions/add {manifest} → {extension, token} ("Add manually", EXTENSIONS 6): the user
// pasted an app's orbit-extension.json; it is installed enabled with every permission it asks for (they saw them
// first), and its token is shown once to paste into the app.
func (s *Server) addExtension(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Manifest config.Manifest `json:"manifest"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, err := config.NormalizeManifest(in.Manifest)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	tok := newXtToken()
	saved, err := s.xtSave(m, auth.HashToken(tok), m.Permissions, false)
	switch {
	case errors.Is(err, errTooManyExt):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	logf("extensions: added %s by hand", m.ID)
	writeJSON(w, http.StatusOK, map[string]any{"extension": s.xtView(saved), "token": tok})
}

// patchExtension: PATCH /api/extensions/{id} {enabled?, permissions?} → Ext.
func (s *Server) patchExtension(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Enabled     *bool     `json:"enabled"`
		Permissions *[]string `json:"permissions"`
	}
	if !decode(w, r, &in) {
		return
	}
	var saved config.Extension
	found := false
	_, err := s.cfg.Update(func(c *config.Config) error {
		for i := range c.Extensions {
			e := &c.Extensions[i]
			if e.ID != id {
				continue
			}
			found = true
			if in.Enabled != nil {
				e.Enabled = *in.Enabled
			}
			if in.Permissions != nil {
				e.Permissions = []string{}
				for _, p := range e.Manifest.Permissions {
					if slices.Contains(*in.Permissions, p) {
						e.Permissions = append(e.Permissions, p)
					}
				}
			}
			saved = *e
		}
		return nil
	})
	switch {
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	case !found:
		writeErr(w, http.StatusNotFound, "unknown extension")
	default:
		writeJSON(w, http.StatusOK, s.xtView(saved))
	}
}

// postExtensionToken: POST /api/extensions/{id}/token → {"token"}: a new token, the old one stops working.
func (s *Server) postExtensionToken(w http.ResponseWriter, r *http.Request, id string) {
	tok := newXtToken()
	found := false
	_, err := s.cfg.Update(func(c *config.Config) error {
		for i := range c.Extensions {
			if c.Extensions[i].ID == id {
				c.Extensions[i].Token, found = auth.HashToken(tok), true
			}
		}
		return nil
	})
	switch {
	case err != nil:
		writeErr(w, http.StatusInternalServerError, err.Error())
	case !found:
		writeErr(w, http.StatusNotFound, "unknown extension")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"token": tok})
	}
}

// postExtensionAction: POST /api/extensions/{id}/action {source:"command", command} → {"ok"}: a palette or launcher
// command, forwarded as an "action" event; 409 when the extension isn't connected or the command is gone.
func (s *Server) postExtensionAction(w http.ResponseWriter, r *http.Request, id string) {
	var in struct {
		Source  string `json:"source"`
		Command string `json:"command"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Source != "command" || !xtItemRe.MatchString(in.Command) {
		writeErr(w, http.StatusBadRequest, "invalid action")
		return
	}
	e, found := s.cfg.Get().Extension(id)
	if !found {
		writeErr(w, http.StatusNotFound, "unknown extension")
		return
	}
	if err := s.xtRunCommand(e, in.Command); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	ok(w)
}

// xtRunCommand sends e the action of one of its commands (the palette, the launcher, a voice command).
func (s *Server) xtRunCommand(e config.Extension, cmd string) error {
	if !e.Enabled || !e.Has(config.ExtPermCommands) {
		return errors.New(e.Manifest.Name + " is switched off")
	}
	x := s.xt()
	x.mu.Lock()
	l := x.live[e.ID]
	has := l != nil && slices.ContainsFunc(l.commands, func(c xtCommand) bool { return c.ID == cmd })
	x.mu.Unlock()
	if !has {
		return errors.New(e.Manifest.Name + " no longer has that command")
	}
	if !s.xtSend(e.ID, "action", map[string]string{"source": "command", "command": cmd}) {
		return errors.New(e.Manifest.Name + " isn't connected")
	}
	return nil
}

// deleteExtension: DELETE /api/extensions/{id} → {"ok"}: removes it, its cards, commands and token; sends "removed".
func (s *Server) deleteExtension(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, found := s.cfg.Get().Extension(id); !found {
		writeErr(w, http.StatusNotFound, "unknown extension")
		return
	}
	if _, err := s.cfg.Update(func(c *config.Config) error {
		c.Extensions = slices.DeleteFunc(c.Extensions, func(o config.Extension) bool { return o.ID == id })
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	logf("extensions: removed %s", id)
	ok(w)
}

// ---- connect requests -------------------------------------------------------------------------------------

func xtConnectCard(request string) string { return "xc:" + request }

// pruneLocked drops expired requests. Caller holds x.mu.
func (x *xtState) pruneLocked(now time.Time) {
	x.pending = slices.DeleteFunc(x.pending, func(rq *xtRequest) bool { return !now.Before(rq.exp) })
}

// ---- voice commands -----------------------------------------------------------------------------------------

// xtVoicePrefix starts the voice target id of an extension's command: ext|<extension>|<command>.
const xtVoicePrefix = "ext|"

// xtVoiceTargets are the enabled extensions' commands as voice targets ("Orbit, new task"), the same commands the
// quick launcher lists. voiceTargets (voice_open.go) doesn't add them yet: docs/EXTENSIONS.md 9.
func (s *Server) xtVoiceTargets() []voice.Target {
	var out []voice.Target
	cfg := s.cfg.Get()
	x := s.xt()
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, e := range cfg.Extensions {
		l := x.live[e.ID]
		if !e.Enabled || !e.Has(config.ExtPermCommands) || l == nil {
			continue
		}
		name := strings.ToLower(e.Manifest.Name)
		for _, c := range l.commands {
			t := strings.ToLower(c.Title)
			out = append(out, voice.Target{ID: xtVoicePrefix + e.ID + "|" + c.ID, Label: c.Title + " (" + e.Manifest.Name + ")",
				Phrases: []string{t, t + " in " + name, name + " " + t}})
		}
	}
	return out
}

// xtVoiceRun runs a voice target from xtVoiceTargets and says what happened; mine false = not one of them.
func (s *Server) xtVoiceRun(id string) (text string, mine bool, err error) {
	rest, is := strings.CutPrefix(id, xtVoicePrefix)
	if !is {
		return "", false, nil
	}
	ext, cmd, _ := strings.Cut(rest, "|")
	e, found := s.cfg.Get().Extension(ext)
	if !found {
		return "", true, errors.New("that extension is gone")
	}
	if err := s.xtRunCommand(e, cmd); err != nil {
		return "", true, err
	}
	return "Sent to " + e.Manifest.Name, true, nil
}
