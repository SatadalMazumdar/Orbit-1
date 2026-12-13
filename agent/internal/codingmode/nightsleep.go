// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import "time"

// ShouldSleep: night sleep is on, nobody touched the PC for afterIdleMinutes, and (if asked) no agent runs.
func ShouldSleep(cfg Config, idle time.Duration, agentRunning bool) bool {
	n := cfg.NightSleep
	return n.Enabled && idle >= time.Duration(n.AfterIdleMinutes)*time.Minute && !(n.OnlyWhenNoAgentRunning && agentRunning)
}
