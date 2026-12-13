// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const testScheme = "381b4222-f694-41f0-9685-ff5bb260df2e"

func TestAdminArgs(t *testing.T) {
	v0, v70, v2 := uint32(0), uint32(70), uint32(2)
	args := AdminArgs(strings.ToUpper(testScheme), []Saved{
		{Setting: SetPerfBoostMode, AC: &v0, DC: &v0},
		{Setting: SetProcThrottleMx, AC: &v70},
		{Setting: SetVideoIdle, AC: &v2}, // never passed to the helper
	})
	want := []string{testScheme, SetPerfBoostMode, "0", "0", SetProcThrottleMx, "70", "-"}
	if !slices.Equal(args, want) {
		t.Fatalf("args %v", args)
	}
	scheme, ws, err := ParseAdminArgs(args)
	if err != nil || scheme != testScheme || len(ws) != 2 || *ws[0].AC != 0 || *ws[1].AC != 70 || ws[1].DC != nil {
		t.Fatalf("parse: %v %v %+v", scheme, err, ws)
	}
	for _, bad := range [][]string{
		nil,
		{testScheme},
		{"not-a-guid", SetPerfBoostMode, "0", "0"},
		{testScheme + "x", SetPerfBoostMode, "0", "0"},
		{testScheme, SetVideoIdle, "0", "0"},                                         // only the two CPU settings
		{testScheme, SetPerfBoostMode, "7", "0"},                                     // boost is 0–6
		{testScheme, SetProcThrottleMx, "101", "-"},                                  // 0–100
		{testScheme, SetProcThrottleMx, "-1", "-"},                                   //
		{testScheme, SetProcThrottleMx, "070", "-"},                                  // canonical numbers only
		{testScheme, SetProcThrottleMx, "-", "-"},                                    // nothing to write
		{testScheme, SetProcThrottleMx, "50", "50", SetProcThrottleMx, "60", "60"},   // twice
		{testScheme, SetProcThrottleMx, "50", "50", "&", "calc.exe", "x"},            // anything else
		{testScheme, SetProcThrottleMx, "50", "50", SetPerfBoostMode, "0", "0", "x"}, // too many
	} {
		if _, _, err := ParseAdminArgs(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// Elevate writes the refused CPU settings after the user allowed it; Exit's refused restore of them goes through the
// helper too, and a setting Elevate never wrote is not elevated on Exit.
func TestElevateAndRestore(t *testing.T) {
	p, pr := newFakePower(), newFakeProcs()
	p.deny[SetPerfBoostMode], p.deny[SetProcThrottleMx] = true, true
	var calls [][]Saved
	helper := func(scheme string, values []Saved) error { // the elevated helper: writes past the refusal
		calls = append(calls, values)
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, v := range values {
			if v.AC != nil {
				p.vals[vkey(scheme, v.Setting, true)] = *v.AC
			}
			if v.DC != nil {
				p.vals[vkey(scheme, v.Setting, false)] = *v.DC
			}
		}
		return nil
	}
	defer func(f func(string, []Saved) error) { ElevateProcessorSettings = f }(ElevateProcessorSettings)
	ElevateProcessorSettings = helper
	e, _, _, _ := engine(t, p, pr)
	if _, err := e.Enter(Defaults(), Decision{On: true}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 || !e.NeedsAdmin() {
		t.Fatal("Enter elevated by itself")
	}
	steps, err := e.Elevate(Defaults())
	if err != nil || len(steps) != 2 || e.NeedsAdmin() {
		t.Fatalf("elevate: %v %+v", err, steps)
	}
	if p.get("saver", SetPerfBoostMode, true) != 0 || p.get("saver", SetProcThrottleMx, false) != 70 {
		t.Error("values not written")
	}
	if s := stepOf(e.LastSteps(), StepMax); s.Status != StatusOK || s.Code != "" {
		t.Errorf("last steps %+v", s)
	}
	if st := e.State(); !slices.ContainsFunc(st.Settings, func(s Saved) bool { return s.Setting == SetProcThrottleMx && s.Admin }) {
		t.Error("admin flag not saved")
	}
	out := e.Exit()
	if len(calls) != 2 || p.get("saver", SetPerfBoostMode, true) != 2 || p.get("saver", SetProcThrottleMx, false) != 100 {
		t.Fatalf("restore: %d calls, %d %d", len(calls), p.get("saver", SetPerfBoostMode, true), p.get("saver", SetProcThrottleMx, false))
	}
	if s := stepOf(out, StepBoost); s.Status != StatusOK || s.Detail != "Restored with admin rights" {
		t.Errorf("exit step %+v", s)
	}

	// declined: nothing marked, Exit doesn't ask again
	calls = nil
	ElevateProcessorSettings = func(string, []Saved) error { calls = append(calls, nil); return errors.New("declined") }
	e2, _, _, _ := engine(t, p, pr)
	e2.Enter(Defaults(), Decision{On: true})
	if _, err := e2.Elevate(Defaults()); err == nil || !e2.NeedsAdmin() {
		t.Fatal("a declined prompt counted")
	}
	e2.Exit()
	if len(calls) != 1 {
		t.Errorf("Exit elevated values never written: %d", len(calls))
	}
	// no helper / not on
	ElevateProcessorSettings = nil
	if _, err := e2.Elevate(Defaults()); err == nil {
		t.Error("elevate without helper")
	}
}

func TestDescendant(t *testing.T) {
	procs := map[int]Proc{
		10: {PID: 10, PPID: 1, Created: 100},  // the agent
		11: {PID: 11, PPID: 10, Created: 110}, // its shell
		12: {PID: 12, PPID: 11, Created: 120}, // node, under it
		20: {PID: 20, PPID: 1, Created: 50},   // something else
		30: {PID: 30, PPID: 10, Created: 90},  // pid 10 reused: this one is older than its "parent"
	}
	for _, c := range []struct {
		pid, anc int
		want     bool
	}{{12, 10, true}, {11, 10, true}, {10, 10, false}, {20, 10, false}, {30, 10, false}, {12, 0, false}, {12, 11, true}} {
		if got := Descendant(procs[c.pid], c.anc, procs); got != c.want {
			t.Errorf("%d under %d = %v", c.pid, c.anc, got)
		}
	}
}

func TestElevateConfig(t *testing.T) {
	c := Defaults()
	if c.Profile.Elevate != ElevateAsk {
		t.Fatal(c.Profile.Elevate)
	}
	c.Profile.Elevate = ""
	if v, p := Validate(c); v.Profile.Elevate != ElevateAsk || len(p) != 0 {
		t.Errorf("empty: %v %v", v.Profile.Elevate, p)
	}
	c.Profile.Elevate = "always"
	if v, p := Validate(c); v.Profile.Elevate != ElevateAsk || len(p) != 1 {
		t.Errorf("bad: %v %v", v.Profile.Elevate, p)
	}
	c.Profile.Elevate = ElevateNever
	if v, p := Validate(c); v.Profile.Elevate != ElevateNever || len(p) != 0 {
		t.Errorf("never: %v %v", v.Profile.Elevate, p)
	}
}
