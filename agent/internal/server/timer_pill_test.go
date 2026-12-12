// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"testing"
	"time"

	"orbit/internal/config"
)

// island.timerPill still reaches the island as Mini (docs/SYNC.md 2d): timers are gone, the setting keeps working.
func TestTimerPillSetting(t *testing.T) {
	now := time.Now()
	on := true
	off := false
	for _, c := range []struct {
		v    *bool
		want bool
	}{{nil, true}, {&on, true}, {&off, false}} {
		if got := islandPrefs(config.Island{Media: true, TimerPill: c.v}, now).Mini; got != c.want {
			t.Errorf("island.timerPill %v: Mini %v, want %v", c.v, got, c.want)
		}
	}
}
