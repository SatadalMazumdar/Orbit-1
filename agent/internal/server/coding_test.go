// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/auth"
	"orbit/internal/codingmode"
	"orbit/internal/model"
	"orbit/internal/platform"
	"orbit/internal/registry"
)

// codingFake is a PC for Coding mode: a power plan and a process table in memory.
type codingFake struct {
	mu     sync.Mutex
	vals   map[string]uint32
	procs  []codingmode.Proc
	dead   map[int]bool
	eff    map[int]bool
	closed []int
	sysOn  bool
}

func (f *codingFake) alive(pid int, created int64) bool {
	for _, p := range f.procs {
		if p.PID == pid && (created == 0 || p.Created == created) && !f.dead[pid] {
			return true
		}
	}
	return false
}

func newCodingFake(t *testing.T, dir string) (*codingmode.Engine, *codingFake) {
	f := &codingFake{vals: map[string]uint32{}, dead: map[int]bool{}, eff: map[int]bool{}}
	key := func(s, set string, ac bool) string { return fmt.Sprint(s, set, ac) }
	e := &codingmode.Engine{Path: filepath.Join(dir, "coding-state.json"), Self: 1,
		SystemAwake: func(on bool) error { f.mu.Lock(); f.sysOn = on; f.mu.Unlock(); return nil },
		Power: codingmode.Power{
			ActiveScheme: func() (string, error) { return "plan", nil },
			Read: func(s, sub, set string, ac bool) (uint32, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				if v, ok := f.vals[key(s, set, ac)]; ok {
					return v, nil
				}
				return 100, nil
			},
			Write: func(s, sub, set string, ac bool, v uint32) error {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.vals[key(s, set, ac)] = v
				return nil
			},
			Apply: func(string) error { return nil },
		},
		Procs: codingmode.Procs{
			List: func() ([]codingmode.Proc, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				var out []codingmode.Proc
				for _, p := range f.procs {
					if !f.dead[p.PID] {
						out = append(out, p)
					}
				}
				return out, nil
			},
			Foreground: func() int { return 0 },
			ReadPriority: func(pid int, created int64) (uint32, *codingmode.Throttle, error) {
				return 0x20, nil, nil
			},
			SetEfficiency: func(pid int, created int64) error { f.mu.Lock(); f.eff[pid] = true; f.mu.Unlock(); return nil },
			Restore: func(pid int, created int64, c uint32, t *codingmode.Throttle) error {
				f.mu.Lock()
				f.eff[pid] = false
				f.mu.Unlock()
				return nil
			},
			Close: func(pid int, created int64) (string, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.closed = append(f.closed, pid)
				f.dead[pid] = true
				return "closed its window", nil
			},
			Alive:       func(pid int, created int64) bool { f.mu.Lock(); defer f.mu.Unlock(); return f.alive(pid, created) },
			Terminate:   func(pid int, created int64) error { f.mu.Lock(); f.dead[pid] = true; f.mu.Unlock(); return nil },
			KillTree:    func(pid int, created int64) error { f.mu.Lock(); f.dead[pid] = true; f.mu.Unlock(); return nil },
			CommandLine: func(pid int, created int64) (string, string) { return "miner.exe --all", `C:\w` },
		},
	}
	return e, f
}

// burn adds pct % of the whole processor for d to pid.
func (f *codingFake) burn(pid int, pct float64, d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.procs {
		if f.procs[i].PID == pid {
			f.procs[i].CPU += time.Duration(pct / 100 * float64(runtime.NumCPU()) * float64(d))
		}
	}
}

type codingEnv struct {
	*env
	fake  *codingFake
	now   time.Time
	idle  time.Duration
	clkMu sync.Mutex
}

func newCodingEnv(t *testing.T) *codingEnv {
	ce := &codingEnv{now: time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local), idle: time.Hour}
	dir := t.TempDir()
	eng, fake := newCodingFake(t, dir)
	ce.fake = fake
	ce.env = newEnv(t, func(o *Options, _ *registry.Options) {
		o.Coding = eng
		o.Now = func() time.Time { ce.clkMu.Lock(); defer ce.clkMu.Unlock(); return ce.now }
		o.UserIdle = func() time.Duration { ce.clkMu.Lock(); defer ce.clkMu.Unlock(); return ce.idle }
	})
	return ce
}

func (ce *codingEnv) advance(d time.Duration) {
	ce.clkMu.Lock()
	ce.now = ce.now.Add(d)
	ce.clkMu.Unlock()
}

