// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"testing"
)

// The context card: a permission question carries the folder's name (never its path), the branch the hook read,
// the app the agent runs in, the agent's one-line description and the command; the island shows where.
func TestAgentHookContextCard(t *testing.T) {
	h := newHookEnv(t, 0)
	h.hook(t, `{"event":"prompt","agent":"Claude Code","session":"c1","project":"/home/me/src/api","branch":"feat/billing","app":"T3 Code"}`)
	a := h.hook(t, `{"event":"permission","agent":"Claude Code","session":"c1","tool":"Bash","summary":"npm run db:migrate",
		"note":"Adds a column to invoices","detail":"npm run db:migrate","complete":true}`)
	m := a.Message
	if m == nil || m.Project != "api" || m.Branch != "feat/billing" || m.App != "T3 Code" || m.Summary != "Adds a column to invoices" ||
		m.Command != "npm run db:migrate" {
		t.Fatalf("context: %+v", m)
	}
	if c := h.card("agent:" + m.ID); c == nil || c.Title != "Claude Code · api · feat/billing · T3 Code" {
		t.Fatalf("card: %+v", c)
	}
	if l := h.sessions(t); l[0].Branch != "feat/billing" || l[0].App != "T3 Code" || l[0].Project != "api" {
		t.Fatalf("session: %+v", l[0])
	}
}

// An MCP question keeps only the folder's name it is given.
func TestAgentAskContext(t *testing.T) {
	e := vaultEnv(t, nil)
	tok := connectAgent(t, e)
	w := e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"question","title":"Ship it?","project":"C:\\Users\\me\\web","branch":"main"}`)
	var m AgentMsg
	json.Unmarshal(w.Body.Bytes(), &m)
	if w.Code != 200 || m.Project != "web" || m.Branch != "main" {
		t.Fatalf("ask: %d %s", w.Code, w.Body)
	}
}
