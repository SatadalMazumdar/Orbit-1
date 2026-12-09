// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"time"

	"orbit/internal/model"
	"orbit/internal/platform"
)

// The timer pill (docs/SYNC.md 2d): while a timer runs or is paused, or focus is on, the tucked-away island stays a
// small pill with the time left (island.timerPill, on by default; the island draws it and ticks it).

// islandMiniSet hands the pill to the island; tests replace it.
var islandMiniSet = platform.SetIslandMini

// pushTimerPill gives the island the pill for the timers and focus now (nil = neither). While Orbit listens to a
// meeting (PROTOCOL 49.8) the pill says so instead, whatever island.timerPill says: the owner must always see it.
func (s *Server) pushTimerPill() {
	s.voice().controls() // the island's controls for a meeting or voice commands (voice_pause.go)
	// beside the island the status pill says it instead (island_status.go)
	if p := s.voice().steadyPill(); p != nil && !s.statusBeside() {
		islandMiniSet(p) // listening, recording or paused (PROTOCOL 49.8, 49.9, 49.12)
		return
	}
	st := s.p25()
	st.mu.Lock()
	focus := st.focus.on
	st.mu.Unlock()
	islandMiniSet(timerPill(s.timerList(), focus, s.now()))
}

// timerPill is what the pill shows: the running timer that ends first, else a paused one ("12:00" with ⏸), else
// focus without a timer ("Focus"); nil = nothing runs. A finished timer has its "Time's up" card instead.
func timerPill(list []model.Timer, focus bool, now time.Time) *platform.IslandMini {
	var run, paused *model.Timer
	for i := range list {
		t := &list[i]
		switch t.State {
		case model.TimerRunning:
			if run == nil || t.Ends.Before(run.Ends) {
				run = t
			}
		case model.TimerPaused:
			if paused == nil {
				paused = t
			}
		}
	}
	accent := func(t model.Timer) string {
		if t.Pomodoro && t.Phase%2 == 0 || focus {
			return "live"
		}
		return ""
	}
	switch {
	case run != nil:
		return &platform.IslandMini{Icon: "timer", Title: timerTitle(*run), Ends: run.Ends, Text: "0:00", Accent: accent(*run)}
	case paused != nil:
		return &platform.IslandMini{Icon: "pause", Title: timerTitle(*paused) + " (paused)",
			Text: clockLeft(timerLeft(*paused, now)), Accent: accent(*paused)}
	case focus:
		return &platform.IslandMini{Icon: "focus", Title: "Focus", Text: "Focus", Accent: "live"}
	}
	return nil
}