func (ce *codingEnv) featureOn(t *testing.T) {
	t.Helper()
	if w := ce.req("PUT", "/api/features", local, testKey, `{"id":"coding","on":true}`); w.Code != 200 {
		t.Fatalf("feature on: %d %s", w.Code, w.Body)
	}
}

func (ce *codingEnv) view(t *testing.T) codingView {
	t.Helper()
	w := ce.req("GET", "/api/coding", local, testKey, "")
	var v codingView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("GET /api/coding: %d %s", w.Code, w.Body)
	}
	return v
}

func TestCodingOffByDefault(t *testing.T) {
	ce := newCodingEnv(t)
	if w := ce.req("GET", "/api/coding", local, testKey, ""); w.Code != 403 || errorOf(t, w) != "module off" {
		t.Errorf("GET while off: %d %s", w.Code, w.Body)
	}
	if acts := SupportedActions(ce.cfg.Get(), false, false); slices.Contains(acts, model.ActCodingOn) {
		t.Errorf("coding_on listed while off: %v", acts)
	}
	if w := ce.req("POST", "/api/action", local, testKey, `{"action":"coding_on"}`); w.Code != 403 {
		t.Errorf("coding_on while off: %d %s", w.Code, w.Body)
	}
	ce.srv.codingStep(context.Background())
	if ce.srv.coding().eng.Running() {
		t.Error("on while the feature is off")
	}
}

