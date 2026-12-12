// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"orbit/internal/model"
)

// Calendar on the island (docs/PROTOCOL.md 25): calendar.go; and what Do Not Disturb remembers (dnd.go). Everything
// is in memory (the settings live in config: island.meetings*, dnd).

// p25State is the calendar's and Do Not Disturb's state on one Server.
type p25State struct {
	mu sync.Mutex
	// calendar (calendar.go)
	cal      map[string]calBox    // phone id → its events
	reminded map[string]string    // event key → the card shown ("soon" / "now")
	snoozed  map[string]time.Time // event key → back then
	calStop  func() bool
	// Do Not Disturb (dnd.go)
	rings []ringSeen        // incoming calls of the last few minutes (repeat callers)
	held  map[string]string // phone id → the call id kept off this PC during Do Not Disturb
	apps  map[string]string // package → app name, from mirrored notifications (the exceptions' list of apps)
}

var p25Of sync.Map // *Server → *p25State

func (s *Server) p25() *p25State {
	v, _ := p25Of.LoadOrStore(s, &p25State{})
	return v.(*p25State)
}

// islandRunning: this app runs a media island (StartMediaIsland), so cards can show.
var islandRunning atomic.Bool

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/calendar", s.localOnly(s.getCalendar))
		s.mux.Handle("GET /api/dnd/apps", s.localOnly(s.getDNDApps))
	})
	snapshotParts = append(snapshotParts, func(s *Server, r *http.Request, snap map[string]any) {
		if p := peerOf(r); p == nil || !p.Local {
			return // the dashboard on this PC only
		}
		snap["calendar"] = s.calendarView()
	})
}

// onP25Msg handles calendar_sync messages (msg.go); false = not one.
func (s *Server) onP25Msg(m model.Msg) bool {
	if m.Type != model.MsgCalendarSync {
		return false
	}
	s.onCalendarSync(m)
	return true
}

// notAhead keeps a message's at from running ahead of this PC's clock (≤ now + 2 s, the skew SYNC 3 allows; zero =
// now). Unlike clampTime it leaves old times old: an old change must keep losing to newer ones.
func notAhead(at, now time.Time) time.Time {
	if at.IsZero() {
		return now
	}
	if lim := now.Add(2 * time.Second); at.After(lim) {
		return lim
	}
	return at.UTC()
}
