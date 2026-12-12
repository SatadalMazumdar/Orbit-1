// SPDX-License-Identifier: GPL-3.0-or-later

package server

import "orbit/internal/platform"

// The pill (docs/SYNC.md 2d): while Orbit listens to or records a meeting, or voice commands are paused, the
// tucked-away island stays a small pill that says so. Until 5.1 it also counted down timers and showed focus; the
// name stayed.

// islandMiniSet hands the pill to the island; tests replace it.
var islandMiniSet = platform.SetIslandMini

// pushTimerPill gives the island the pill now (nil = none): listening, recording or paused (PROTOCOL 49.8, 49.9,
// 49.12), steady, whatever island.timerPill says, since the owner must always see it. Beside the island the status
// pill says it instead (island_status.go).
func (s *Server) pushTimerPill() {
	s.voice().controls() // the island's controls for a meeting or voice commands (voice_pause.go)
	if p := s.voice().steadyPill(); p != nil && !s.statusBeside() {
		islandMiniSet(p)
		return
	}
	islandMiniSet(nil)
}
