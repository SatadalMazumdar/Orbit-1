// SPDX-License-Identifier: GPL-3.0-or-later

package meter

import (
	"time"

	"orbit/internal/codingmode"
)

// Savings is an estimate: each hour Coding mode was on, the PC would otherwise have drawn the baseline watts (what it
// draws left alone without Coding mode, measured or set by the user); the difference with what the plug measured is
// the saving. Never below zero per hour, so a busy agent run in Coding mode doesn't count as a loss.

// BaselineMinHours is how much idle time without Coding mode a measured baseline needs.
const BaselineMinHours = 0.5

// Baseline is the average watts over the idle hours of the last days days (ok false: under BaselineMinHours of them).
func (e Energy) Baseline(now time.Time, days int) (watts, hours float64, ok bool) {
	y, m, d := now.Date()
	cut := hourOf(time.Date(y, m, d-days+1, 0, 0, 0, 0, now.Location()))
	var kwh float64
	for _, h := range e.Hours {
		if h.At >= cut {
			kwh += h.IdleKWh
			hours += h.IdleH
		}
	}
	if hours < BaselineMinHours {
		return 0, hours, false
	}
	return kwh * 1000 / hours, hours, true
}

// DaySum is one local day of the history.
type DaySum struct {
	Day       string  `json:"day"` // 2006-01-02
	KWh       float64 `json:"kwh"`
	Cost      float64 `json:"cost"`
	OnH       float64 `json:"onH"`
	OnKWh     float64 `json:"onKWh"`
	SavedKWh  float64 `json:"savedKWh"`
	SavedCost float64 `json:"savedCost"`
}

// HourSum is one local hour of the history, with its estimated saving.
type HourSum struct {
	At       string  `json:"at"` // 2006-01-02T15
	KWh      float64 `json:"kwh"`
	OnH      float64 `json:"onH"`
	SavedKWh float64 `json:"savedKWh"`
}

func rate(cheap bool, m codingmode.Meter) float64 {
	if cheap {
		return m.CheapRatePerUnit
	}
	return m.RatePerUnit
}

// saved is the hour's estimated saving in kWh against baseline watts (0 without a baseline).
func (h Hour) saved(baseline float64) float64 {
	if baseline <= 0 || h.OnH <= 0 {
		return 0
	}
	return max(0, h.OnH*baseline/1000-h.OnKWh)
}

// Days is the last n local days up to now, oldest first (days without readings are zero).
func (e Energy) Days(now time.Time, n int, m codingmode.Meter, baseline float64) []DaySum {
	out := make([]DaySum, n)
	idx := map[string]int{}
	y, mo, d := now.Date()
	for i := range n {
		day := time.Date(y, mo, d-(n-1-i), 12, 0, 0, 0, now.Location()).Format("2006-01-02")
		out[i].Day = day
		idx[day] = i
	}
	for _, h := range e.Hours {
		i, ok := idx[h.At[:10]]
		if !ok {
			continue
		}
		s, r := h.saved(baseline), rate(h.Cheap, m)
		out[i].KWh += h.KWh
		out[i].Cost += h.KWh * r
		out[i].OnH += h.OnH
		out[i].OnKWh += h.OnKWh
		out[i].SavedKWh += s
		out[i].SavedCost += s * r
	}
	return out
}

// LastHours is the last n local hours up to now's hour, oldest first.
func (e Energy) LastHours(now time.Time, n int, baseline float64) []HourSum {
	out := make([]HourSum, n)
	idx := map[string]int{}
	y, mo, d := now.Date()
	for i := range n {
		k := hourOf(time.Date(y, mo, d, now.Hour()-(n-1-i), 0, 0, 0, now.Location())) // not Truncate: half-hour zones
		out[i].At = k
		idx[k] = i
	}
	for _, h := range e.Hours {
		if i, ok := idx[h.At]; ok {
			out[i].KWh += h.KWh
			out[i].OnH += h.OnH
			out[i].SavedKWh += h.saved(baseline)
		}
	}
	return out
}
