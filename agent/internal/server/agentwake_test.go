// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"testing"
	"time"
)

// Waking an idle agent: its Stop hook waits for the answer to a question of the same process; the answer wakes it
// once, never one the agent already read, and nothing for another process.
func TestAgentWake(t *testing.T) {
	e := vaultEnv(t, nil)
	tok := connectAgent(t, e)
	wake := func(pid string) agentWakeAnswer {
		t.Helper()
		w := e.xreq("GET", "/api/x/v1/agent/wake?pid="+pid, tok, "")
		var a agentWakeAnswer
		json.Unmarshal(w.Body.Bytes(), &a)
		if w.Code != 200 {
			t.Fatalf("wake: %d %s", w.Code, w.Body)
		}
		return a
	}
	if a := wake("4242"); a.State != "none" {
		t.Fatalf("nothing asked: %+v", a)
	}
	w := e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"question","title":"Migrate?","options":["Yes","No"],"pid":4242}`)
	var q AgentMsg
	json.Unmarshal(w.Body.Bytes(), &q)
	if a := wake("4242"); a.State != "open" {
		t.Fatalf("waiting: %+v", a)
	}
	if a := wake("1111"); a.State != "none" {
		t.Fatalf("another process: %+v", a)
	}
	if _, err := e.srv.agentSetAnswer(q.ID, "Yes", "Pixel"); err != nil {
		t.Fatal(err)
	}
	if a := wake("4242"); a.State != "answered" || a.Answer != "Yes" || a.By != "Pixel" || a.Title != "Migrate?" {
		t.Fatalf("answered: %+v", a)
	}
	if a := wake("4242"); a.State != "none" {
		t.Fatalf("woken twice: %+v", a)
	}

	// an answer the agent already read (get_answer) doesn't wake it
	w = e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"question","title":"Push?","pid":4242}`)
	json.Unmarshal(w.Body.Bytes(), &q)
	e.srv.agentSetAnswer(q.ID, "later", "Desk")
	e.xreq("GET", "/api/x/v1/agent/messages/"+q.ID, tok, "")
	if a := wake("4242"); a.State != "none" {
		t.Fatalf("read already: %+v", a)
	}

	// the long poll returns once the answer comes
	agentWakePoll = 10 * time.Millisecond
	t.Cleanup(func() { agentWakePoll = time.Second })
	w = e.xreq("POST", "/api/x/v1/agent/messages", tok, `{"kind":"question","title":"Deploy?","pid":4242}`)
	json.Unmarshal(w.Body.Bytes(), &q)
	go func() { time.Sleep(50 * time.Millisecond); e.srv.agentSetAnswer(q.ID, "go", "Pixel") }()
	if a := wake("4242&wait=5"); a.State != "answered" || a.Answer != "go" {
		t.Fatalf("long poll: %+v", a)
	}
}
