// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"orbit/internal/home/ha"
	"orbit/internal/home/hue"
)

// Philips Hue bridges and Home Assistant (PROTOCOL 54.8, 54.9): set up from this PC's dashboard only. Their devices
// then work like Tuya's for everyone with the home permission.

// homeHueDiscover: GET /api/home/hue/discover[?cloud=1] → {bridges: [{id?, host, name?, via}]}: mDNS on the home
// network, and Signify's discovery service only when asked (cloud=1, a request to discovery.meethue.com).
func (s *Server) homeHueDiscover(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.homeReady(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	found := mgr.HueFind(ctx, r.URL.Query().Get("cloud") == "1")
	if found == nil {
		found = []hue.Found{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"bridges": found})
}

// homeHueLink: POST /api/home/hue {host} → links the bridge (its button pressed in the last 30 s) and lists its
// devices → the view. 409 when the button wasn't pressed, 502 when the bridge can't be reached.
func (s *Server) homeHueLink(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.homeReady(w)
	if !ok {
		return
	}
	var in struct {
		Host string `json:"host"`
	}
	if !decode(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if _, err := mgr.HueLink(ctx, in.Host); err != nil {
		s.homeLinkErr(w, err)
		return
	}
	s.homeChanged()
	s.homeGet(w, r)
}

func (s *Server) homeLinkErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, hue.ErrLinkButton):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, hue.ErrUnauthorized), errors.Is(err, ha.ErrToken):
		writeErr(w, http.StatusBadGateway, err.Error())
	default:
		var bad badRule
		if errors.As(err, &bad) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeErr(w, http.StatusBadGateway, err.Error())
	}
}

// homeHueSync: POST /api/home/hue/{id}/sync → the bridge's lights, rooms, zones and scenes read again → the view.
func (s *Server) homeHueSync(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.homeReady(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := mgr.HueSync(ctx, r.PathValue("id")); err != nil {
		s.homeLinkErr(w, err)
		return
	}
	s.homeChanged()
	s.homeGet(w, r)
}

// homeHueForget: DELETE /api/home/hue/{id} → the bridge, its username and its devices are removed → the view. (The
// bridge still lists Orbit under Settings → Apps in the Hue app until it is removed there.)
func (s *Server) homeHueForget(w http.ResponseWriter, r *http.Request) {
	mgr, err := s.homeMgr()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := mgr.HueForget(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.homeChanged()
	s.homeGet(w, r)
}

// homeHASet: PUT /api/home/ha {url, token ("" keeps)} → checked with Home Assistant (502 with its answer), saved, its
// entities listed → the view. An empty url forgets Home Assistant, its token and its devices.
func (s *Server) homeHASet(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.homeReady(w)
	if !ok {
		return
	}
	var in struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.URL) > 300 || len(in.Token) > 1024 {
		writeErr(w, http.StatusBadRequest, "the address or token is too long")
		return
	}
	if in.URL != "" {
		if _, err := ha.ParseURL(in.URL); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := mgr.HASet(ctx, in.URL, in.Token); err != nil {
		s.homeLinkErr(w, err)
		return
	}
	s.homeChanged()
	s.homeGet(w, r)
}

// homeHASync: POST /api/home/ha/sync → the entities read again → the view.
func (s *Server) homeHASync(w http.ResponseWriter, r *http.Request) {
	mgr, ok := s.homeReady(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := mgr.HASync(ctx); err != nil {
		s.homeLinkErr(w, err)
		return
	}
	s.homeChanged()
	s.homeGet(w, r)
}
