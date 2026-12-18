// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"time"
)

// Batching calls (docs/NOTES.md 6, "One ring, not three"). While one agent's call is ringing, a second agent's call
// doesn't ring on top of it: it waits (AgentMsg.Queued) and the ringing call tells the phone how many wait behind
// it ("waiting" in agent_call). When that call ends (answered, dismissed, expired) or has rung for agentBatchFor
// without an answer, the oldest waiting call rings next. A waiting call doesn't count against the call budget: the
// user gets one ring for the batch, then the queue one after another. Exceptions: a priority call that rings through
// quiet time, and a meeting wake call, ring at once (they ring alone, nothing else shows).

// agentBatchFor: how long a call counts as ringing for batching. A call older than this (the phone gave up, the user
// didn't pick up) no longer holds the others back.
var agentBatchFor = 90 * time.Second

// agentRingingLocked is the question whose call is ringing now (rang within agentBatchFor), other than except; nil
// for none. s.amsg.mu is held.
func (s *Server) agentRingingLocked(except string, now time.Time) *AgentMsg {
	for _, m := range s.amsg.list {
		if m.ID != except && m.Kind == "question" && m.State == "open" && m.Urgent && !m.Queued && now.Sub(m.RangAt) < agentBatchFor {
			return m
		}
	}
	return nil
}

// agentQueueLocked makes m a call that waits for the ringing one; s.amsg.mu is held. Like agentMarkCallLocked but
// nothing rings and nothing counts against the budget yet.
func (s *Server) agentQueueLocked(m *AgentMsg, priority bool, reason string, now time.Time) {
	c := s.cfg.Get().AgentCalls
	m.Queued, m.Urgent, m.Read = true, false, false
	s.callsWaiting.Store(true)
	if r := cleanText(reason, 200); r != "" {
		m.CallReason = r
	}
	if priority && !c.PriorityOff && !m.News {
		m.Call, m.Level = "priority", "error"
	} else {
		m.Call, m.Level = "call", "warn"
	}
	if until := now.Add(30 * time.Minute); m.Expires.Before(until) { // it stays answerable until its turn comes
		m.Expires = until
	}
	s.agentRecheckLater(agentBatchFor) // in case the ringing call is never answered
}

// agentRecheckLater runs agentRingNext after d (plus a second), for a ringing call that goes unanswered.
func (s *Server) agentRecheckLater(d time.Duration) {
	time.AfterFunc(max(d, 0)+time.Second, func() { s.agentRingNext() })
}

// agentWaitingLocked counts the calls waiting behind the ringing one; s.amsg.mu is held.
func (s *Server) agentWaitingLocked() int {
	n := 0
	for _, m := range s.amsg.list {
		if m.Queued && m.Kind == "question" && m.State == "open" {
			n++
		}
	}
	return n
}

// agentWaiting is agentWaitingLocked for callers without the lock (agentRing).
func (s *Server) agentWaiting() int {
	s.amsg.mu.Lock()
	defer s.amsg.mu.Unlock()
	s.agentLocked()
	return s.agentWaitingLocked()
}

// agentRingNext rings the oldest waiting call once nothing else is ringing; true = it rang one.
func (s *Server) agentRingNext() bool {
	now := s.now()
	s.amsg.mu.Lock()
	s.agentLocked()
	var next *AgentMsg
	ringing := s.agentRingingLocked("", now)
	for _, m := range s.amsg.list { // oldest first
		if m.Queued && m.Kind == "question" && m.State == "open" {
			next = m
			break
		}
	}
	if next != nil && ringing != nil { // still ringing (maybe rung again): look again once its time is up
		s.amsg.mu.Unlock()
		s.agentRecheckLater(ringing.RangAt.Add(agentBatchFor).Sub(now))
		return false
	}
	if next == nil {
		s.callsWaiting.Store(false)
		s.amsg.mu.Unlock()
		return false
	}
	next.Queued = false
	if next.CalledAt.IsZero() {
		next.CalledAt = now
	}
	next.RangAt, next.Urgent = now, true
	next.Rings++
	next.Alarm = s.cfg.Get().AgentCalls.Bypass && next.Call == "priority"
	s.agentSaveLocked()
	out := *next
	s.amsg.mu.Unlock()
	logf("agents: %s's call rings after the one before it (%s)", out.Agent, out.ID)
	s.agentRing(out)
	return true
}
