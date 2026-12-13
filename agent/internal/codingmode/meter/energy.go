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
}

func dayOf(t time.Time) string { return t.Format("2006-01-02") }

// Add counts a reading of watts at at: the time since the last reading at the mean of the two, cut at local
// midnight (the day's totals start again) and at the cheap windows' edges (each piece goes to its side).
func (e *Energy) Add(at time.Time, watts float64, ws []codingmode.Window) {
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
		if in, _ := codingmode.InWindow(t, ws); in {
			e.CheapKWh += kwh
		} else {
			e.NormalKWh += kwh
		}
		t = next
	}
	e.roll(at)
}

// roll starts a new day when t is on another day than e.Day.
func (e *Energy) roll(t time.Time) {
	if d := dayOf(t); d != e.Day {
		e.Day, e.CheapKWh, e.NormalKWh = d, 0, 0
	}
}

// nextEdge is the first time after t where the day or the cheap/normal side changes.
func nextEdge(t time.Time, ws []codingmode.Window) time.Time {
	y, m, d := t.Date()
	edge := time.Date(y, m, d+1, 0, 0, 0, 0, t.Location())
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
		if math.IsNaN(e.CheapKWh) || e.CheapKWh < 0 || math.IsNaN(e.NormalKWh) || e.NormalKWh < 0 {
			return Energy{}
		}
		return e
	}
	return Energy{}
}
