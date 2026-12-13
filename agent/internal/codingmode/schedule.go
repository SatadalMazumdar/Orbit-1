// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"fmt"
	"slices"
	"time"
)

// Decision sources.
const (
	ByAuto   = "auto"   // the schedule
	ByManual = "manual" // by hand
	ByTest   = "test"   // Settings → Test for 5 minutes
	ByPause  = "pause"  // off: an agent paused it for a heavy run (MCP)
)

// userActive is how recent input must be for "the user is back" (ExitWhenUserActive).
const userActive = time.Minute

// Manual is a choice by hand: on (or off) until Until; a zero Until has no end. It wins over the schedule.
type Manual struct {
	On     bool      `json:"on"`
	Until  time.Time `json:"until,omitzero"`
	Source string    `json:"source,omitempty"` // manual (default) | test
}

// active: the choice still holds at now.
func (m *Manual) active(now time.Time) bool {
	return m != nil && (m.Until.IsZero() || now.Before(m.Until))
}

// Pause is an agent's heavy run: Coding mode is off until Until (≤ MaxPause from when it was asked).
type Pause struct {
	Until  time.Time `json:"until"`
	By     string    `json:"by,omitempty"` // the agent ("Claude Code")
	Reason string    `json:"reason,omitempty"`
}

// MaxPause is the longest one pause request may ask for.
const MaxPause = 60 * time.Minute

func (p *Pause) active(now time.Time) bool { return p != nil && now.Before(p.Until) }

// Decision is whether Coding mode should be on now, who decided, why in words, and when that next changes if known
// (a manual end, a pause's end, the next cheap window's start or end).
type Decision struct {
	On     bool      `json:"on"`
	Source string    `json:"source"` // auto | manual | test | pause | "" (off by the schedule)
	Reason string    `json:"reason"`
	Until  time.Time `json:"until,omitzero"`
}

// AutoState is what Decide remembers between ticks in auto mode: On = the schedule turned it on (so user activity or
// a cheap window ends it, and it doesn't wait for the condition again); Back = the user ended it by coming back, so
// it comes on again only after idleMinutes without input, whatever autoOnWhen says.
type AutoState struct {
	On   bool `json:"on"`
	Back bool `json:"back,omitempty"`
}

// Decide is the schedule as a pure function of the time, the settings, how long there has been no input, the hand
// choice, an agent's pause and what auto mode did last (returned updated). Order: a pause forces off; a hand choice
// wins until it ends; schedule modes off and manual never turn on by themselves; auto turns on when autoOnWhen is
// met, and once on stays on until a cheap window starts (not for idleOnly) or, with exitWhenUserActive, the user is
// back (input in the last minute). Everything is local wall-clock time, recomputed each call, so DST and time-zone
// changes need nothing more.
func Decide(now time.Time, cfg Config, idle time.Duration, manual *Manual, pause *Pause, st AutoState) (Decision, AutoState) {
	s := cfg.Schedule
	if pause.active(now) {
		why := "Paused for a heavy run"
		if pause.By != "" {
			why = pause.By + " paused Coding mode"
		}
		if pause.Reason != "" {
			why += ": " + pause.Reason
		}
		return Decision{Source: ByPause, Reason: why, Until: pause.Until}, AutoState{}
	}
	if manual.active(now) {
		src := manual.Source
		if src == "" {
			src = ByManual
		}
		why := "Turned on by hand"
		switch {
		case src == ByTest:
			why = "Testing for 5 minutes"
		case !manual.On:
			why = "Turned off by hand"
		}
		if !manual.Until.IsZero() {
			why += " until " + manual.Until.In(now.Location()).Format("15:04")
		}
		return Decision{On: manual.On, Source: src, Reason: why, Until: manual.Until}, AutoState{}
	}
	switch s.Mode {
	case ModeOff:
		return Decision{Reason: "The schedule is off"}, AutoState{}
	case ModeManual:
		return Decision{Reason: "On only when you turn it on"}, AutoState{}
	}
	in, end := InWindow(now, s.CheapWindows)
	next := NextWindowStart(now, s.CheapWindows)
	idleFor := time.Duration(s.IdleMinutes) * time.Minute
	idleEnough := idle >= idleFor
	if st.Back && idleEnough {
		st.Back = false
	}
	cheapMatters := s.AutoOnWhen != IdleOnly
	if st.On {
		switch {
		case cheapMatters && in:
			return Decision{Reason: "Power is cheap now", Until: end}, AutoState{}
		case (s.ExitWhenUserActive || s.AutoOnWhen == IdleOnly) && idle < userActive:
			return Decision{Reason: "You're back"}, AutoState{Back: true}
		}
		return Decision{On: true, Source: ByAuto, Reason: autoWhy(s, idle), Until: next}, st
	}
	want := false
	switch s.AutoOnWhen {
	case OutsideCheapAndIdle:
		want = !in && idleEnough
	case OutsideCheap:
		want = !in && (!st.Back || idleEnough)
	case IdleOnly:
		want = idleEnough
	}
	if want {
		return Decision{On: true, Source: ByAuto, Reason: autoWhy(s, idle), Until: next}, AutoState{On: true}
	}
	switch {
	case cheapMatters && in:
		return Decision{Reason: "Power is cheap now", Until: end}, st
	case st.Back || s.AutoOnWhen != OutsideCheap:
		return Decision{Reason: fmt.Sprintf("Waiting for %d min without input", s.IdleMinutes)}, st
	}
	return Decision{Reason: "Waiting"}, st
}

