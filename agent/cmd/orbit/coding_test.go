// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCodingLine(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string // "!" = an error
	}{
		{[]string{"on"}, "coding on"},
		{[]string{"on", "--for", "2h"}, "coding on 120"},
		{[]string{"on", "--for", "1h30m"}, "coding on 90"},
		{[]string{"on", "--for", "45"}, "coding on 45"},
		{[]string{"on", "--until", "09:00"}, "coding on until 09:00"},
		{[]string{"off"}, "coding off"},
		{[]string{"status"}, "coding status"},
		{[]string{"dry-run"}, "coding dry-run"},
		{nil, "!"},
		{[]string{"maybe"}, "!"},
		{[]string{"on", "--for", "25h"}, "!"},
		{[]string{"on", "--for", "30s"}, "!"},
		{[]string{"on", "--until", "9"}, "!"},
		{[]string{"on", "--until", "24:00"}, "!"},
		{[]string{"on", "--for", "2h", "--until", "09:00"}, "!"},
		{[]string{"off", "--for", "2h"}, "!"},
		{[]string{"status", "extra"}, "!"},
	} {
		got, err := codingLine(c.args)
		if err != nil {
			got = "!"
		}
		if got != c.want {
			t.Errorf("%v = %q (%v), want %q", c.args, got, err, c.want)
		}
	}
}

func TestCodingPipeWithoutServer(t *testing.T) {
	if _, ok := codingPipe("notify x"); ok {
		t.Error("handled a line that isn't coding")
	}
	if resp, ok := codingPipe("coding status"); !ok || !strings.HasPrefix(resp, "err ") {
		t.Errorf("no server: %q %v", resp, ok)
	}
	if !codingOutName("0123456789abcdef") || codingOutName("../../etc/passwd") || codingOutName("0123456789ABCDEF") {
		t.Error("codingOutName")
	}
}

// codingOrbit is an Orbit answering the Coding mode routes: kill asks the user, the first poll is answered with
// answer (killed / declined); a pid of 4 is refused.
func codingOrbit(t *testing.T, off bool, answer string) (*mcpOrbit, func() []map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var posted []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		write := func(st int, v any) { w.WriteHeader(st); json.NewEncoder(w).Encode(v) }
		if r.Header.Get("Authorization") != "Bearer orbx_ok" {
			write(401, map[string]string{"error": "unauthorized"})
			return
		}
		if off {
			write(403, map[string]string{"error": "module off"})
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		posted = append(posted, map[string]any{"path": r.Method + " " + r.URL.Path, "body": body})
		mu.Unlock()
		status := map[string]any{"status": map[string]any{"on": true, "source": "auto", "schedule": "auto"}, "reason": "nobody at the PC", "pauses": true}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/x/v1/coding", "POST /api/x/v1/coding/resume":
			write(200, status)
		case "POST /api/x/v1/coding/pause":
			if body["minutes"] == float64(30) {
				write(403, map[string]string{"error": "pauses off"})
				return
			}
			status["status"] = map[string]any{"on": false, "schedule": "auto", "pausedBy": "Claude Code", "pausedUntil": time.Now().Add(20 * time.Minute).UTC().Format(time.RFC3339)}
			write(200, status)
		case "GET /api/x/v1/coding/hogs":
			write(200, map[string]any{"watchdog": true, "hogs": []map[string]any{
				{"pid": 1234, "name": "node.exe", "cpu": 45.2, "gpu": 0, "minutesOver": 20, "watts": 29.4, "parentPid": 99, "parentName": "Code.exe", "orphaned": "no", "protected": true},
				{"pid": 4, "name": "csrss.exe", "cpu": 3, "orphaned": "unknown", "neverKill": "part of Windows", "hard": true}}})
		case "POST /api/x/v1/coding/kill":
			if body["pid"] == float64(4) {
				write(200, map[string]any{"id": "k4", "state": "refused", "result": "csrss.exe is part of Windows: no agent may end it", "name": "csrss.exe", "pid": 4})
				return
			}
			write(200, map[string]any{"id": "k1", "state": "asked", "asked": true, "name": "node.exe", "pid": 1234})
		case "GET /api/x/v1/coding/kill/k1":
			res := map[string]any{"id": "k1", "state": answer, "asked": true, "name": "node.exe", "pid": 1234, "result": "closed its window"}
			write(200, res)
		default:
			write(404, map[string]string{"error": "not found"})
		}
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "endpoint.json"), []byte(`{"url":"`+srv.URL+`","version":"5.2.0","pid":`+strconv.Itoa(os.Getpid())+`}`), 0o600)
	o := newMCPOrbit(dir)
	o.poll, o.wait = 10*time.Millisecond, 2*time.Second
	saveToken(t, o, "orbx_ok")
	return o, func() []map[string]any { mu.Lock(); defer mu.Unlock(); return append([]map[string]any(nil), posted...) }
}

