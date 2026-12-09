// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// usageOrbit is an Orbit that answers GET /api/x/v1/usage for the token orbx_ok (404 with old: an older Orbit).
func usageOrbit(t *testing.T, old bool) (*mcpOrbit, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/x/v1/usage") {
			mu.Lock()
			asked = append(asked, r.Method+" "+r.URL.RequestURI())
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Header.Get("Authorization") != "Bearer orbx_ok":
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"unauthorized"}`))
		case r.URL.Path == "/api/x/v1/agent/hook": // the session's state ("working")
			w.Write([]byte(`{}`))
		case old || r.URL.Path != "/api/x/v1/usage":
			w.WriteHeader(404)
			w.Write([]byte(`{"error":"not found"}`))
		default:
			w.Write([]byte(`{"from":"2026-11-10","to":"2026-12-09","by":"` + r.URL.Query().Get("by") + `","periods":[],"derived":{}}`))
		}
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "endpoint.json"), []byte(`{"url":"`+srv.URL+`","version":"5.0.0","pid":`+strconv.Itoa(os.Getpid())+`}`), 0o600)
	o := newMCPOrbit(dir)
	o.poll, o.wait = 10*time.Millisecond, 2*time.Second
	saveToken(t, o, "orbx_ok")
	return o, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), asked...) }
}

func TestMCPUsage(t *testing.T) {
	o, asked := usageOrbit(t, false)
	got := session(t, o, initLine,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		callLine(2, "usage", `{}`),
		callLine(3, "usage", `{"days":7,"by":"day"}`),
		callLine(4, "usage", `{"days":0}`),
		callLine(5, "usage", `{"by":"month"}`))
	var tool map[string]any
	for _, x := range got["1"]["result"].(map[string]any)["tools"].([]any) {
		if m := x.(map[string]any); m["name"] == "usage" {
			tool = m
		}
	}
	props, _ := tool["inputSchema"].(map[string]any)["properties"].(map[string]any)
	if tool == nil || tool["annotations"].(map[string]any)["readOnlyHint"] != true || props["days"] == nil || props["by"] == nil {
		t.Fatalf("tool %v", tool)
	}
	if text, isErr := toolText(t, got["2"]); isErr || !strings.HasPrefix(text, `{"from":"2026-11-10"`) {
		t.Fatalf("usage: %q %v", text, isErr)
	}
	if text, isErr := toolText(t, got["3"]); isErr || !strings.Contains(text, `"by":"day"`) {
		t.Fatalf("by day: %q %v", text, isErr)
	}
	for _, id := range []string{"4", "5"} {
		if _, isErr := toolText(t, got[id]); !isErr {
			t.Errorf("%s: no error", id)
		}
	}
	a := asked() // the calls run side by side: in any order
	slices.Sort(a)
	if len(a) != 2 || a[0] != "GET /api/x/v1/usage" || a[1] != "GET /api/x/v1/usage?by=day&days=7" {
		t.Fatalf("asked %q", a)
	}
}

func TestMCPUsageOlderOrbit(t *testing.T) {
	o, _ := usageOrbit(t, true)
	got := session(t, o, initLine, callLine(1, "usage", `{}`))
	if text, isErr := toolText(t, got["1"]); !isErr || !strings.Contains(text, "too old") {
		t.Fatalf("%q %v", text, isErr)
	}
}
