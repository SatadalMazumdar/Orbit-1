// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"
	"time"

	"orbit/internal/platform"
)

// The island's designs (docs/SYNC.md 2f): the dashboard's picker draws its previews from the same data the islands
// draw with (GET /api/island/designs), and "Try it" puts a sample card on this PC's real island
// (POST /api/island/try). Both are for the dashboard on this PC only.

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/island/designs", s.localOnly(s.getIslandDesigns))
		s.mux.Handle("POST /api/island/try", s.localOnly(s.postIslandTry))
	})
}

// islandTryCard is the sample card's id, and how long it stays.
const (
	islandTryCard = "island:try"
	islandTryFor  = 8 * time.Second
)

// getIslandDesigns: {designs: [...], default: id, current: id}.
func (s *Server) getIslandDesigns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"designs": platform.IslandDesigns(), "default": platform.DefaultIslandDesign,
		"current": s.cfg.Get().Island.DesignName()})
}

// postIslandTry shows a sample card on the island in its current design for a few seconds. 409 while the island
// can't show it (off, snoozed, or this app runs none).
func (s *Server) postIslandTry(w http.ResponseWriter, r *http.Request) {
	now := s.opt.Now()
	if !s.islandShows(now) {
		writeErr(w, http.StatusConflict, "the island is off")
		return
	}
	name := "Island"
	for _, d := range platform.IslandDesigns() {
		if d.ID == s.cfg.Get().Island.DesignName() {
			name = d.Name
		}
	}
	s.ShowCard(platform.IslandCard{ID: islandTryCard, Kind: "info", Icon: "sparkles", Title: name + " design",
		Text: "A sample card. It goes by itself.", Until: time.Now().Add(islandTryFor),
		Buttons: []platform.IslandButton{{ID: "ok", Label: "Looks good", Primary: true}}}, nil) // a click closes it
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
