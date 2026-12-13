// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"sync"
)

var procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")

const (
	esSystemRequired  = 0x00000001
	esDisplayRequired = 0x00000002
	esContinuous      = 0x80000000
)

// awake owns the thread that holds the execution state: SetThreadExecutionState is per thread, so it runs
// on one goroutine locked to its OS thread for the life of the process. It holds both requests together: Keep awake
// (system and display) and Coding mode's system-only one (SetSystemAwake).
var awake struct {
	once sync.Once
	req  chan awakeReq
}

type awakeReq struct {
	system bool // SetSystemAwake, else SetKeepAwake
	on     bool
	done   chan error
}

func awakeSet(system, on bool) error {
	awake.once.Do(func() {
		awake.req = make(chan awakeReq)
		go func() {
			runtime.LockOSThread() // never unlocked: the state belongs to this thread
			var keep, sys bool
			for r := range awake.req {
				k, y := keep, sys
				if r.system {
					y = r.on
				} else {
					k = r.on
				}
				flags := uintptr(esContinuous)
				if k || y {
					flags |= esSystemRequired
				}
				if k {
					flags |= esDisplayRequired
				}
				if prev, _, e := procSetThreadExecutionState.Call(flags); prev == 0 {
					r.done <- fmt.Errorf("SetThreadExecutionState: %w", e)
					continue
				}
				keep, sys = k, y
				r.done <- nil
			}
		}()
	})
	done := make(chan error, 1)
	awake.req <- awakeReq{system, on, done}
	return <-done
}

// SetKeepAwake keeps the system and display on (on) or lets them sleep again (PROTOCOL 16). Not persisted.
func SetKeepAwake(on bool) error { return awakeSet(false, on) }

// SetSystemAwake keeps the system awake while the display may still turn off (Coding mode), or lets it sleep again.
// Independent of SetKeepAwake. Not persisted.
func SetSystemAwake(on bool) error { return awakeSet(true, on) }
