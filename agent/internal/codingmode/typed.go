// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"sync"
	"time"
)

// Typing is remembered per process for TypedFor; the server notes the foreground process every TypedEvery.
const (
	TypedFor   = 30 * time.Minute
	TypedEvery = 15 * time.Second
)

// Typed remembers the processes the user typed into lately (memory only): never killed by the watchdog.
type Typed struct {
	mu sync.Mutex
	at map[int]time.Time
}

// Note records fg when there was input in the last TypedEvery (idle is the time since the last input).
func (t *Typed) Note(now time.Time, idle time.Duration, fg int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.at == nil {
		t.at = map[int]time.Time{}
	}
	for pid, at := range t.at {
		if now.Sub(at) > TypedFor {
			delete(t.at, pid)
		}
	}
	if fg > 0 && idle < TypedEvery {
		t.at[fg] = now
	}
}

// Recent: pid was typed into within TypedFor of now.
func (t *Typed) Recent(pid int, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	at, ok := t.at[pid]
	return ok && now.Sub(at) <= TypedFor
}
