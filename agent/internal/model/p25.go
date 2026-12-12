// SPDX-License-Identifier: GPL-3.0-or-later

package model

import "time"

// Calendar on the island (docs/PROTOCOL.md 25). Timers and focus (25.2, 25.3) were removed in 5.1: their "timer"
// and "focus" messages are accepted and dropped (server: retiredMsgs).

// MsgCalendarSync carries a CalendarSyncBody, phone → PCs (to "*", never into phones' inboxes).
const MsgCalendarSync = "calendar_sync"

// CalendarEvent is one upcoming event instance from a phone's calendar.
type CalendarEvent struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Location string    `json:"location,omitempty"`
	URL      string    `json:"url,omitempty"` // https only: the meeting link
	Busy     bool      `json:"busy,omitempty"`
}

// CalendarSyncBody is a phone's events of the next 24 h (≤ 100); empty = forget them.
type CalendarSyncBody struct {
	Events []CalendarEvent `json:"events"`
	At     time.Time       `json:"at"`
}
