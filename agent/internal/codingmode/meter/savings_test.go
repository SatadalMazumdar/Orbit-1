// SPDX-License-Identifier: GPL-3.0-or-later

package meter

import (
	"testing"
	"time"

	"orbit/internal/codingmode"
)

func feedState(e *Energy, a, b time.Time, w float64, st State) {
	for t := a; !t.After(b); t = t.Add(30 * time.Second) {
		e.AddState(t, w, cheap, st)
	}
}

func TestHistoryHoursAndBaseline(t *testing.T) {
	var e Energy
	feedState(&e, at(10, 0), at(12, 0), 150, State{Away: true}) // idle, Coding mode off: the baseline
	feedState(&e, at(12, 0), at(13, 0), 200, State{})            // someone at the PC: not counted
	if len(e.Hours) != 3 {
		t.Fatalf("hours = %d, want 3: %+v", len(e.Hours), e.Hours)
	}
	if h := e.Hours[0]; h.At != "2026-12-14T10" || !h.Cheap || !near(h.IdleH, 1) || !near(h.KWh, 0.15) {
		t.Fatalf("first hour %+v", h)
	}
	w, hrs, ok := e.Baseline(at(13, 0), 14)
	if !ok || !near(w, 150) || !near(hrs, 2) {
		t.Fatalf("baseline %v %v %v", w, hrs, ok)
	}
	var short Energy
	feedState(&short, at(10, 0), at(10, 20), 150, State{Away: true})
	if _, _, ok := short.Baseline(at(11, 0), 14); ok {
		t.Fatal("20 minutes of idle time made a baseline")
	}
}

func TestSavings(t *testing.T) {
	m := codingmode.Meter{RatePerUnit: 15, CheapRatePerUnit: 14.15}
	var e Energy
	feedState(&e, at(18, 0), at(20, 0), 80, State{On: true})   // 2 h on at 80 W, outside the cheap window
	feedState(&e, at(20, 0), at(21, 0), 300, State{On: true})  // a heavy build in Coding mode: no negative saving
	d := e.Days(at(21, 0), 2, m, 150)
	if d[0].KWh != 0 || d[1].Day != "2026-12-14" {
		t.Fatalf("days %+v", d)
	}
	if !near(d[1].SavedKWh, 0.14) || !near(d[1].SavedCost, 0.14*15) || !near(d[1].OnH, 3) {
		t.Fatalf("saved %+v", d[1])
	}
	if d := e.Days(at(21, 0), 1, m, 0); d[0].SavedKWh != 0 {
		t.Fatal("saving without a baseline")
	}
	h := e.LastHours(at(21, 10), 4, 150)
	if h[0].At != "2026-12-14T18" || h[3].At != "2026-12-14T21" || !near(h[0].SavedKWh, 0.07) || h[2].SavedKWh != 0 {
		t.Fatalf("hours %+v", h)
	}
}

func TestHistoryPrune(t *testing.T) {
	var e Energy
	feedState(&e, at(10, 0), at(10, 5), 100, State{})
	later := at(10, 0).AddDate(0, 0, HistoryDays)
	feedState(&e, later, later.Add(5*time.Minute), 100, State{})
	if len(e.Hours) != 1 || e.Hours[0].At != hourOf(later) {
		t.Fatalf("hours after %d days: %+v", HistoryDays, e.Hours)
	}
}

func TestLastHoursHalfHourZone(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	var e Energy
	h := e.LastHours(time.Date(2026, 12, 14, 9, 40, 0, 0, ist), 2, 0)
	if h[0].At != "2026-12-14T08" || h[1].At != "2026-12-14T09" {
		t.Fatalf("hours %+v", h)
	}
}
