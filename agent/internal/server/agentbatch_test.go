// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The call tests elsewhere ring calls back to back to test the budget: batching is off for them, and on in
// TestAgentCallBatching.
func init() { agentBatchFor = 0 }

func TestAgentCallBatching(t *testing.T) {
	agentBatchFor = 90 * time.Second
	t.Cleanup(func() { agentBatchFor = 0 })
	now := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)
	e := vaultEnv(t, func(o *Options) {
		o.Now = func() time.Time { return now }
		o.UserIdle = func() time.Duration { return 10 * time.Minute }
	})
	e.phone(t, "android-1")
	tok := connectAgent(t, e)
	post := func(body string) agentPostView {
		t.Helper()
		w := e.xreq("POST", "/api/x/v1/agent/messages", tok, body)
		var v agentPostView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("post %s: %d %s", body, w.Code, w.Body)
		}
		return v
	}
	first := post(`{"kind":"question","agent":"Claude Code","title":"Migrate?","options":["Yes","No"],"call":true}`)
	if !first.Urgent || first.Queued || first.Rings != 1 {
		t.Fatalf("first call: %+v", first.AgentMsg)
	}
	second := post(`{"kind":"question","agent":"Codex","title":"Push?","options":["Yes","No"],"call":true}`)
	third := post(`{"kind":"question","agent":"Cursor","title":"Upgrade?","options":["Yes","No"],"call":true}`)
	for _, v := range []agentPostView{second, third} {
		if !v.Queued || v.Urgent || v.Rings != 0 || v.Call == "" || v.NotCalled != "" {
			t.Fatalf("a call behind a ringing one waits: %+v", v.AgentMsg)
		}
	}
	if n := e.srv.agentWaiting(); n != 2 {
		t.Fatalf("waiting %d", n)
	}
	// call_me again on a waiting call: it keeps waiting, nothing rings on top of the first
	if w := e.xreq("POST", "/api/x/v1/agent/messages/"+second.ID+"/call", tok, `{}`); w.Code != 200 || !strings.Contains(w.Body.String(), `"queued":true`) {
		t.Fatalf("call_me on a waiting call: %d %s", w.Code, w.Body)
	}
	// answering the first rings the oldest waiting call, and only that one
	if _, err := e.srv.agentSetAnswer(first.ID, "Yes", "Pixel"); err != nil {
		t.Fatal(err)
	}
	m := func(id string) AgentMsg {
		e.srv.amsg.mu.Lock()
		defer e.srv.amsg.mu.Unlock()
		e.srv.agentLocked()
		return *e.srv.agentFind(id)
	}
	if s := m(second.ID); s.Queued || !s.Urgent || s.Rings != 1 {
		t.Fatalf("second after the first: %+v", s)
	}
	if s := m(third.ID); !s.Queued {
		t.Fatalf("third rang too early: %+v", s)
	}
	// nobody picks up the second: after agentBatchFor the third doesn't wait any longer
	now = now.Add(agentBatchFor + time.Second)
	if !e.srv.agentRingNext() {
		t.Fatal("third didn't ring once the second went unanswered")
	}
	if s := m(third.ID); s.Queued || !s.Urgent {
		t.Fatalf("third: %+v", s)
	}
	if e.srv.agentRingNext() {
		t.Fatal("rang with nothing waiting")
	}
}
