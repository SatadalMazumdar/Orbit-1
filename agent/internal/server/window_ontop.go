// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"

	"orbit/internal/platform"
)

// keepOnTop keeps a window of Orbit's above other windows; tests replace it.
var keepOnTop = platform.KeepOnTop

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("POST /api/app/ontop", s.localOnly(s.appOnTop))
	})
}

// appOnTop: POST /api/app/ontop {"on":bool,"pop"?:bool} → {"ok":true,"native"} (PROTOCOL 20.6): the Orbit window (pop:
// the pop-out window) stays above other windows without taking the focus, or is a normal window again. native false
// = no such window here, or no way to keep it on top (Linux): the page shows no button.
func (s *Server) appOnTop(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On  bool `json:"on"`
		Pop bool `json:"pop"`
	}
	if !decode(w, r, &in) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true, "native": keepOnTop(in.Pop, in.On)})
}
