// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"testing"
	"time"
	_ "time/tzdata"
)

var kolkata = mustZone("Asia/Kolkata")

func mustZone(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

// at is a local time in loc: 2026-12-14 is a Monday.
func at(loc *time.Location, day, hh, mm int) time.Time {
	return time.Date(2026, 12, 14+day, hh, mm, 0, 0, loc)
}

func TestInWindowMidnightAndDays(t *testing.T) {
	night := []Window{{Start: "22:00", End: "06:00", Days: []string{"fri"}}} // Friday 22:00 → Saturday 06:00
	for _, tc := range []struct {
		when time.Time
		want bool
	}{
		{at(kolkata, 4, 21, 59), false}, // Fri 21:59
		{at(kolkata, 4, 22, 0), true},   // Fri 22:00
		{at(kolkata, 4, 23, 30), true},
		{at(kolkata, 5, 3, 0), true},  // Sat 03:00: the Friday window
		{at(kolkata, 5, 6, 0), false}, // Sat 06:00: ended
		{at(kolkata, 5, 22, 30), false},
		{at(kolkata, 3, 3, 0), false}, // Thu 03:00: Wednesday has no window
		{at(kolkata, 6, 3, 0), false}, // Sun 03:00: Saturday has no window
	} {
		if got, _ := InWindow(tc.when, night); got != tc.want {
			t.Errorf("%s: in %v", tc.when.Format("Mon 15:04"), got)
		}
	}
	if _, end := InWindow(at(kolkata, 5, 3, 0), night); !end.Equal(at(kolkata, 5, 6, 0)) {
		t.Errorf("end %v", end)
	}
	day := []Window{{Start: "09:00", End: "17:00", Days: []string{"mon", "tue", "wed", "thu", "fri"}}}
	if in, _ := InWindow(at(kolkata, 5, 12, 0), day); in {
		t.Error("Saturday noon in a weekday window")
	}
	if in, _ := InWindow(at(kolkata, 0, 12, 0), day); !in {
		t.Error("Monday noon not in it")
	}
	// several windows: either holds
	two := []Window{{Start: "09:00", End: "11:00", Days: Days}, {Start: "14:00", End: "15:00", Days: Days}}
	for h, want := range map[int]bool{8: false, 10: true, 12: false, 14: true, 15: false} {
		if in, _ := InWindow(at(kolkata, 0, h, 30), two); in != want && h != 15 || h == 15 && in {
			t.Errorf("%d:30 in %v", h, in)
		}
	}
	if n := NextWindowStart(at(kolkata, 0, 12, 0), two); !n.Equal(at(kolkata, 0, 14, 0)) {
		t.Errorf("next %v", n)
	}
	if n := NextWindowStart(at(kolkata, 0, 16, 0), two); !n.Equal(at(kolkata, 1, 9, 0)) {
		t.Errorf("next tomorrow %v", n)
	}
	if n := NextWindowStart(at(kolkata, 0, 12, 0), nil); !n.IsZero() {
		t.Errorf("next with no window %v", n)
	}
}

func cfgWith(f func(c *Config)) Config {
	c := Defaults()
	f(&c)
	return c
}

func TestDecideAutoCombos(t *testing.T) {
	idle, busy := 15*time.Minute, 30*time.Second
	night, noon := at(kolkata, 0, 22, 0), at(kolkata, 0, 12, 0) // outside / inside 09:00–17:00
	for _, tc := range []struct {
		when   string
		on     string
		now    time.Time
		idle   time.Duration
		wantOn bool
	}{
		{"outside+idle", OutsideCheapAndIdle, night, idle, true},
		{"outside+busy", OutsideCheapAndIdle, night, busy, false},
		{"inside+idle", OutsideCheapAndIdle, noon, idle, false},
		{"inside+busy", OutsideCheapAndIdle, noon, busy, false},
		{"outside+idle", OutsideCheap, night, idle, true},
		{"outside+busy", OutsideCheap, night, busy, true},
		{"inside+idle", OutsideCheap, noon, idle, false},
		{"outside+idle", IdleOnly, night, idle, true},
		{"inside+idle", IdleOnly, noon, idle, true},
		{"inside+busy", IdleOnly, noon, busy, false},
	} {
		c := cfgWith(func(c *Config) { c.Schedule.AutoOnWhen = tc.on })
		d, st := Decide(tc.now, c, tc.idle, nil, nil, AutoState{})
		if d.On != tc.wantOn || d.On && (d.Source != ByAuto || !st.On) {
			t.Errorf("%s %s: %+v %+v", tc.on, tc.when, d, st)
		}
	}
	// exactly idleMinutes is enough
	if d, _ := Decide(night, Defaults(), 10*time.Minute, nil, nil, AutoState{}); !d.On {
		t.Error("10 min idle")
	}
	if d, _ := Decide(night, Defaults(), 10*time.Minute-time.Second, nil, nil, AutoState{}); d.On {
		t.Error("9:59 idle")
	}
}

func TestDecideExitsAndHolds(t *testing.T) {
	c := Defaults()
	night := at(kolkata, 0, 22, 0)
	d, st := Decide(night, c, 20*time.Minute, nil, nil, AutoState{})
	if !d.On {
		t.Fatal("not on")
	}
	// on via auto: idle under idleMinutes but over a minute keeps it on (exit only on activity)
	if d, st = Decide(night.Add(time.Minute), c, 2*time.Minute, nil, nil, st); !d.On {
		t.Error("ended at 2 min idle")
	}
	// the user is back: off, and it waits for idleMinutes again even in outsideCheapWindows
	if d, st = Decide(night.Add(2*time.Minute), c, 5*time.Second, nil, nil, st); d.On || !st.Back {
		t.Errorf("didn't end on activity: %+v %+v", d, st)
	}
	o := cfgWith(func(c *Config) { c.Schedule.AutoOnWhen = OutsideCheap })
	if d, _ := Decide(night.Add(3*time.Minute), o, 2*time.Minute, nil, nil, AutoState{Back: true}); d.On {
		t.Error("came back on 2 min after the user left")
	}
	if d, st2 := Decide(night.Add(15*time.Minute), o, 10*time.Minute, nil, nil, AutoState{Back: true}); !d.On || st2.Back {
		t.Errorf("not on again after idleMinutes: %+v %+v", d, st2)
	}
	// exitWhenUserActive off: activity doesn't end it, a cheap window does
	k := cfgWith(func(c *Config) { c.Schedule.ExitWhenUserActive = false })
	_, st = Decide(night, k, 20*time.Minute, nil, nil, AutoState{})
	if d, st = Decide(night.Add(time.Minute), k, time.Second, nil, nil, st); !d.On {
		t.Error("activity ended it with exitWhenUserActive off")
	}
	morning := at(kolkata, 1, 9, 0)
	if d, st = Decide(morning, k, 20*time.Minute, nil, nil, st); d.On || st.On || !d.Until.Equal(at(kolkata, 1, 17, 0)) {
		t.Errorf("cheap window didn't end it: %+v %+v", d, st)
	}
	// idleOnly ignores the windows
	i := cfgWith(func(c *Config) { c.Schedule.AutoOnWhen = IdleOnly })
	_, st = Decide(night, i, 20*time.Minute, nil, nil, AutoState{})
	if d, _ = Decide(morning, i, 20*time.Minute, nil, nil, st); !d.On {
		t.Error("idleOnly ended at a cheap window")
	}
}

func TestDecideManualAndPause(t *testing.T) {
	c := Defaults()
	noon := at(kolkata, 0, 12, 0) // a cheap window: auto says off
	m := &Manual{On: true, Until: noon.Add(time.Hour)}
	if d, _ := Decide(noon, c, 0, m, nil, AutoState{}); !d.On || d.Source != ByManual || !d.Until.Equal(m.Until) {
		t.Errorf("manual on: %+v", d)
	}
	if d, _ := Decide(noon.Add(time.Hour), c, 0, m, nil, AutoState{}); d.On {
		t.Errorf("manual didn't expire: %+v", d)
	}
	// no end
	if d, _ := Decide(noon.Add(48*time.Hour), c, 0, &Manual{On: true}, nil, AutoState{}); !d.On {
		t.Error("manual without end")
	}
	// off by hand wins over auto
	night := at(kolkata, 0, 22, 0)
	if d, _ := Decide(night, c, time.Hour, &Manual{On: false, Until: night.Add(time.Hour)}, nil, AutoState{}); d.On || d.Source != ByManual {
		t.Errorf("manual off: %+v", d)
	}
	// the test source
	if d, _ := Decide(noon, c, 0, &Manual{On: true, Until: noon.Add(5 * time.Minute), Source: ByTest}, nil, AutoState{}); !d.On || d.Source != ByTest {
		t.Errorf("test: %+v", d)
	}
	// schedule modes off and manual: only by hand
	for _, mode := range []string{ModeOff, ModeManual} {
		mc := cfgWith(func(c *Config) { c.Schedule.Mode = mode })
		if d, _ := Decide(night, mc, time.Hour, nil, nil, AutoState{}); d.On {
			t.Errorf("%s turned on by itself", mode)
		}
		if d, _ := Decide(night, mc, 0, &Manual{On: true}, nil, AutoState{}); !d.On {
			t.Errorf("%s: manual didn't work", mode)
		}
	}
	// a pause beats everything, then ends
	p := &Pause{Until: night.Add(20 * time.Minute), By: "Claude Code", Reason: "full build"}
	d, _ := Decide(night, c, time.Hour, &Manual{On: true}, p, AutoState{On: true})
	if d.On || d.Source != ByPause || d.Reason != "Claude Code paused Coding mode: full build" {
		t.Errorf("pause: %+v", d)
	}
	if d, _ := Decide(night.Add(20*time.Minute), c, time.Hour, nil, p, AutoState{}); !d.On {
		t.Errorf("after the pause: %+v", d)
	}
}

// On the day clocks go back or forward the window still starts at its wall-clock time.
func TestDecideDST(t *testing.T) {
	ny := mustZone("America/New_York")
	w := []Window{{Start: "01:30", End: "03:00", Days: Days}}
	// 2026-03-08: 02:00 → 03:00 (spring forward); 2026-11-01: 02:00 → 01:00 (fall back)
	spring := time.Date(2026, 3, 8, 1, 45, 0, 0, ny)
	if in, end := InWindow(spring, w); !in || !end.Equal(time.Date(2026, 3, 8, 3, 0, 0, 0, ny)) || end.Sub(spring) != 15*time.Minute {
		t.Errorf("spring: %v %v (%v)", in, end, end.Sub(spring))
	}
	fall := time.Date(2026, 11, 1, 1, 45, 0, 0, ny) // the first 01:45 (EDT)
	if in, _ := InWindow(fall, w); !in {
		t.Error("fall back 01:45")
	}
	if in, _ := InWindow(fall.Add(80*time.Minute), w); !in { // 02:05 EST: still before 03:00
		t.Error("fall back 02:05")
	}
	// a daily 09:00–17:00 window on both days is 09:00 local
	c := Defaults()
	for _, d := range []time.Time{time.Date(2026, 3, 8, 8, 59, 0, 0, ny), time.Date(2026, 11, 1, 8, 59, 0, 0, ny)} {
		if dec, _ := Decide(d, c, time.Hour, nil, nil, AutoState{}); !dec.On {
			t.Errorf("%v: off before the window", d)
		}
		if dec, _ := Decide(d.Add(time.Minute), c, time.Hour, nil, nil, AutoState{}); dec.On {
			t.Errorf("%v: on in the window", d)
		}
	}
	// next start across the change
	if n := NextWindowStart(time.Date(2026, 3, 7, 18, 0, 0, 0, ny), c.Schedule.CheapWindows); !n.Equal(time.Date(2026, 3, 8, 9, 0, 0, 0, ny)) {
		t.Errorf("next %v", n)
	}
}

func TestScheduler(t *testing.T) {
	var s Scheduler
	night := at(kolkata, 0, 22, 0)
	c := Defaults()
	if !s.Next(night, c, time.Hour, nil, nil).On {
		t.Fatal("off")
	}
	if !s.Next(night.Add(time.Minute), c, 2*time.Minute, nil, nil).On {
		t.Error("Scheduler forgot it was on via auto")
	}
	s.Reset()
	if s.Next(night.Add(2*time.Minute), c, 2*time.Minute, nil, nil).On {
		t.Error("Reset kept the state")
	}
}

func TestNightSleep(t *testing.T) {
	c := cfgWith(func(c *Config) { c.NightSleep.Enabled = true })
	if !ShouldSleep(c, 30*time.Minute, false) || ShouldSleep(c, 29*time.Minute, false) || ShouldSleep(c, time.Hour, true) {
		t.Error("night sleep")
	}
	c.NightSleep.OnlyWhenNoAgentRunning = false
	if !ShouldSleep(c, time.Hour, true) || ShouldSleep(Defaults(), 10*time.Hour, false) {
		t.Error("night sleep without the agent rule / disabled")
	}
}

// AutoIn: only the time away missing gives a wait; a cheap window, another mode or already on give none.
func TestSchedulerAutoIn(t *testing.T) {
	var s Scheduler
	night, noon := at(kolkata, 0, 22, 0), at(kolkata, 0, 12, 0)
	c := Defaults() // auto, outside cheap windows and away 10 min
	if left, ok := s.AutoIn(night, c, 3*time.Minute); !ok || left != 7*time.Minute {
		t.Errorf("night, away 3 min: %v %v", left, ok)
	}
	if _, ok := s.AutoIn(noon, c, 3*time.Minute); ok {
		t.Error("a cheap window: waiting doesn't turn it on")
	}
	if _, ok := s.AutoIn(night, c, time.Hour); ok {
		t.Error("away long enough: nothing to wait for")
	}
	m := cfgWith(func(c *Config) { c.Schedule.Mode = ModeManual })
	if _, ok := s.AutoIn(night, m, 3*time.Minute); ok {
		t.Error("manual schedule")
	}
}
