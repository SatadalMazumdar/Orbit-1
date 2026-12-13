// SPDX-License-Identifier: GPL-3.0-or-later

package meter

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"orbit/internal/codingmode"
)

var cheap = []codingmode.Window{{Name: "day", Start: "09:00", End: "17:00", Days: codingmode.Days}}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func at(h, m int) time.Time { return time.Date(2026, 12, 14, h, m, 0, 0, time.Local) }

// feed reads w watts every step from a to b.
func feed(e *Energy, a, b time.Time, step time.Duration, w float64, ws []codingmode.Window) {
	for t := a; !t.After(b); t = t.Add(step) {
		e.Add(t, w, ws)
	}
}

func TestEnergyWindowSplit(t *testing.T) {
	var e Energy
	feed(&e, at(8, 0), at(10, 0), 30*time.Second, 100, cheap) // 1 h normal, 1 h cheap at 100 W
	c, n := e.Today(at(10, 0))
	if !near(c, 0.1) || !near(n, 0.1) {
		t.Fatalf("cheap %v normal %v", c, n)
	}
	// one reading across the window's end (16:59 → 17:01): split in the middle
	e.Add(at(16, 59), 600, cheap) // after a gap over MaxGap: counts nothing
	if c2, n2 := e.Today(at(17, 0)); !near(c2, c) || !near(n2, n) {
		t.Errorf("gap counted: %v %v", c2, n2)
	}
	e.Add(at(17, 1), 600, cheap)
	c3, n3 := e.Today(at(17, 1))
	if !near(c3-c, 0.01) || !near(n3-n, 0.01) {
		t.Errorf("split: +%v cheap, +%v normal", c3-c, n3-n)
	}
	m := codingmode.Defaults().Meter
	if got := Cost(c3, n3, m); !near(got, c3*14.15+n3*15) {
		t.Errorf("cost %v", got)
	}
	// the mean of two readings
	var t2 Energy
	t2.Add(at(20, 0), 100, nil)
	t2.Add(at(20, 6), 300, nil)
	if _, n := t2.Today(at(20, 6)); !near(n, 0.02) {
		t.Errorf("mean: %v", n)
	}
	// bad values are skipped
	t2.Add(at(20, 7), math.NaN(), nil)
	t2.Add(at(20, 8), -5, nil)
	if _, n := t2.Today(at(20, 8)); !near(n, 0.02) {
		t.Errorf("bad values counted: %v", n)
	}
}

func TestEnergyMidnight(t *testing.T) {
	var e Energy
	feed(&e, at(23, 0), at(23, 0).Add(2*time.Hour), time.Minute, 60, cheap)
	next := at(23, 0).Add(2 * time.Hour)
	if e.Day != dayOf(next) {
		t.Fatalf("day %s", e.Day)
	}
	if _, n := e.Today(next); !near(n, 0.06) {
		t.Errorf("after midnight: %v (only 00:00–01:00 counts)", n)
	}
	if c, n := e.Today(next.Add(24 * time.Hour)); c != 0 || n != 0 {
		t.Errorf("another day: %v %v", c, n)
	}
	// one reading pair across midnight goes half to each day
	var h Energy
	h.Add(at(23, 58), 120, nil)
	h.Add(at(23, 58).Add(4*time.Minute), 120, nil)
	if _, n := h.Today(at(23, 58).Add(4 * time.Minute)); !near(n, 0.004) {
		t.Errorf("cut at midnight: %v", n)
	}
	// a window across midnight (22:00–06:00)
	night := []codingmode.Window{{Name: "night", Start: "22:00", End: "06:00", Days: codingmode.Days}}
	var g Energy
	feed(&g, at(5, 0), at(7, 0), time.Minute, 1000, night)
	if c, n := g.Today(at(7, 0)); !near(c, 1) || !near(n, 1) {
		t.Errorf("night window: %v %v", c, n)
	}
}

func TestEnergyRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "coding-meter.json")
	if e := Load(path); e.Day != "" || e.CheapKWh != 0 {
		t.Fatalf("missing file: %+v", e)
	}
	var e Energy
	feed(&e, at(10, 0), at(11, 0), 30*time.Second, 200, cheap)
	b, _ := json.Marshal(e)
	os.WriteFile(path, b, 0o600)

	got := Load(path) // Orbit restarted 1 minute later
	got.Add(at(11, 1), 200, cheap)
	if c, _ := got.Today(at(11, 1)); !near(c, 0.2+200.0/60/1000) {
		t.Errorf("after restart: %v", c)
	}
	// restarted the next day: starts from zero
	later := Load(path)
	later.Add(at(11, 0).Add(24*time.Hour), 200, cheap)
	if c, n := later.Today(at(11, 0).Add(24 * time.Hour)); c != 0 || n != 0 {
		t.Errorf("next day: %v %v", c, n)
	}
	os.WriteFile(path, []byte(`{"day":"x","cheapKWh":-1}`), 0o600)
	if e := Load(path); e.CheapKWh != 0 || e.Day != "" {
		t.Errorf("broken file: %+v", e)
	}
	os.WriteFile(path, []byte(`not json`), 0o600)
	if e := Load(path); e.Day != "" {
		t.Errorf("garbage: %+v", e)
	}
}
