// SPDX-License-Identifier: GPL-3.0-or-later

package meter

import (
	"encoding/json"
	"math"
	"os"
	"time"

	"orbit/internal/codingmode"
)

// MaxGap is the longest time between two readings that still counts: a longer gap (Orbit wasn't running, the plug
// was unreachable for a long time) adds nothing.
const MaxGap = 10 * time.Minute

// Energy is today's energy, split between the cheap hours and the rest (kept in coding-meter.json so a restart
// doesn't lose it). Day is the local date it belongs to; a reading on another day starts from zero.
type Energy struct {
	Day       string    `json:"day"` // 2006-01-02, local
	CheapKWh  float64   `json:"cheapKWh"`
	NormalKWh float64   `json:"normalKWh"`
	LastAt    time.Time `json:"lastAt"`
	LastWatts float64   `json:"lastWatts"`
	Hours     []Hour    `json:"hours,omitempty"` // the last HistoryDays days, one entry per local hour with readings
}

// HistoryDays is how long the hourly history is kept.
const HistoryDays = 31

// State is what the PC was doing during a reading: Coding mode on, and nobody at the PC.
type State struct{ On, Away bool }

// Hour is one local hour of the history. Idle is the time with Coding mode off and nobody at the PC: its average
// watts is what the PC draws when left alone without Coding mode, the baseline the savings are measured against.
type Hour struct {
	At      string  `json:"at"` // 2006-01-02T15, local
	KWh     float64 `json:"kwh"`
	Cheap   bool    `json:"cheap,omitempty"` // the hour started inside a cheap window
	OnH     float64 `json:"onH,omitempty"`   // hours Coding mode was on
	OnKWh   float64 `json:"onKWh,omitempty"`
	IdleH   float64 `json:"idleH,omitempty"`
	IdleKWh float64 `json:"idleKWh,omitempty"`
}

func hourOf(t time.Time) string { return t.Format("2006-01-02T15") }

func dayOf(t time.Time) string { return t.Format("2006-01-02") }

// Add counts a reading of watts at at: the time since the last reading at the mean of the two, cut at local
// midnight (the day's totals start again) and at the cheap windows' edges (each piece goes to its side).
func (e *Energy) Add(at time.Time, watts float64, ws []codingmode.Window) {
	e.AddState(at, watts, ws, State{})
}

// AddState is Add that also fills the hourly history, with st as the state for the time since the last reading.
func (e *Energy) AddState(at time.Time, watts float64, ws []codingmode.Window, st State) {
	if math.IsNaN(watts) || math.IsInf(watts, 0) || watts < 0 {
		return
	}
	from := e.LastAt
	mean := (e.LastWatts + watts) / 2
	e.LastAt, e.LastWatts = at, watts
	if from.IsZero() || !at.After(from) || at.Sub(from) > MaxGap {
		e.roll(at)
		return
	}
	for t := from; t.Before(at); {
		next := nextEdge(t, ws)
		if next.After(at) {
			next = at
		}
		e.roll(t)
		kwh := mean * next.Sub(t).Hours() / 1000
		in, _ := codingmode.InWindow(t, ws)
		if in {
			e.CheapKWh += kwh
		} else {
			e.NormalKWh += kwh
		}
		h := e.hour(t, in)
		hrs := next.Sub(t).Hours()
		h.KWh += kwh
		switch {
		case st.On:
			h.OnH += hrs
			h.OnKWh += kwh
		case st.Away:
			h.IdleH += hrs
			h.IdleKWh += kwh
		}
		t = next
	}
	e.roll(at)
	e.prune(at)
}

// hour is the history entry for t's hour, added when missing (readings come in time order).
func (e *Energy) hour(t time.Time, cheap bool) *Hour {
	k := hourOf(t)
	if n := len(e.Hours); n > 0 && e.Hours[n-1].At == k {
		return &e.Hours[n-1]
	}
	e.Hours = append(e.Hours, Hour{At: k, Cheap: cheap})
	return &e.Hours[len(e.Hours)-1]
}

// prune drops hours older than HistoryDays.
func (e *Energy) prune(now time.Time) {
	y, m, d := now.Date()
	cut := hourOf(time.Date(y, m, d-HistoryDays+1, 0, 0, 0, 0, now.Location()))
	i := 0
	for i < len(e.Hours) && e.Hours[i].At < cut {
		i++
	}
	if i > 0 {
		e.Hours = append([]Hour(nil), e.Hours[i:]...)
	}
}

// roll starts a new day when t is on another day than e.Day.
func (e *Energy) roll(t time.Time) {
	if d := dayOf(t); d != e.Day {
		e.Day, e.CheapKWh, e.NormalKWh = d, 0, 0
	}
}

// nextEdge is the first time after t where the hour or the cheap/normal side changes.
func nextEdge(t time.Time, ws []codingmode.Window) time.Time {
	y, m, d := t.Date()
	edge := time.Date(y, m, d, t.Hour()+1, 0, 0, 0, t.Location()) // the next hour (the history's buckets)
	if in, end := codingmode.InWindow(t, ws); in {
		if end.After(t) && end.Before(edge) {
			edge = end
		}
	} else if st := codingmode.NextWindowStart(t, ws); !st.IsZero() && st.Before(edge) {
		edge = st
	}
	return edge
}

// Today is the day's totals at now (zero when they belong to another day).
func (e Energy) Today(now time.Time) (cheap, normal float64) {
	if e.Day != dayOf(now) {
		return 0, 0
	}
	return e.CheapKWh, e.NormalKWh
}

// Cost is the money for cheap and normal kWh at the meter's rates.
func Cost(cheap, normal float64, m codingmode.Meter) float64 {
	return cheap*m.CheapRatePerUnit + normal*m.RatePerUnit
}

// Load reads the file (a missing or broken file is a fresh start).
func Load(path string) Energy {
	var e Energy
	if path == "" {
		return e
	}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &e) == nil {
		for _, h := range e.Hours {
			if bad(h.KWh) || bad(h.OnH) || bad(h.OnKWh) || bad(h.IdleH) || bad(h.IdleKWh) {
				e.Hours = nil
				break
			}
		}
		if math.IsNaN(e.CheapKWh) || e.CheapKWh < 0 || math.IsNaN(e.NormalKWh) || e.NormalKWh < 0 {
			return Energy{}
		}
		return e
	}
	return Energy{}
}

func bad(f float64) bool { return math.IsNaN(f) || math.IsInf(f, 0) || f < 0 }
