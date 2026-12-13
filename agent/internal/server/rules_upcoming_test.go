// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/model"
)

// Status.upcoming lists time routines within the hour, idle countdowns (pushed again only when they move by more
// than 20 s) and actions already waiting on a device's timer.
func TestUpcoming(t *testing.T) {
	re := newRulesEnv(t)
	at := func(h, m, sec int) time.Time { return time.Date(2026, 11, 5, h, m, sec, 0, ist) }
	sleep := config.Rule{Name: "Bedtime", Enabled: true, Trigger: config.RuleTrigger{Type: "time", At: "23:00", WindowMin: 120},
		Conditions: []config.RuleCondition{{Type: "pc_idle", Min: 15}},
		Actions:    []config.RuleAction{{Type: "device", DeviceID: "self1", Action: "sleep"}}}
	soon := alertRule("Stretch", config.RuleTrigger{Type: "time", At: "22:40"})
	later := alertRule("Morning", config.RuleTrigger{Type: "time", At: "07:00"})
	night := alertRule("Night only", config.RuleTrigger{Type: "time", At: "22:50"},
		config.RuleCondition{Type: "between", From: "06:00", To: "12:00"})
	rules := re.putRules(t, sleep, soon, later, night)

	re.set(at(22, 30, 0), time.Minute)
	re.srv.checkRules()
	up := re.srv.upcomingStatus()
	if len(up) != 2 || up[0].Rule != rules[1].ID || up[0].What != "Stretch" || !up[0].At.Equal(at(22, 40, 0)) || up[0].Idle {
		t.Fatalf("before the window %+v", up)
	}
	if up[1].Rule != rules[0].ID || up[1].What != "Sleep "+re.cfg.Name() || !up[1].At.Equal(at(23, 0, 0)) {
		t.Fatalf("bedtime %+v", up[1])
	}

	// In the window, idle 5 min: it runs once the PC has been idle 15 min.
	re.set(at(23, 10, 0), 5*time.Minute)
	re.srv.checkRules()
	up = re.srv.upcomingStatus()
	if len(up) != 1 || !up[0].Idle || !up[0].At.Equal(at(23, 20, 0)) {
		t.Fatalf("idle countdown %+v", up)
	}
	// A touch 10 s later than the last one moves it 10 s: not pushed. Using the PC again moves it minutes: pushed.
	re.set(at(23, 10, 20), 5*time.Minute+10*time.Second)
	re.srv.checkRules()
	if up = re.srv.upcomingStatus(); !up[0].At.Equal(at(23, 20, 0)) {
		t.Fatalf("small move pushed %+v", up)
	}
	re.set(at(23, 10, 40), 0)
	re.srv.checkRules()
	if up = re.srv.upcomingStatus(); !up[0].At.Equal(at(23, 25, 40)) {
		t.Fatalf("moved countdown %+v", up)
	}
	// Ten minutes before the window ends the idle time can't be reached any more: nothing.
	re.set(time.Date(2026, 11, 6, 0, 50, 0, 0, ist), 0)
	re.srv.checkRules()
	if up = re.srv.upcomingStatus(); len(up) != 0 {
		t.Fatalf("after the window %+v", up)
	}

	// A run left "sleep in 10 min" waiting on this PC's timer: listed with a link to Status.pending, until cancelled.
	now := re.srv.opt.Now()
	re.srv.pw.mu.Lock()
	re.srv.pw.pending = &model.Pending{Action: "sleep", At: now.Add(10 * time.Minute).UTC()}
	re.srv.pw.mu.Unlock()
	re.srv.ruleWaiting(rules[0], "self1", "sleep", 10*time.Minute)
	re.srv.checkRules()
	up = re.srv.upcomingStatus()
	if len(up) != 1 || up[0].Pending != "self1" || up[0].What != "Sleep "+re.cfg.Name() || !up[0].At.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("waiting action %+v", up)
	}
	re.srv.pw.mu.Lock()
	re.srv.pw.pending = nil
	re.srv.pw.mu.Unlock()
	re.set(now.Add(time.Minute), 0)
	re.srv.checkRules()
	if up = re.srv.upcomingStatus(); len(up) != 0 {
		t.Fatalf("cancelled action still listed %+v", up)
	}

	// Smart triggers off here: no list.
	re.set(at(22, 30, 0), time.Minute)
	re.srv.checkRules()
	if len(re.srv.upcomingStatus()) == 0 {
		t.Fatal("list not back")
	}
	re.cfg.Update(func(c *config.Config) error { c.FeaturesOff = append(c.FeaturesOff, "automation"); return nil })
	re.srv.checkRules()
	if up = re.srv.upcomingStatus(); len(up) != 0 {
		t.Fatalf("feature off %+v", up)
	}
}

func TestUpcomingChanged(t *testing.T) {
	t0 := time.Date(2026, 11, 5, 22, 0, 0, 0, time.UTC)
	a := []model.Upcoming{{Rule: "r:1", What: "Sleep R", At: t0}}
	if upcomingChanged(a, []model.Upcoming{{Rule: "r:1", What: "Sleep R", At: t0.Add(20 * time.Second)}}) {
		t.Error("20 s counted as a move")
	}
	if !upcomingChanged(a, []model.Upcoming{{Rule: "r:1", What: "Sleep R", At: t0.Add(-21 * time.Second)}}) {
		t.Error("21 s earlier not a move")
	}
	if !upcomingChanged(a, nil) || !upcomingChanged(a, []model.Upcoming{{Rule: "r:2", What: "Sleep R", At: t0}}) {
		t.Error("another list not a change")
	}
}
