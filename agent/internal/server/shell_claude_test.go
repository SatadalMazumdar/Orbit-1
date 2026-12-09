// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"slices"
	"testing"

	"orbit/internal/platform"
	"orbit/internal/registry"
)

// The Ask Claude shortcuts in /api/app/shell (PROTOCOL 49.16): GET has each action with this OS's presets; PUT takes
// "<action>Key" like meetingKey ("" = off), refuses a preset that isn't this action's, and is enough by itself.
func TestShellClaudeKeys(t *testing.T) {
	sh := &fakeShell{on: true}
	e := newEnv(t, func(o *Options, _ *registry.Options) { o.Shell = sh })
	w := e.req("GET", "/api/app/shell", local, testKey, "")
	var got struct {
		Claude map[string]ActionKeyState `json:"claude"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for _, a := range platform.ClaudeHotkeys {
		k, ok := got.Claude[a]
		if !ok || k.Keys == nil || k.Supported != (len(platform.ActionKeys[a]) > 0) {
			t.Fatalf("%s: %+v (%s)", a, k, w.Body)
		}
	}
	if w := e.req("PUT", "/api/app/shell", local, testKey, `{"claudeKey":"","claudeLangKey":""}`); w.Code != 200 ||
		!slices.Equal(sh.actions, []string{"claude=", "claudeLang="}) {
		t.Fatalf("off: %d %v %s", w.Code, sh.actions, w.Body)
	}
	if w := e.req("PUT", "/api/app/shell", local, testKey, `{"claudeChatKey":"ctrl+alt+shift+m"}`); w.Code != 400 || len(sh.actions) != 2 {
		t.Fatalf("the meeting's preset for the chat: %d %v", w.Code, sh.actions)
	}
	for _, a := range platform.ClaudeHotkeys {
		if ks := platform.ActionKeys[a]; len(ks) > 0 {
			n := len(sh.actions)
			if w := e.req("PUT", "/api/app/shell", local, testKey, `{"`+a+`Key":"`+ks[1].ID+`"}`); w.Code != 200 || sh.actions[n] != a+"="+ks[1].ID {
				t.Fatalf("%s: %d %v", a, w.Code, sh.actions)
			}
		}
	}
}