func autoWhy(s Schedule, idle time.Duration) string {
	switch s.AutoOnWhen {
	case IdleOnly:
		return "On: nobody at the PC"
	case OutsideCheap:
		return "On: power isn't cheap now"
	}
	return "On: nobody at the PC and power isn't cheap now"
}

// windowSpan is a window's occurrence that starts on day (a local midnight): its start and end. time.Date
// normalises, so the wall-clock times are right on DST days (a start that doesn't exist moves forward).
func windowSpan(w Window, day time.Time) (start, end time.Time, ok bool) {
	sm, ok1 := parseHHMM(w.Start)
	em, ok2 := parseHHMM(w.End)
	if !ok1 || !ok2 || sm == em {
		return start, end, false
	}
	y, m, d := day.Date()
	loc := day.Location()
	start = time.Date(y, m, d, sm/60, sm%60, 0, 0, loc)
	if em > sm {
		end = time.Date(y, m, d, em/60, em%60, 0, 0, loc)
	} else {
		end = time.Date(y, m, d+1, em/60, em%60, 0, 0, loc)
	}
	return start, end, slices.Contains(w.Days, Days[start.Weekday()])
}

// InWindow reports whether now is inside one of the windows, and when the latest of those that hold it ends. A window
// that crosses midnight belongs to the day it starts on (its Days), so yesterday's occurrence is checked too.
func InWindow(now time.Time, ws []Window) (in bool, end time.Time) {
	y, m, d := now.Date()
	for _, w := range ws {
		for off := -1; off <= 0; off++ {
			st, en, ok := windowSpan(w, time.Date(y, m, d+off, 0, 0, 0, 0, now.Location()))
			if ok && !now.Before(st) && now.Before(en) {
				in = true
				if en.After(end) {
					end = en
				}
			}
		}
	}
	return in, end
}

// NextWindowStart is the first window start after now within a week (zero if none).
func NextWindowStart(now time.Time, ws []Window) time.Time {
	var next time.Time
	y, m, d := now.Date()
	for _, w := range ws {
		for off := 0; off <= 7; off++ {
			st, _, ok := windowSpan(w, time.Date(y, m, d+off, 0, 0, 0, 0, now.Location()))
			if ok && st.After(now) {
				if next.IsZero() || st.Before(next) {
					next = st
				}
				break
			}
		}
	}
	return next
}

// Scheduler keeps the AutoState between calls of Decide (one per server).
type Scheduler struct {
	st AutoState
}

// Next decides and remembers.
func (s *Scheduler) Next(now time.Time, cfg Config, idle time.Duration, manual *Manual, pause *Pause) Decision {
	d, st := Decide(now, cfg, idle, manual, pause, s.st)
	s.st = st
	return d
}

// AutoIn is how long until auto mode turns Coding mode on if nobody touches the PC (no hand choice, no pause): only
// when the time away is all that is missing. ok false: auto wouldn't turn it on by waiting (not auto, already on, or
// something else holds it off, such as a cheap window).
func (s *Scheduler) AutoIn(now time.Time, cfg Config, idle time.Duration) (left time.Duration, ok bool) {
	if cfg.Schedule.Mode != ModeAuto {
		return 0, false
	}
	idleFor := time.Duration(cfg.Schedule.IdleMinutes) * time.Minute
	if idle >= idleFor {
		return 0, false
	}
	if d, _ := Decide(now, cfg, idle, nil, nil, s.st); d.On {
		return 0, false
	}
	if d, _ := Decide(now, cfg, idleFor, nil, nil, s.st); !d.On {
		return 0, false
	}
	return idleFor - idle, true
}

// Reset forgets what auto mode did (the schedule's settings changed, or the mode was ended by hand).
func (s *Scheduler) Reset() { s.st = AutoState{} }
