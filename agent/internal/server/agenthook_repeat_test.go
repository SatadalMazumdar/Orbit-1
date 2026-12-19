// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"testing"
	"time"
)

// Allowed once, asked again for the same tool in the same session: "Allow for this session" comes first (the phone's
// highlighted answer) and is the island's primary button, with Deny beside it. Nothing is answered for the user.
func TestAgentHookRepeatAskLeadsWithSession(t *testing.T) {
	h := newHookEnv(t, 0)
	ask := func(sess, tool string) AgentMsg {
		t.Helper()
		a := h.hook(t, `{"event":"permission","agent":"Claude Code","session":"`+sess+`","tool":"`+tool+`","summary":"npm test","detail":"npm test","complete":true,"rules":["`+tool+`(npm test:*)"]}`)
		if a.Message == nil {
			t.Fatalf("no question: %+v", a)
		}
		return *a.Message
	}
	first := ask("r1", "Bash")
	if first.Repeat || first.Options[0] != PermAllow {
		t.Fatalf("first ask: %+v", first.Options)
	}
	if _, err := h.srv.agentSetAnswer(first.ID, PermAllow, "Desk"); err != nil {
		t.Fatal(err)
	}
	again := ask("r1", "Bash")
	if !again.Repeat || again.Options[0] != PermSession || !slices.Contains(again.Options, PermDeny) || !slices.Contains(again.Options, PermAllow) {
		t.Fatalf("asked again: repeat %v %v", again.Repeat, again.Options)
	}
	if again.State != "open" || again.Answer != "" {
		t.Fatalf("answered for the user: %+v", again)
	}
	var c = h.card("agent:" + again.ID)
	for i := 0; c == nil && i < 50; i++ {
		time.Sleep(10 * time.Millisecond)
		c = h.card("agent:" + again.ID)
	}
	if c == nil || len(c.Buttons) != 3 || c.Buttons[0].Label != "Allow for session" || !c.Buttons[0].Primary || c.Buttons[2].Label != "Deny" || c.Buttons[1].Primary {
		t.Fatalf("island card: %+v", c)
	}
	// another tool, or another session: as before
	if m := ask("r1", "Edit"); m.Repeat || m.Options[0] != PermAllow {
		t.Fatalf("another tool: %v", m.Options)
	}
	if m := ask("r2", "Bash"); m.Repeat {
		t.Fatalf("another session: %v", m.Options)
	}
}
