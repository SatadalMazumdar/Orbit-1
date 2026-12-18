// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"
	"time"
)

// Waking an idle agent (docs/NOTES.md 6, "wake"): an agent asked through Orbit (ask, call_me), stopped waiting and
// ended its turn; the user answers later from their phone. Claude Code's Stop hook (`Orbit hook claude --wake`, an
// asyncRewake hook) waits here in the background; once such a question is answered, it hands the answer to Claude
// and exits 2, which wakes the idle session (Claude Code's hooks documentation: "An asyncRewake hook that exits with
// code 2 wakes an idle session immediately"). Questions are matched by the agent's process: Orbit mcp and the hook
// are both started by it. Only this PC's agents; each answer wakes the agent once, and never one it already read.

// agentWakePoll: how often the wait looks again (the answers come from any device).
var agentWakePoll = time.Second

// agentWakeAnswer is GET /api/x/v1/agent/wake's answer. State: answered (ID, Title, Answer, By) | open (a question
// of that process still waits: ask again) | none (nothing to wait for: stop).
type agentWakeAnswer struct {
	State  string `json:"state"`
	ID     string `json:"id,omitempty"`
	Title  string `json:"title,omitempty"`
	Answer string `json:"answer,omitempty"`
	By     string `json:"by,omitempty"`
}

// linkAgentWake: GET /api/x/v1/agent/wake?pid=<agent process>&wait=<s ≤ 25>.
func (s *Server) linkAgentWake(w http.ResponseWriter, r *http.Request) {
	pid := qint(r, "pid", 0)
	if pid <= 0 || s.callerOf(r).ext != linkID || !onThisPC(r) {
		writeJSON(w, http.StatusOK, agentWakeAnswer{State: "none"})
		return
	}
	wait := min(max(time.Duration(qint(r, "wait", 0))*time.Second, 0), agentPollMax)
	deadline := time.Now().Add(wait)
	for {
		out := s.agentWakeCheck(pid)
		if out.State != "open" || !time.Now().Before(deadline) {
			writeJSON(w, http.StatusOK, out)
			return
		}
		select {
		case <-time.After(agentWakePoll):
		case <-r.Context().Done():
			return
		}
	}
}

// agentWakeCheck: an answered question of process pid the agent hasn't read (marked read now), else whether one
// is still open.
func (s *Server) agentWakeCheck(pid int) agentWakeAnswer {
	s.amsg.mu.Lock()
	defer s.amsg.mu.Unlock()
	s.agentLocked()
	open := false
	for _, m := range s.amsg.list {
		if m.pid != pid || m.Kind != "question" || m.Tool != "" || m.Ext != linkID {
			continue
		}
		switch {
		case m.State == "answered" && !m.delivered:
			m.delivered = true
			return agentWakeAnswer{State: "answered", ID: m.ID, Title: m.Title, Answer: m.Answer, By: m.AnsweredBy}
		case m.State == "open":
			open = true
		}
	}
	if open {
		return agentWakeAnswer{State: "open"}
	}
	return agentWakeAnswer{State: "none"}
}