func TestMCPCodingTools(t *testing.T) {
	o, posted := codingOrbit(t, false, "killed")
	got := session(t, o, initLine,
		callLine(1, "coding_mode", `{}`),
		callLine(2, "coding_mode", `{"action":"pause","minutes":20,"reason":"full build"}`),
		callLine(3, "coding_mode", `{"action":"pause"}`),
		callLine(4, "coding_mode", `{"action":"pause","minutes":61}`),
		callLine(5, "coding_mode", `{"action":"pause","minutes":30,"reason":"x"}`),
		callLine(6, "coding_mode", `{"action":"resume"}`),
		callLine(7, "power_hogs", `{}`),
		callLine(8, "kill_process", `{"pid":1234,"reason":"stuck dev server"}`),
		callLine(9, "kill_process", `{"pid":4,"reason":"busy"}`),
		callLine(10, "kill_process", `{"pid":1234}`))
	check := func(id, want string, isErr bool) {
		t.Helper()
		text, e := toolText(t, got[id])
		if e != isErr || !strings.Contains(text, want) {
			t.Errorf("%s: %q (error %v), want %q", id, text, e, want)
		}
	}
	check("1", "Coding mode is on (auto): nobody at the PC", false)
	check("2", "Paused for 20 min", false)
	check("3", "minutes is required", true)
	check("4", "minutes is required", true)
	check("5", "doesn't let agents pause", false)
	check("6", "Pause ended", false)
	check("7", "node.exe (pid 1234): 45% CPU, 0% GPU, over the limit for 20 min, about 29 W; parent Code.exe (pid 99); orphaned: no; protected", false)
	check("7", "csrss.exe (pid 4)", false)
	check("7", "never ended (part of Windows)", false)
	check("8", "Ended node.exe (pid 1234): closed its window. The user allowed it.", false)
	check("9", "Refused: csrss.exe is part of Windows", false)
	check("10", "reason is required", true)
	pauseOK, killOK := false, false // the calls may run in any order
	for _, p := range posted() {
		b, _ := p["body"].(map[string]any)
		switch p["path"] {
		case "POST /api/x/v1/coding/pause":
			pauseOK = pauseOK || b["agent"] == "Claude Code" && b["reason"] == "full build" && b["minutes"] == float64(20)
		case "POST /api/x/v1/coding/kill":
			killOK = killOK || b["agentPid"] == float64(os.Getppid()) && b["reason"] == "stuck dev server"
		}
	}
	if !pauseOK || !killOK {
		t.Errorf("bodies %v", posted())
	}

	o, _ = codingOrbit(t, false, "declined")
	got = session(t, o, initLine, callLine(1, "kill_process", `{"pid":1234,"reason":"stuck"}`))
	check("1", "The user said don't kill node.exe (pid 1234)", false)

	o, _ = codingOrbit(t, true, "")
	got = session(t, o, initLine, callLine(1, "coding_mode", `{}`), callLine(2, "power_hogs", `{}`), callLine(3, "kill_process", `{"pid":1,"reason":"x"}`))
	for _, id := range []string{"1", "2", "3"} {
		check(id, "Coding mode is off in Settings → Features", false)
	}
}
