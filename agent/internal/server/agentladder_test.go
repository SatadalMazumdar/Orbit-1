// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
)

// The ladder: an agent's own steps win over every agent's; a missing step is "ring" (today's behaviour).
func TestLadderFor(t *testing.T) {
	p := config.AgentPrefs{Ladder: map[string]config.Ladder{
		"":      {Urgent: config.LadderNotify},
		"Codex": {Low: config.LadderIsland, Urgent: config.LadderRing},
	}}
	for _, c := range []struct {
		agent, urgency string
		want           int
	}{
		{"Claude Code", urgencyUrgent, stepNotify},
		{"Claude Code", urgencyNormal, stepRing},
		{"codex", urgencyUrgent, stepRing}, // its own wins, any case
		{"Codex", urgencyLow, stepIsland},
		{"Codex", urgencyNormal, stepRing}, // not set for Codex: every agent's, not set either
	} {
		if got := ladderFor(p, c.agent, c.urgency); got != c.want {
			t.Errorf("%s %s: %d, want %d", c.agent, c.urgency, got, c.want)
		}
	}
	if got := ladderFor(config.AgentPrefs{}, "Any", urgencyUrgent); got != stepRing {
		t.Fatalf("default: %d", got)
	}
	for _, c := range []struct {
		m    AgentMsg
		want string
	}{
		{AgentMsg{Kind: "alert", Level: "info"}, urgencyLow},
		{AgentMsg{Kind: "report", Level: "success"}, urgencyLow},
		{AgentMsg{Kind: "alert", Level: "error"}, urgencyNormal},
		{AgentMsg{Kind: "question"}, urgencyNormal},
		{AgentMsg{Kind: "question", Call: "priority"}, urgencyUrgent},
		{AgentMsg{Kind: "question", askedCall: true}, urgencyUrgent},
	} {
		if got := urgencyOf(&c.m); got != c.want {
			t.Errorf("%+v: %s, want %s", c.m, got, c.want)
		}
	}
}

// Settings → AI agents holds the ladder, presence push and the digest time; a call the ladder stops doesn't ring and
// the agent is told why.
func TestAgentSettingsLadder(t *testing.T) {
	e := vaultEnv(t, nil)
	tok := connectAgent(t, e)
	put := func(body string) (int, map[string]any) {
		w := e.req("PUT", "/api/agent/settings", local, testKey, body)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, out := put(`{}`); code != 200 || out["presencePush"] != true || out["digestAt"] != "08:00" {
		t.Fatalf("defaults: %d %v", code, out)
	}
	for _, bad := range []string{`{"ladder":{"":{"urgent":"loud"}}}`, `{"digestAt":"8 am"}`} {
		if code, _ := put(bad); code != 400 {
			t.Fatalf("%s: %d", bad, code)
		}
	}
	code, out := put(`{"ladder":{"":{"urgent":"notify"},"Codex":{"low":"island"}},"presencePush":false,"digestAt":"07:30"}`)
	if code != 200 || out["presencePush"] != false || out["digestAt"] != "07:30" {
		t.Fatalf("saved: %d %v", code, out)
	}
	c := e.srv.cfg.Get()
	if c.Vault.DigestAt != "07:30" || !c.Agents.PresencePushOff || c.Agents.Ladder["Codex"].Low != config.LadderIsland {
		t.Fatalf("config: %+v %+v", c.Vault, c.Agents)
	}
	if code, out := put(`{"digestAt":"off"}`); code != 200 || out["digestAt"] != "off" {
		t.Fatalf("off: %d %v", code, out)
	}

	// an urgent question: the ladder stops at notifications, so it doesn't ring
	w := e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"question","agent":"Claude Code","title":"Deploy?","options":["Yes","No"],"call":true}`)
	var v agentPostView
	json.Unmarshal(w.Body.Bytes(), &v)
	if w.Code != 200 || v.Call != "" || !strings.Contains(v.NotCalled, "How far agents go") {
		t.Fatalf("call through the ladder: %d %s", w.Code, w.Body)
	}
	// back to today's behaviour
	if code, out := put(`{"ladder":{}}`); code != 200 || len(e.srv.cfg.Get().Agents.Ladder) != 0 {
		t.Fatalf("cleared: %d %v", code, out)
	}
}

// Presence push off: agents aren't told when the user leaves.
func TestAgentHookPresencePushOff(t *testing.T) {
	idle := 5 * time.Minute
	cards := liveCards(t)
	e := vaultEnv(t, func(o *Options) { o.UserIdle = func() time.Duration { return idle } })
	h := hookEnv{e, connectAgent(t, e), cards}
	if w := e.req("PUT", "/api/agent/settings", local, testKey, `{"presencePush":false}`); w.Code != 200 {
		t.Fatalf("settings: %d", w.Code)
	}
	if a := h.hook(t, `{"event":"tool_done","agent":"Claude Code","session":"p1","tool":"Bash"}`); a.Presence != "" {
		t.Fatalf("told while off: %q", a.Presence)
	}
}
