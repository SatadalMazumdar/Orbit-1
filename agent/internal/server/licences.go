// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"

	"orbit/internal/notices"
)

// GET /api/app/licences (local only, like the rest of the dashboard): Orbit's licence and the third-party notices,
// embedded in the binary, for Settings → About → Open-source licences.
func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/app/licences", s.localOnly(s.getLicences))
	})
}

func (s *Server) getLicences(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"notices": notices.ThirdParty, "licence": notices.Licence})
}
