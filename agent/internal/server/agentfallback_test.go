// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"testing"
	"time"
)

// A question's fallback (what the agent does if nobody answers) is kept and goes with the call; a permission
// question asked while the user is away gets the safe default, one at the PC none (the terminal asks).
func TestAgentFallback(t *testing.T) {
	e := vaultEnv(t, nil)
	tok := connectAgent(t, e)
	w := e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"question","title":"Migrate?","options":["Yes","No"],"fallback":"skip the migration and keep testing"}`)
	var m AgentMsg
	json.Unmarshal(w.Body.Bytes(), &m)
	if w.Code != 200 || m.Fallback != "skip the migration and keep testing" {
		t.Fatalf("ask: %d %s", w.Code, w.Body)
	}

	away := newHookEnv(t, time.Hour)
	a := away.hook(t, `{"event":"permission","agent":"Claude Code","session":"f1","tool":"Bash","summary":"npm publish","complete":true}`)
	if a.Message == nil || a.Message.Fallback != hookFallbackText {
		t.Fatalf("away: %+v", a.Message)
	}
	here := newHookEnv(t, 0)
	if a := here.hook(t, `{"event":"permission","agent":"Claude Code","session":"f2","tool":"Bash","summary":"npm publish","complete":true}`); a.Message == nil || a.Message.Fallback != "" {
		t.Fatalf("at the PC: %+v", a.Message)
	}
}
