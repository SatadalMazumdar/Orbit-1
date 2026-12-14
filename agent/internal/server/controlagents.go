// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"strings"
	"sync"
	"time"
)

// What the control screen shows of the agents (PROTOCOL 55): GET /api/app/control's "agents" (the live sessions as
// "Running now" lists them, each with its last step and whether it is muted; why agents are kept quiet now; Do Not
// Disturb), "film" (something is full screen here: the screen's film mode, layout alerts.film "auto") and "try"
// (Settings' "Try" of an alert level, which the screen plays once: POST {op:"try", level}).

// controlMaxSessions is the most sessions the control screen gets (the list keeps hookMaxSessions).
const controlMaxSessions = 40

// controlAgents is controlView.Agents.
type controlAgents struct {
	Sessions []controlAgentSession `json:"sessions"`       // as hookListLocked lists them
	Hush     string                `json:"hush"`           // why agents are kept quiet now: "" | off | gaming | game | paused | quiet
	Until    time.Time             `json:"until,omitzero"` // … until when (none for off)
	DND      bool                  `json:"dnd"`            // Do Not Disturb is on here (dndOn)
}

// controlAgentSession is one session as the control screen shows it: AgentSession without its steps, with the last one
// as one line.
type controlAgentSession struct {
	ID       string         `json:"id"`
	Agent    string         `json:"agent"`
	Project  string         `json:"project"`
	State    string         `json:"state"`
	Detail   string         `json:"detail"`
	Source   string         `json:"source"`
	Started  time.Time      `json:"started"`
	Updated  time.Time      `json:"updated"`
	Since    time.Time      `json:"since"`
	Step     string         `json:"step,omitempty"`     // the last step: "Bash · npm run build", "You: fix the tests"
	Progress *AgentProgress `json:"progress,omitempty"` // the agent's plan
	Muted    bool           `json:"muted,omitempty"`    // the agent (or its machine) is muted
	Also     []string       `json:"also,omitempty"`     // MCP sessions of the same agent and folder the list leaves out for this one
}

// controlTry is the latest alert tried from Settings: the level, and how many tries there were (the screen plays a
// try when n changes).
type controlTry struct {
	mu    sync.Mutex
	level string
	n     int
}

// controlTryView is controlView.Try.
type controlTryView struct {
	Level string `json:"level"`
	N     int    `json:"n"`
}

// controlLevels are the alert levels a layout's alerts name (config.ControlAlerts).
var controlLevels = []string{"done", "turn", "caution", "urgent"}

// tryAlert counts a try of level.
func (s *Server) tryAlert(level string) {
	t := &s.ctlTry
	t.mu.Lock()
	t.level, t.n = level, t.n+1
	t.mu.Unlock()
}

// controlTried is the latest try, nil before the first.
func (s *Server) controlTried() *controlTryView {
	t := &s.ctlTry
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.n == 0 {
		return nil
	}
	return &controlTryView{Level: t.level, N: t.n}
}

// gameRunning: something is full screen on this PC (gaming mode's auto switch looks at the same).
func (s *Server) gameRunning() bool { return s.opt.GameRunning != nil && s.opt.GameRunning() }

// controlAgents is the sessions as "Running now" lists them (pruned first, as GET /api/agent/sessions), and why
// agents are quiet now.
func (s *Server) controlAgents() controlAgents {
	l := &s.amsg.live
	l.mu.Lock()
	s.hookPruneLocked(s.now())
	list := s.hookListLocked()
	also := map[string][]string{} // a listed hook session → the MCP sessions it stands for
	for _, x := range l.sessions {
		if x.Source != "mcp" || slices.ContainsFunc(list, func(y AgentSession) bool { return y.ID == x.ID }) {
			continue
		}
		if i := slices.IndexFunc(list, func(y AgentSession) bool {
			return y.Source == "hook" && strings.EqualFold(y.Agent, x.Agent) && y.Project == x.Project
		}); i >= 0 {
			also[list[i].ID] = append(also[list[i].ID], x.ID)
		}
	}
	l.mu.Unlock()
	now := s.opt.Now()
	out := controlAgents{Sessions: make([]controlAgentSession, 0, min(len(list), controlMaxSessions)), DND: s.dndOn()}
	for _, x := range list[:min(len(list), controlMaxSessions)] {
		_, _, why, _ := s.agentHushWhy(x.Agent, s.agentExtName(hookExt(x.ID)), now)
		ids := also[x.ID]
		slices.Sort(ids)
		out.Sessions = append(out.Sessions, controlAgentSession{ID: x.ID, Agent: x.Agent, Project: x.Project, State: x.State,
			Detail: x.Detail, Source: x.Source, Started: x.Started, Updated: x.Updated, Since: x.Since, Step: lastStep(x.Steps),
			Progress: x.Progress, Muted: why == hushMuted, Also: ids})
	}
	_, _, out.Hush, out.Until = s.agentHushWhy("", "", now) // no agent's name: never muted, the quiet time alone
	if !out.Until.IsZero() {
		out.Until = out.Until.UTC()
	}
	return out
}

// lastStep is a session's last step as one line: a tool with what it ran on ("Bash · npm run build", the tool alone
// without), or what the user asked ("You: …"); "" for none.
func lastStep(steps []AgentStep) string {
	if len(steps) == 0 {
		return ""
	}
	st := steps[len(steps)-1]
	switch {
	case st.Kind == "prompt":
		return "You: " + st.Text
	case st.Text == "":
		return st.Tool
	default:
		return st.Tool + " · " + st.Text
	}
}
