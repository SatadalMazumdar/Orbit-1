// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// fakePower is a power plan in memory: values by scheme/setting/ac.
type fakePower struct {
	mu      sync.Mutex
	scheme  string
	vals    map[string]uint32
	deny    map[string]bool // settings that refuse writes (ACCESS_DENIED)
	applied []string
	writes  int
}

func vkey(scheme, setting string, ac bool) string {
	return fmt.Sprintf("%s/%s/%v", scheme, setting, ac)
}

func newFakePower() *fakePower {
	f := &fakePower{scheme: "balanced", vals: map[string]uint32{}, deny: map[string]bool{}}
	for _, s := range []string{"balanced", "saver"} {
		for _, ac := range []bool{true, false} {
			f.vals[vkey(s, SetPerfBoostMode, ac)] = 2
			f.vals[vkey(s, SetProcThrottleMx, ac)] = 100
			f.vals[vkey(s, SetVideoIdle, ac)] = 600
		}
	}
	return f
}

func (f *fakePower) api() Power {
	return Power{
		ActiveScheme: func() (string, error) { f.mu.Lock(); defer f.mu.Unlock(); return f.scheme, nil },
		Read: func(scheme, sub, setting string, ac bool) (uint32, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			v, ok := f.vals[vkey(scheme, setting, ac)]
			if !ok {
				return 0, fmt.Errorf("no value")
			}
			return v, nil
		},
		Write: func(scheme, sub, setting string, ac bool, v uint32) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.deny[setting] {
				return fmt.Errorf("%w: PowerWriteACValueIndex", ErrAccessDenied)
			}
			f.writes++
			f.vals[vkey(scheme, setting, ac)] = v
			return nil
		},
		Apply: func(scheme string) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.applied = append(f.applied, scheme)
			return nil
		},
	}
}

func (f *fakePower) get(scheme, setting string, ac bool) uint32 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.vals[vkey(scheme, setting, ac)]
}

// fakeSaver switches the fake plan to "saver" and back.
type fakeSaver struct {
	p  *fakePower
	on bool
	n  int // On calls
}

func (s *fakeSaver) Active() bool { return s.on }
func (s *fakeSaver) On() ([]string, error) {
	s.n++
	s.on = true
	s.p.mu.Lock()
	s.p.scheme = "saver"
	s.p.mu.Unlock()
	return nil, nil
}
func (s *fakeSaver) Off() ([]string, error) {
	s.on = false
	s.p.mu.Lock()
	s.p.scheme = "balanced"
	s.p.mu.Unlock()
	return nil, nil
}

// fakeProcs is a process table.
type fakeProcs struct {
	mu        sync.Mutex
	list      []Proc
	class     map[int]uint32
	thr       map[int]*Throttle
	eff       map[int]bool
	dead      map[int]bool
	closeKill bool // a polite close ends the process
	closed    []int
	forced    []int
	trees     []int
	fg        int
	gpu       map[int]float64
}

func newFakeProcs(list ...Proc) *fakeProcs {
	f := &fakeProcs{list: list, class: map[int]uint32{}, thr: map[int]*Throttle{}, eff: map[int]bool{}, dead: map[int]bool{}, gpu: map[int]float64{}}
	for _, p := range list {
		f.class[p.PID] = 0x20
	}
	return f
}

func (f *fakeProcs) find(pid int, created int64) bool {
	for _, p := range f.list {
		if p.PID == pid && (created == 0 || p.Created == created) && !f.dead[pid] {
			return true
		}
	}
	return false
}

func (f *fakeProcs) api() Procs {
	return Procs{
		List: func() ([]Proc, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			var out []Proc
			for _, p := range f.list {
				if !f.dead[p.PID] {
					out = append(out, p)
				}
			}
			return out, nil
		},
		GPU:        func() (map[int]float64, error) { f.mu.Lock(); defer f.mu.Unlock(); return f.gpu, nil },
		Foreground: func() int { return f.fg },
		ReadPriority: func(pid int, created int64) (uint32, *Throttle, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if !f.find(pid, created) {
				return 0, nil, ErrGone
			}
			return f.class[pid], f.thr[pid], nil
		},
		SetEfficiency: func(pid int, created int64) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if !f.find(pid, created) {
				return ErrGone
			}
			f.eff[pid], f.class[pid] = true, 0x40
			return nil
		},
		Restore: func(pid int, created int64, class uint32, t *Throttle) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if !f.find(pid, created) {
				return ErrGone
			}
			f.eff[pid], f.class[pid], f.thr[pid] = false, class, t
			return nil
		},
		Close: func(pid int, created int64) (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if !f.find(pid, created) {
				return "", ErrGone
			}
			f.closed = append(f.closed, pid)
			if f.closeKill {
				f.dead[pid] = true
			}
			return "closed its window", nil
		},
		Alive: func(pid int, created int64) bool { f.mu.Lock(); defer f.mu.Unlock(); return f.find(pid, created) },
		Terminate: func(pid int, created int64) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.forced = append(f.forced, pid)
			f.dead[pid] = true
			return nil
		},
		KillTree: func(pid int, created int64) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.trees = append(f.trees, pid)
			f.dead[pid] = true
			return nil
		},
		CommandLine: func(pid int, created int64) (string, string) { return `"C:\node.exe" server.js`, `C:\work` },
	}
}

// engine is an engine on fakes with its state file in a temp folder.
func engine(t *testing.T, p *fakePower, pr *fakeProcs) (*Engine, *fakeSaver, *bool, *bool) {
	t.Helper()
	sv := &fakeSaver{p: p}
	userAwake, sysAwake := new(bool), new(bool)
	e := &Engine{Path: filepath.Join(t.TempDir(), "coding-state.json"), Power: p.api(), Procs: pr.api(), Saver: sv,
		KeepAwake: func() bool { return *userAwake }, SystemAwake: func(on bool) error { *sysAwake = on; return nil }, Self: 1}
	return e, sv, userAwake, sysAwake
}

var t0 = time.Date(2026, 12, 14, 22, 0, 0, 0, time.UTC)
