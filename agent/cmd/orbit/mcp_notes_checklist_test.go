// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMCPChecklist(t *testing.T) {
	f, o := newFakeOrbit(t)
	f.tokens["orbx_ok"] = true
	saveToken(t, o, "orbx_ok")
	got := session(t, o, `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"claude-code"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/list"}`,
		callLine(1, "checklist", `{"title":"Deploy","items":["Back up",{"text":"Migrate","note":"5 min"}],"intro":"Friday","keep_days":3}`),
		callLine(2, "checklist", `{"title":" ","items":["a"]}`),
		callLine(3, "checklist", `{"title":"T","items":[]}`),
		callLine(4, "checklist", `{"title":"T","items":["a"],"keep_days":31}`),
		callLine(5, "checklist", `{"title":"T","items":["a"`+strings.Repeat(`,"a"`, 50)+`]}`),
	)
	var schema map[string]any
	for _, x := range got["9"]["result"].(map[string]any)["tools"].([]any) {
		if m := x.(map[string]any); m["name"] == "checklist" {
			schema = m["inputSchema"].(map[string]any)
		}
	}
	if schema == nil || strings.Join(toStrings(schema["required"]), ",") != "title,items" {
		t.Fatalf("schema %v", schema)
	}
	text, isErr := toolText(t, got["1"])
	if isErr || !strings.Contains(text, `"Deploy" (2 steps) at Checklists/Deploy.md`) || !strings.Contains(text, "removed in 7 days") || !strings.Contains(text, "notes_read") {
		t.Errorf("made: %q", text)
	}
	var sent struct {
		Agent, Title, Intro string
		Items               []json.RawMessage
		KeepDays            int
	}
	if json.Unmarshal(f.vault["_checklist"], &sent) != nil || sent.Agent != "Claude Code" || sent.Title != "Deploy" || sent.Intro != "Friday" ||
		sent.KeepDays != 3 || len(sent.Items) != 2 || string(sent.Items[1]) != `{"text":"Migrate","note":"5 min"}` {
		t.Errorf("sent %s", f.vault["_checklist"])
	}
	for _, id := range []string{"2", "3", "4", "5"} {
		if _, isErr := toolText(t, got[id]); !isErr {
			t.Errorf("call %s accepted", id)
		}
	}
}

func TestMCPChecklistAnswer(t *testing.T) {
	if a := checklistAnswer("Trip", "Checklists/Trip.md", 1, 0, quietAnswer{}); !strings.Contains(a, "(1 step)") || !strings.Contains(a, "kept until they delete it") ||
		!strings.Contains(a, "notification on their PC and phones") {
		t.Errorf("kept: %q", a)
	}
	q := quietAnswer{Quiet: true, Until: time.Now().Add(time.Hour)}
	if a := checklistAnswer("Trip", "Checklists/Trip.md", 4, 1, q); !strings.Contains(a, "Quiet hours until") || !strings.Contains(a, "removed in 1 day ") ||
		strings.Contains(a, "got a notification") {
		t.Errorf("quiet: %q", a)
	}
}
