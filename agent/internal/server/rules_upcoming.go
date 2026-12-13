// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"time"

	"orbit/internal/config"
	"orbit/internal/model"
)

// Status.upcoming (PROTOCOL 26.6): the routines that are about to run on this PC, so a phone can show
// "Sleep Desk PC in 4:12". Each pass of the rule loop works the list out again; a status update goes out only when
// the list changes or one of its times moves by more than upcomingMoved (an idle countdown slides while someone uses
// the PC, and pushing every 5 s for that would be noise).

const (
	upcomingAhead = time.Hour        // time triggers this close are listed
	upcomingMoved = 20 * time.Second // a time that moved less than this is not pushed again
	maxUpcoming   = 8
	waitSlack     = 30 * time.Second // a device's timer may start a little after the run asked for it
)

// ruleWait is a device action that a routine left waiting on its delay (the device's Status.pending holds it).
type ruleWait struct {
	rule, name, device, action string
	at, asked                  time.Time // when it runs; when the run asked for it
}

// upcomingWords name the delayable actions in "Sleep Desk PC".
var upcomingWords = map[string]string{model.ActShutdown: "Shut down", model.ActRestart: "Restart",
	model.ActSleep: "Sleep", model.ActHibernate: "Hibernate", model.ActLock: "Lock", model.ActLogoff: "Sign out of"}

// ruleWaiting remembers that a run of r asked device to do action after delay.
func (s *Server) ruleWaiting(r config.Rule, device, action string, delay time.Duration) {
	st := s.rulesSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.waits = slices.DeleteFunc(st.waits, func(w ruleWait) bool { return w.device == device })
	st.waits = append(st.waits, ruleWait{rule: r.ID, name: r.Name, device: device, action: action,
		at: s.opt.Now().Add(delay), asked: s.opt.Now()})
	if len(st.waits) > maxUpcoming {
		st.waits = st.waits[len(st.waits)-maxUpcoming:]
	}
}

// upcoming works out Status.upcoming for the active rules at now. It reads the registry, so st.mu must not be held.
func (s *Server) upcoming(rules []config.Rule, now time.Time) []model.Upcoming {
	st := s.rulesSt()
	st.mu.Lock()
	idle, idleAt := st.idle, st.idleAt
	waits := slices.Clone(st.waits)
	st.mu.Unlock()
	if idleAt.IsZero() {
		idle, idleAt = s.opt.UserIdle(), now
	}
	lastInput := idleAt.Add(-idle)

	var devs []model.Device
	if s.reg != nil {
		devs = s.reg.Snapshot(true)
	}
	name := func(id string) string {
		if id == config.AllPCs {
			return "every PC"
		}
		if i := slices.IndexFunc(devs, func(d model.Device) bool { return d.ID == id }); i >= 0 {
			return devs[i].Name
		}
		return ""
	}

	var out []model.Upcoming
	for _, r := range rules {
		if r.Trigger.Type != config.TrigTime {
			continue
		}
		if at, byIdle, ok := s.nextTimeRun(r, now, lastInput); ok {
			out = append(out, model.Upcoming{Rule: r.ID, Name: r.Name, What: ruleWhat(r, name), At: at.UTC(), Idle: byIdle})
		}
	}

	// Actions already waiting on their delay: the device's own Status.pending is the timer, so an entry stays only
	// while that device still shows the same action at about the same time (cancelled there = gone here).
	var keep []ruleWait
	for _, w := range waits {
		if !w.at.After(now) {
			continue
		}
		i := slices.IndexFunc(devs, func(d model.Device) bool { return d.ID == w.device })
		if i < 0 || devs[i].Pending == nil || devs[i].Pending.Action != w.action ||
			absDur(devs[i].Pending.At.Sub(w.at)) > waitSlack {
			if now.Sub(w.asked) < waitSlack { // just asked: the device may not have reported it yet
				keep = append(keep, w)
			}
			continue
		}
		keep = append(keep, w)
		what := w.name
		if word, ok := upcomingWords[w.action]; ok && devs[i].Name != "" {
			what = word + " " + devs[i].Name
		}
		out = append(out, model.Upcoming{Rule: w.rule, Name: w.name, What: what, At: devs[i].Pending.At.UTC(),
			Pending: w.device})
	}
	st.mu.Lock()
	st.waits = keep
	st.mu.Unlock()

	slices.SortStableFunc(out, func(a, b model.Upcoming) int { return a.At.Compare(b.At) })
	if len(out) > maxUpcoming {
		out = out[:maxUpcoming]
	}
	return out
}