func TestCodingRoutesAndManual(t *testing.T) {
	ce := newCodingEnv(t)
	defer func(g string) { goos = g }(goos)
	goos = "windows"
	ce.featureOn(t)
	v := ce.view(t)
	if v.Config.Schedule.Mode != "auto" || v.Status == nil || v.Status.On || v.OS != "windows" {
		t.Fatalf("view %+v", v)
	}
	// settings: a partial change, a bad value back to its default, then reset
	w := ce.req("PUT", "/api/coding", local, testKey, `{"watchdog":{"cpuPercent":40,"gpuPercent":0}}`)
	var pv codingView
	json.Unmarshal(w.Body.Bytes(), &pv)
	if w.Code != 200 || pv.Config.Watchdog.CPUPercent != 40 || pv.Config.Watchdog.GPUPercent != 25 || len(pv.Problems) != 1 ||
		ce.cfg.Get().CodingMode.Watchdog.CPUPercent != 40 || pv.Config.Schedule.IdleMinutes != 10 {
		t.Errorf("put: %d %+v %v", w.Code, pv.Config.Watchdog, pv.Problems)
	}
	if w := ce.req("PUT", "/api/coding", local, testKey, `{"reset":true}`); w.Code != 200 || ce.cfg.Get().CodingMode.Watchdog.CPUPercent != 25 {
		t.Errorf("reset: %d", w.Code)
	}
	if w := ce.req("PUT", "/api/coding", local, testKey, `{"schedule":{"idleMinutes":"ten"}}`); w.Code != 400 {
		t.Errorf("wrong type: %d", w.Code)
	}
	// the dry run changes nothing
	w = ce.req("GET", "/api/coding/dryrun", local, testKey, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"planned"`) || len(ce.fake.vals) != 0 {
		t.Errorf("dryrun %d %s", w.Code, w.Body)
	}
	// noon is a cheap window: auto keeps it off; by hand for 30 min it is on
	ce.srv.codingStep(context.Background())
	if ce.srv.coding().eng.Running() {
		t.Fatal("on in a cheap window")
	}
	w = ce.req("POST", "/api/coding/mode", local, testKey, `{"on":true,"minutes":30}`)
	if w.Code != 200 || !ce.srv.coding().eng.Running() || !ce.fake.sysOn {
		t.Fatalf("mode on: %d %s", w.Code, w.Body)
	}
	st := ce.srv.codingStatus()
	if !st.On || st.Source != "manual" || st.Until == "" || st.Schedule != "auto" {
		t.Errorf("status %+v", st)
	}
	var full model.Status
	ce.srv.live(&full)
	full.Actions = SupportedActions(ce.cfg.Get(), false, false)
	ce.srv.live(&full)
	if full.CodingMode == nil || !full.CodingMode.On {
		t.Errorf("Status.codingMode %+v", full.CodingMode)
	}
	// 30 min later it ends by itself and everything comes back
	ce.advance(31 * time.Minute)
	ce.srv.codingStep(context.Background())
	if ce.srv.coding().eng.Running() || ce.fake.sysOn {
		t.Error("still on after its time")
	}
	// the action, as a phone sends it: until a clock time, then off
	if w := ce.req("POST", "/api/action", local, testKey, `{"action":"coding_on","until":"18:00"}`); w.Code != 200 || !ce.srv.coding().eng.Running() {
		t.Fatalf("coding_on: %d %s", w.Code, w.Body)
	}
	if w := ce.req("POST", "/api/action", local, testKey, `{"action":"coding_on","until":"25:00"}`); w.Code != 400 {
		t.Errorf("bad until: %d", w.Code)
	}
	if w := ce.req("POST", "/api/action", local, testKey, `{"action":"coding_off"}`); w.Code != 200 || ce.srv.coding().eng.Running() {
		t.Fatalf("coding_off: %d %s", w.Code, w.Body)
	}
	if m := ce.srv.coding().eng.State().Manual; m == nil || m.On || m.Until.IsZero() {
		t.Errorf("off in auto mode should hold until the next cheap window: %+v", m)
	}
	// another device: power for the mode, never the dashboard's own routes
	if w := ce.req("POST", "/api/coding/mode", tsPeer, testKey, `{"on":true}`); w.Code != 200 {
		t.Errorf("peer mode: %d %s", w.Code, w.Body)
	}
	if w := ce.req("GET", "/api/coding", tsPeer, testKey, ""); w.Code != 403 {
		t.Errorf("peer read the settings: %d", w.Code)
	}
	ce.setPerm("peer1", auth.PermPower, auth.Deny)
	if w := ce.req("POST", "/api/coding/mode", tsPeer, testKey, `{"on":false}`); w.Code != 403 {
		t.Errorf("peer without power: %d", w.Code)
	}
	// the 5-minute test
	ce.srv.coding().eng.SetManual(nil)
	ce.srv.coding().eng.Exit()
	w = ce.req("POST", "/api/coding/test", local, testKey, "")
	var tv struct {
		Steps []codingmode.Step
		On    bool
	}
	json.Unmarshal(w.Body.Bytes(), &tv)
	if w.Code != 200 || !tv.On || len(tv.Steps) < 5 || ce.srv.codingStatus().Source != "test" {
		t.Fatalf("test: %d %s", w.Code, w.Body)
	}
	ce.advance(5 * time.Minute)
	ce.srv.codingStep(context.Background())
	if ce.srv.coding().eng.Running() {
		t.Error("the test didn't end")
	}
	// the log has it all, newest first
	w = ce.req("GET", "/api/coding/log?n=50", local, testKey, "")
	var lv struct{ Entries []CodingLogEntry }
	json.Unmarshal(w.Body.Bytes(), &lv)
	kinds := []string{}
	for _, e := range lv.Entries {
		kinds = append(kinds, e.Kind)
	}
	if len(lv.Entries) < 6 || lv.Entries[0].Kind != "exit" || !slices.Contains(kinds, "test") || !slices.Contains(kinds, "enter") || !slices.Contains(kinds, "exit") {
		t.Errorf("log %v", kinds)
	}
	// turning the feature off ends the mode
	ce.req("POST", "/api/coding/mode", local, testKey, `{"on":true}`)
	ce.req("PUT", "/api/features", local, testKey, `{"id":"coding","on":false}`)
	ce.srv.codingStep(context.Background())
	if ce.srv.coding().eng.Running() {
		t.Error("on after the feature was turned off")
	}
}

func TestCodingPause(t *testing.T) {
	ce := newCodingEnv(t)
	ce.featureOn(t)
	ce.req("POST", "/api/coding/mode", local, testKey, `{"on":true}`)
	if err := ce.srv.codingPause(90, "Claude Code", "x"); err == nil {
		t.Error("a 90-minute pause")
	}
	if err := ce.srv.codingPause(20, "Claude Code", "full build"); err != nil {
		t.Fatal(err)
	}
	st := ce.srv.codingStatus()
	if st.On || st.PausedBy != "Claude Code" || st.PausedUntil == "" || st.Source != "pause" {
		t.Errorf("paused: %+v", st)
	}
	if i := slices.IndexFunc(ce.srv.Cards(), func(c platform.IslandCard) bool { return c.ID == codingPauseCard }); i < 0 ||
		ce.srv.Cards()[i].Text != "Claude Code paused Coding mode for 20 min: full build" {
		t.Errorf("pause card %+v", ce.srv.Cards())
	}
	ce.advance(21 * time.Minute)
	ce.srv.codingStep(context.Background())
	if st := ce.srv.codingStatus(); !st.On || st.PausedBy != "" {
		t.Errorf("after the pause: %+v", st)
	}
}

// A hog outside auto mode: a card and a phone question ask; Kill needs a second tap; the kill is reported.
func TestCodingWatchdogCardsAndKill(t *testing.T) {
	ce := newCodingEnv(t)
	ce.featureOn(t)
	ce.phoneAuth(t, "android-1")
	ce.fake.procs = []codingmode.Proc{{PID: 50, PPID: 4, Name: "miner.exe", Created: 500, Owner: codingmode.OwnerSelf},
		{PID: 4, Name: "explorer.exe", Created: 4, Owner: codingmode.OwnerSelf}}
	ce.srv.codingStep(context.Background())
	for i := 0; i < 11; i++ {
		ce.advance(time.Minute)
		ce.fake.burn(50, 60, time.Minute)
		ce.srv.codingStep(context.Background())
	}
	card := func() (platform.IslandCard, bool) {
		for _, c := range ce.srv.Cards() {
			if c.ID == codingCardPrefix+"50" {
				return c, true
			}
		}
		return platform.IslandCard{}, false
	}
	c, ok := card()
	if !ok || c.Title != "miner.exe is using a lot of power" || len(c.Buttons) != 3 || !strings.Contains(c.Text, "60% CPU for 10 min") {
		t.Fatalf("card %+v (%v)", c, ce.srv.Cards())
	}
	// the phones got the question
	q := ce.codingQ(t)
	if q == nil || q.Agent != codingAgent || !slices.Equal(q.Options, []string{"Throttle", "Kill", "Ignore", "Always ignore"}) {
		t.Fatalf("question %+v", q)
	}
	// a phone without "commands" can't answer it
	ce.setPerm("android-1", auth.PermCommands, auth.Deny)
	if w := ce.asPhone(t, "android-1", "POST", "/api/agent/messages/"+q.ID+"/answer", `{"answer":"Kill"}`); w.Code != 403 {
		t.Errorf("answer without commands: %d %s", w.Code, w.Body)
	}
	ce.setPerm("android-1", auth.PermCommands, auth.Allow)
	// Kill on the phone asks again
	if w := ce.asPhone(t, "android-1", "POST", "/api/agent/messages/"+q.ID+"/answer", `{"answer":"Kill"}`); w.Code != 200 {
		t.Fatalf("answer: %d %s", w.Code, w.Body)
	}
	q2 := ce.codingQ(t)
	if q2 == nil || q2.ID == q.ID || q2.Title != "Kill miner.exe?" || len(ce.fake.closed) != 0 {
		t.Fatalf("confirm question %+v", q2)
	}
	if c, _ := card(); c.Title != "Kill miner.exe?" || c.Buttons[0].ID != "confirm:kill" {
		t.Errorf("confirm card %+v", c)
	}
	// confirmed on the island: the phone's question goes, the process is closed and reported
	ce.srv.cardClicked(codingCardPrefix+"50", "confirm:kill")
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, ok := card()
		if ok && strings.HasPrefix(c.Title, "Killed miner.exe") {
			if len(c.Buttons) != 1 || c.Buttons[0].Label != "Restart it" {
				t.Errorf("report card %+v", c)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no report card: %+v", ce.srv.Cards())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if ce.codingQ(t) != nil || !slices.Equal(ce.fake.closed, []int{50}) {
		t.Errorf("question still open or not closed: %v", ce.fake.closed)
	}
	// the API: a kill needs confirm; unknown pid 404
	ce.fake.procs = append(ce.fake.procs, codingmode.Proc{PID: 60, Name: "b.exe", Created: 600, Owner: codingmode.OwnerSelf})
	ce.advance(time.Minute)
	ce.srv.codingStep(context.Background())
	if w := ce.req("POST", "/api/coding/hogs/60/kill", local, testKey, `{}`); w.Code != 400 {
		t.Errorf("kill without confirm: %d", w.Code)
	}
	if w := ce.req("POST", "/api/coding/hogs/999/throttle", local, testKey, ``); w.Code != 404 {
		t.Errorf("unknown pid: %d %s", w.Code, w.Body)
	}
	if w := ce.req("POST", "/api/coding/hogs/60/throttle", local, testKey, ``); w.Code != 200 || !ce.fake.eff[60] {
		t.Errorf("throttle: %d %s", w.Code, w.Body)
	}
	if w := ce.req("POST", "/api/coding/hogs/60/alwaysignore", tsPeer, testKey, ``); w.Code != 200 || !slices.Contains(ce.cfg.Get().CodingMode.Watchdog.IgnoreList, "b.exe") {
		t.Errorf("always ignore: %d %s", w.Code, w.Body)
	}
	ce.setPerm("peer1", auth.PermCommands, auth.Deny)
	if w := ce.req("GET", "/api/coding/hogs", tsPeer, testKey, ""); w.Code != 403 {
		t.Errorf("hogs without commands: %d", w.Code)
	}
	w := ce.req("GET", "/api/coding/hogs", local, testKey, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"miner.exe"`) || !strings.Contains(w.Body.String(), `"stage":"killed"`) {
		t.Errorf("hogs %d %s", w.Code, w.Body)
	}
}

