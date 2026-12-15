// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// controlGet is GET /api/app/control as the control page reads it.
func controlGet(t *testing.T, e *env) controlView {
	t.Helper()
	w := e.req("GET", "/api/app/control", local, testKey, "")
	var v controlView
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
		t.Fatalf("control: %d %s", w.Code, w.Body)
	}
	return v
}

// The control screen gets the live sessions (PROTOCOL 55.3): each with its state, since when, its last step as one
// line and its plan's progress (only from the agent's plan tool), whether it is muted, and what keeps agents quiet.
func TestControlAgents(t *testing.T) {
	withFakeControl(t)
	h := newHookEnv(t, 0)
	if v := controlGet(t, h.env); len(v.Agents.Sessions) != 0 || v.Agents.Hush != "" || v.Film || v.Try != nil {
		t.Fatalf("before any session: %+v", v)
	}
	h.hook(t, `{"event":"start","agent":"Claude Code","session":"c1","project":"/p/orbit"}`)
	h.hook(t, `{"event":"prompt","agent":"Claude Code","session":"c1","text":"Fix the tests"}`)
	v := controlGet(t, h.env)
	if len(v.Agents.Sessions) != 1 {
		t.Fatalf("sessions: %+v", v.Agents)
	}
	s := v.Agents.Sessions[0]
	if s.Agent != "Claude Code" || s.Project != "orbit" || s.State != "working" || s.Step != "You: Fix the tests" || s.Progress != nil || s.Muted || s.Since.IsZero() {
		t.Fatalf("session: %+v", s)
	}
	since := s.Since
	// a step while working doesn't move "since"; the plan's progress comes with its tool
	time.Sleep(5 * time.Millisecond)
	h.hook(t, `{"event":"tool_done","agent":"Claude Code","session":"c1","tool":"TodoWrite","summary":"3 tasks","done":1,"total":3}`)
	s = controlGet(t, h.env).Agents.Sessions[0]
	if !s.Since.Equal(since) || s.Progress == nil || s.Progress.Done != 1 || s.Progress.Total != 3 || s.Step != "TodoWrite · 3 tasks" {
		t.Fatalf("after the plan: %+v (since was %v)", s, since)
	}
	// a tool that isn't a plan leaves the progress; nonsense is ignored
	h.hook(t, `{"event":"tool_done","agent":"Claude Code","session":"c1","tool":"Bash","summary":"npm test"}`)
	h.hook(t, `{"event":"tool_done","agent":"Claude Code","session":"c1","tool":"Bash","summary":"x","done":5,"total":2}`)
	if p := controlGet(t, h.env).Agents.Sessions[0].Progress; p == nil || p.Done != 1 || p.Total != 3 {
		t.Fatalf("progress kept: %+v", p)
	}
	// finishing changes the state and its time; a new prompt forgets the old plan
	h.hook(t, `{"event":"stop","agent":"Claude Code","session":"c1","text":"All green."}`)
	s = controlGet(t, h.env).Agents.Sessions[0]
	if s.State != "done" || !s.Since.After(since) {
		t.Fatalf("done: %+v", s)
	}
	h.hook(t, `{"event":"prompt","agent":"Claude Code","session":"c1","text":"Now the docs"}`)
	if p := controlGet(t, h.env).Agents.Sessions[0].Progress; p != nil {
		t.Fatalf("a new task kept the old plan: %+v", p)
	}
	// a muted agent is listed, marked muted
	if w := h.req("PUT", "/api/agent/settings", local, testKey, `{"muted":["Claude Code"]}`); w.Code != 200 {
		t.Fatalf("mute: %d %s", w.Code, w.Body)
	}
	if s := controlGet(t, h.env).Agents.Sessions[0]; !s.Muted {
		t.Fatalf("not muted: %+v", s)
	}
	// a pause keeps all agents quiet: the screen hears why and until when
	until := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if w := h.req("PUT", "/api/agent/settings", local, testKey, `{"muted":[],"quiet":{"until":"`+until+`"}}`); w.Code != 200 {
		t.Fatalf("pause: %d %s", w.Code, w.Body)
	}
	if a := controlGet(t, h.env).Agents; a.Hush != "paused" || a.Until.IsZero() {
		t.Fatalf("hush: %+v", a)
	}
}

// A message an agent sends through Orbit mcp names its session, so the screen can put it on that session's card.
func TestControlAgentMessageSession(t *testing.T) {
	h := newHookEnv(t, 0)
	w := h.xreq("POST", "/api/x/v1/agent/messages", h.tok, `{"kind":"alert","title":"Build failed","level":"error","session":"mcp-42"}`)
	if w.Code != 200 {
		t.Fatalf("post: %d %s", w.Code, w.Body)
	}
	var m AgentMsg
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(m.Session, ":mcp-42") || m.Tool != "" {
		t.Fatalf("session: %+v", m)
	}
	w = h.xreq("POST", "/api/x/v1/agent/messages", h.tok, `{"kind":"alert","title":"No session"}`)
	var n AgentMsg
	if err := json.Unmarshal(w.Body.Bytes(), &n); err != nil || n.Session != "" {
		t.Fatalf("no session: %v %+v", err, n)
	}
}

// Settings' "Try it": the screen sees the level and a count that goes up; a level that isn't one is refused.
func TestControlTry(t *testing.T) {
	withFakeControl(t)
	e := vaultEnv(t, func(o *Options) { o.GameRunning = func() bool { return true } })
	if v := controlGet(t, e); v.Try != nil || !v.Film {
		t.Fatalf("before: try %+v film %v", v.Try, v.Film)
	}
	for _, l := range []string{"done", "urgent"} {
		if w := e.req("POST", "/api/app/control", local, testKey, `{"op":"try","level":"`+l+`"}`); w.Code != 200 {
			t.Fatalf("try %s: %d %s", l, w.Code, w.Body)
		}
	}
	if v := controlGet(t, e); v.Try == nil || v.Try.Level != "urgent" || v.Try.N != 2 {
		t.Fatalf("try: %+v", v.Try)
	}
	if w := e.req("POST", "/api/app/control", local, testKey, `{"op":"try","level":"loud"}`); w.Code != 400 {
		t.Fatalf("bad level: %d", w.Code)
	}
}

func TestLastStep(t *testing.T) {
	for _, c := range []struct {
		steps []AgentStep
		want  string
	}{
		{nil, ""},
		{[]AgentStep{{Kind: "prompt", Text: "Fix it"}}, "You: Fix it"},
		{[]AgentStep{{Kind: "prompt", Text: "x"}, {Kind: "tool", Tool: "Read"}}, "Read"},
		{[]AgentStep{{Kind: "tool", Tool: "Bash", Text: "npm test"}}, "Bash · npm test"},
	} {
		if got := lastStep(c.steps); got != c.want {
			t.Errorf("%+v: %q, want %q", c.steps, got, c.want)
		}
	}
}

func TestPlanOf(t *testing.T) {
	for _, c := range []struct {
		done, total int
		want        *AgentProgress
	}{
		{0, 0, nil}, {1, 0, nil}, {-1, 3, nil}, {4, 3, nil},
		{0, 3, &AgentProgress{0, 3}}, {3, 3, &AgentProgress{3, 3}},
		{500, 1000, &AgentProgress{100, hookPlanMax}},
	} {
		got := planOf(c.done, c.total)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("planOf(%d, %d) = %+v, want %+v", c.done, c.total, got, c.want)
		}
	}
}
