// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"strings"

	"orbit/internal/config"
)

// The escalation ladder (docs/NOTES.md 6): per agent and per urgency, how far a message may go. The island card on
// this PC, then notifications (this PC's and the paired devices'), then a call that rings the phones. Nothing set =
// every urgency may ring, as before the ladder. Quiet hours, gaming mode and mutes still hold everything back.

const (
	stepIsland = 1
	stepNotify = 2
	stepRing   = 3
)

// The urgencies of a message.
const (
	urgencyLow    = "low"
	urgencyNormal = "normal"
	urgencyUrgent = "urgent"
)

func ladderStep(s string) int {
	switch s {
	case config.LadderIsland:
		return stepIsland
	case config.LadderNotify:
		return stepNotify
	}
	return stepRing
}

// validStep: one of the ladder's steps, or "" (the default).
func validStep(s string) bool {
	return s == "" || s == config.LadderIsland || s == config.LadderNotify || s == config.LadderRing
}

// urgencyOf: urgent = a call (asked for, even if it didn't ring); normal = a question, or a warn / error alert; low = the rest.
func urgencyOf(m *AgentMsg) string {
	switch {
	case m.askedCall || m.Call != "" || m.Urgent:
		return urgencyUrgent
	case m.Kind == "question" || m.Level == "warn" || m.Level == "error":
		return urgencyNormal
	}
	return urgencyLow
}

func ladderAt(l config.Ladder, urgency string) string {
	switch urgency {
	case urgencyLow:
		return l.Low
	case urgencyNormal:
		return l.Normal
	}
	return l.Urgent
}

// ladderFor: the ladder of agent (its own when set, else every agent's), its step for urgency.
func ladderFor(p config.AgentPrefs, agent, urgency string) int {
	for k, l := range p.Ladder {
		if k != "" && strings.EqualFold(k, strings.TrimSpace(agent)) {
			if v := ladderAt(l, urgency); v != "" {
				return ladderStep(v)
			}
			break
		}
	}
	return ladderStep(ladderAt(p.Ladder[""], urgency))
}

func (s *Server) agentStep(agent, urgency string) int {
	return ladderFor(s.cfg.Get().Agents, agent, urgency)
}

// ladderWords: what the step lets through, for the agent's answer when a call doesn't ring.
func ladderWords(step int) string {
	if step == stepIsland {
		return "the island on the PC"
	}
	return "notifications"
}

// cleanLadder checks a ladder from the settings: steps only from the list, agent names within limits.
func cleanLadder(in map[string]config.Ladder) (map[string]config.Ladder, string) {
	out := map[string]config.Ladder{}
	for k, l := range in {
		k = strings.TrimSpace(k)
		if len([]rune(k)) > config.MaxMutedNameLen {
			return nil, "ladder: an agent name is too long"
		}
		if !validStep(l.Low) || !validStep(l.Normal) || !validStep(l.Urgent) {
			return nil, `ladder: a step is "island", "notify" or "ring"`
		}
		if l == (config.Ladder{}) {
			continue
		}
		out[k] = l
		if len(out) > 50 {
			return nil, "ladder: at most 50 agents"
		}
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, ""
}

// ladderView: the ladder for the settings page; every agent's ("") always there, its empty steps = "ring".
func ladderView(in map[string]config.Ladder) map[string]config.Ladder {
	out := map[string]config.Ladder{"": {}}
	for k, l := range in {
		out[k] = l
	}
	return out
}