// nextTimeRun: when time rule r runs next if that is within upcomingAhead and only the clock, or the clock and the
// PC's idle time, are missing. byIdle: the time is last input + the longest "PC idle" condition.
func (s *Server) nextTimeRun(r config.Rule, now, lastInput time.Time) (at time.Time, byIdle, ok bool) {
	t := r.Trigger
	hm, ok := parseHHMM(t.At)
	if !ok {
		return time.Time{}, false, false
	}
	need := time.Duration(0)
	for _, c := range r.Conditions {
		if c.Type == config.CondPCIdle {
			need = max(need, time.Duration(c.Min)*time.Minute)
		}
	}
	win := time.Duration(max(t.WindowMin, 1)) * time.Minute
	y, mo, d := now.Date()
	st := s.rulesSt()
	for _, day := range []int{-1, 0, 1} {
		start := time.Date(y, mo, d+day, hm/60, hm%60, 0, 0, now.Location())
		end := start.Add(win)
		if !end.After(now) || start.Sub(now) > upcomingAhead ||
			len(t.Days) > 0 && !slices.Contains(t.Days, int(start.Weekday())) {
			continue
		}
		st.mu.Lock()
		_, done := st.done[r.ID+"|time|"+start.Format("2006-01-02T15:04")]
		st.mu.Unlock()
		if done {
			continue
		}
		at, byIdle = start, false
		if need > 0 && lastInput.Add(need).After(at) {
			at, byIdle = lastInput.Add(need).Truncate(time.Second), true
		}
		if !at.Before(end) || !at.After(now) || at.Sub(now) > upcomingAhead || !s.otherConditionsAt(r, at) {
			continue
		}
		return at, byIdle, true
	}
	return time.Time{}, false, false
}

// otherConditionsAt: every condition of r except "PC idle" holds, the time ones at at and the others now.
func (s *Server) otherConditionsAt(r config.Rule, at time.Time) bool {
	for _, c := range r.Conditions {
		switch c.Type {
		case config.CondBetween, config.CondAfterDark:
			if !between(c.From, c.To, at) {
				return false
			}
		case config.CondNobodyHome, config.CondSomeoneHome, config.CondCodingOn:
			if !s.homeCondition(c.Type) {
				return false
			}
		}
	}
	return true
}

// ruleWhat says what r will do: "Sleep Desk PC" for a rule with one delayable device action, its name otherwise.
func ruleWhat(r config.Rule, name func(string) string) string {
	var acts []config.RuleAction
	for _, a := range r.Actions {
		if a.Type != config.ActWait {
			acts = append(acts, a)
		}
	}
	if len(acts) == 1 && acts[0].Type == config.ActDevice {
		if word, ok := upcomingWords[acts[0].Action]; ok {
			if n := name(acts[0].DeviceID); n != "" {
				return word + " " + n
			}
		}
	}
	return r.Name
}

// setUpcoming stores the new list and pushes a status update when it differs from the last one pushed.
func (s *Server) setUpcoming(list []model.Upcoming) {
	st := s.rulesSt()
	st.mu.Lock()
	changed := upcomingChanged(st.upcoming, list)
	if changed {
		st.upcoming = list
	}
	st.mu.Unlock()
	if changed {
		s.devicesChanged() // Status.upcoming
	}
}

// upcomingChanged: the lists name other routines, or a time moved by more than upcomingMoved.
func upcomingChanged(old, cur []model.Upcoming) bool {
	if len(old) != len(cur) {
		return true
	}
	for i := range old {
		a, b := old[i], cur[i]
		if a.Rule != b.Rule || a.What != b.What || a.Pending != b.Pending || a.Idle != b.Idle ||
			absDur(a.At.Sub(b.At)) > upcomingMoved {
			return true
		}
	}
	return false
}

// upcomingStatus is Status.upcoming: the stored list without the times already past.
func (s *Server) upcomingStatus() []model.Upcoming {
	if !s.featureOn("automation") {
		return nil
	}
	now := s.opt.Now()
	st := s.rulesSt()
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []model.Upcoming
	for _, u := range st.upcoming {
		if u.At.After(now) {
			out = append(out, u)
		}
	}
	return out
}