// codingQ is the open watchdog question, if any.
func (ce *codingEnv) codingQ(t *testing.T) *AgentMsg {
	t.Helper()
	ce.srv.amsg.mu.Lock()
	defer ce.srv.amsg.mu.Unlock()
	for _, m := range ce.srv.agentLocked().list {
		if m.Agent == codingAgent && m.State == "open" {
			c := *m
			return &c
		}
	}
	return nil
}

// Status tells when auto will turn it on (autoAt) and a hand choice that holds it (hand, handUntil); {"auto":true}
// ends the hand choice so the schedule decides again.
func TestCodingAutoAtAndBackToAuto(t *testing.T) {
	ce := newCodingEnv(t)
	defer func(g string) { goos = g }(goos)
	goos = "windows"
	ce.featureOn(t)
	ce.clkMu.Lock()
	ce.now = time.Date(2026, 12, 14, 22, 0, 0, 0, time.Local) // outside the cheap window
	ce.idle = 3 * time.Minute
	ce.clkMu.Unlock()
	ce.srv.codingStep(context.Background())
	st := ce.srv.codingStatus()
	want := time.Date(2026, 12, 14, 22, 7, 0, 0, time.Local).UTC().Format(time.RFC3339)
	if st.On || st.AutoAt != want || st.Hand != "" {
		t.Fatalf("away 3 min: %+v (want autoAt %s)", st, want)
	}
	if idleWant := time.Date(2026, 12, 14, 21, 57, 0, 0, time.Local).UTC().Format(time.RFC3339); st.IdleSince != idleWant {
		t.Errorf("idleSince %q, want %q", st.IdleSince, idleWant)
	}
	cs := ce.srv.coding()
	cs.mu.Lock()
	cs.setAwayLocked(true, ce.now, 3*time.Minute)
	cs.setAwayLocked(true, ce.now.Add(time.Minute), 4*time.Minute) // still away: the start doesn't move
	cs.mu.Unlock()
	if st := ce.srv.codingStatus(); st.AwaySince != time.Date(2026, 12, 14, 21, 57, 0, 0, time.Local).UTC().Format(time.RFC3339) {
		t.Errorf("awaySince %q", st.AwaySince)
	}
	cs.mu.Lock()
	cs.setAwayLocked(false, ce.now, 0)
	cs.mu.Unlock()
	if st := ce.srv.codingStatus(); st.AwaySince != "" {
		t.Errorf("back at the PC: awaySince %q", st.AwaySince)
	}
	if w := ce.req("POST", "/api/coding/mode", local, testKey, `{"on":false}`); w.Code != 200 {
		t.Fatalf("off: %d %s", w.Code, w.Body)
	}
	st = ce.srv.codingStatus()
	if st.Hand != "off" || st.HandUntil == "" || st.AutoAt != "" {
		t.Fatalf("off by hand: %+v", st)
	}
	if w := ce.req("POST", "/api/coding/mode", local, testKey, `{"auto":true}`); w.Code != 200 {
		t.Fatalf("auto: %d %s", w.Code, w.Body)
	}
	if st = ce.srv.codingStatus(); st.Hand != "" {
		t.Fatalf("back to auto: %+v", st)
	}
	// phones: the coding_off action with until "auto" does the same
	ce.req("POST", "/api/coding/mode", local, testKey, `{"on":false}`)
	if _, aerr := ce.srv.check(model.ActionRequest{Action: model.ActCodingOff, Until: "auto"}); aerr != nil {
		t.Fatalf("check until auto: %v", aerr.msg)
	}
	if _, _, aerr := ce.srv.runLocal(model.ActionRequest{Action: model.ActCodingOff, Until: "auto"}); aerr != nil {
		t.Fatalf("action until auto: %v", aerr.msg)
	}
	st = ce.srv.codingStatus()
	if st.Hand != "" || st.AutoAt != want {
		t.Fatalf("back to auto: %+v", st)
	}
	ce.clkMu.Lock()
	ce.idle = 11 * time.Minute
	ce.clkMu.Unlock()
	ce.srv.codingStep(context.Background())
	if st = ce.srv.codingStatus(); !st.On || st.Source != "auto" || st.AutoAt != "" {
		t.Errorf("away 11 min: %+v", st)
	}
}
