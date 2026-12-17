// SPDX-License-Identifier: GPL-3.0-or-later

package orbitsaver

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

func TestStoreSwitchPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "orbit-saver.json")
	s := Open(path, false)
	if s.On() {
		t.Fatal("on without a file")
	}
	var seen []bool
	s.Watch(func(st State) { seen = append(seen, st.On) })
	if ch, err := s.Set(true, WhyBattery, t0); !ch || err != nil {
		t.Fatalf("Set on: %v %v", ch, err)
	}
	// by hand over the battery's: the hand's now, no second watch call
	if ch, _ := s.Set(true, WhyHand, t0.Add(time.Minute)); ch {
		t.Fatal("on again counted as a change")
	}
	if st := s.Get(); st.Why != WhyHand || !st.Since.Equal(t0) {
		t.Fatalf("state %+v", st)
	}
	// the battery can't take a hand switch-on back
	s.Set(true, WhyBattery, t0)
	if s.Get().Why != WhyHand {
		t.Fatal("battery took over the hand's switch")
	}
	if err := s.SetAutoBelow(20); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAutoBelow(95); err == nil {
		t.Fatal("95 % accepted")
	}
	r := Open(path, true)
	if !r.On() || !Active() || r.Get().AutoBelow != 20 {
		t.Fatalf("reopened %+v active=%v", r.Get(), Active())
	}
	r.Set(false, WhyHand, t0)
	if Active() || r.On() {
		t.Fatal("still on")
	}
	if st := Open(path, false).Get(); st.On || st.AutoBelow != 20 || !st.Since.IsZero() {
		t.Fatalf("off state %+v", st)
	}
	if len(seen) != 1 || !seen[0] {
		t.Fatalf("watch calls %v", seen)
	}
	r.SetAutoBelow(0)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an empty state leaves no file")
	}
}

func TestQueuePersistsAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.json")
	q := &Queue{Path: path}
	for _, k := range []string{"/m/a", "/m/b", "/m/a"} {
		if err := q.Add(Job{Kind: KindMeeting, Key: k}, t0); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.Add(Job{Kind: KindMeeting}, t0); err == nil {
		t.Fatal("a job without a key was queued")
	}
	// a new process reads the same queue
	q2 := &Queue{Path: path}
	if l := q2.List(); len(l) != 2 || l[0].Key != "/m/a" || l[1].Key != "/m/b" || !l[0].At.Equal(t0) {
		t.Fatalf("after restart %+v", l)
	}
	// b is still being recorded: it waits, without a try
	got := q2.Take(func(j Job) bool { return j.Key == "/m/b" })
	if len(got) != 1 || got[0].Key != "/m/a" || got[0].Tries != 1 {
		t.Fatalf("taken %+v", got)
	}
	q2.Done(KindMeeting, "/m/a")
	q3 := &Queue{Path: path}
	if l := q3.List(); len(l) != 1 || l[0].Key != "/m/b" || l[0].Tries != 0 {
		t.Fatalf("left %+v", l)
	}
	// a job never done is dropped after MaxTries
	for range MaxTries {
		q3.Take(nil)
	}
	if q3.Len() != 0 {
		t.Fatal("a failing job stays forever")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an empty queue leaves no file")
	}
}

func TestScanIntervals(t *testing.T) {
	cases := []struct {
		scan string
		base time.Duration
		want time.Duration
	}{
		{ScanDiscovery, 30 * time.Second, 2 * time.Minute},
		{ScanBattery, time.Minute, 5 * time.Minute},
		{ScanBluetooth, 90 * time.Second, 6 * time.Minute},
		{ScanWalkAway, 10 * time.Second, 30 * time.Second},
		{ScanHogs, time.Minute, 3 * time.Minute},
		{ScanLocation, 30 * time.Minute, time.Hour},
		{"unknown", time.Second, time.Second},
	}
	for _, c := range cases {
		if got := Interval(c.scan, c.base, false); got != c.base {
			t.Errorf("%s off: %v", c.scan, got)
		}
		if got := Interval(c.scan, c.base, true); got != c.want {
			t.Errorf("%s on: %v, want %v", c.scan, got, c.want)
		}
	}
	for _, s := range Scans() {
		if Factor(s) < 2 {
			t.Errorf("%s isn't slowed", s)
		}
	}
}

func TestBatteryRule(t *testing.T) {
	st := State{AutoBelow: 20}
	fired := false
	if _, ch := Auto(st, false, 10, false, &fired); ch {
		t.Fatal("a desktop switched")
	}
	if _, ch := Auto(st, true, 40, false, &fired); ch {
		t.Fatal("on above the level")
	}
	on, ch := Auto(st, true, 20, false, &fired)
	if !on || !ch {
		t.Fatal("not on at the level")
	}
	st.On, st.Why = true, WhyBattery
	// turned off by hand: it stays off for this discharge
	st.On, st.Why = false, ""
	if _, ch := Auto(st, true, 15, false, &fired); ch {
		t.Fatal("on again after the owner turned it off")
	}
	// charger: nothing to turn off (off), fired forgotten
	Auto(st, true, 16, true, &fired)
	if on, ch := Auto(st, true, 15, false, &fired); !on || !ch {
		t.Fatal("not on in the next discharge")
	}
	st.On, st.Why = true, WhyBattery
	if on, ch := Auto(st, true, 15, true, &fired); on || !ch {
		t.Fatal("the charger didn't turn the battery's switch-on off")
	}
	// by hand: the charger leaves it on
	st.Why = WhyHand
	if _, ch := Auto(st, true, 50, true, &fired); ch {
		t.Fatal("the charger turned off a hand switch-on")
	}
	// rule off
	if _, ch := Auto(State{}, true, 3, false, new(bool)); ch {
		t.Fatal("rule off, still switched")
	}
}
