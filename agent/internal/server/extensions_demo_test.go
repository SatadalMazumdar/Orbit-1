// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/platform"
)

// lockedBuf is a bytes.Buffer two goroutines may use.
type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// The sample extension (cmd/orbit-ext-demo) against a test server, as a stranger would run it: it connects, is
// allowed, puts its commands and a build card with a progress bar, and hears the Stop click and a command. Nothing
// reaches a real island or notification (the test's island and desktop are fakes).
func TestExtensionDemoClient(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs cmd/orbit-ext-demo")
	}
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	bin := filepath.Join(t.TempDir(), "orbit-ext-demo")
	if out, err := exec.Command(goBin, "build", "-o", bin, "../../cmd/orbit-ext-demo").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	e := newEnv(t, nil)
	cards := liveCards(t)
	ts := httptest.NewServer(e.srv.Handler())
	t.Cleanup(ts.Close) // after the demo is stopped (cleanups run last first): its event stream holds a connection
	var out lockedBuf
	cmd := exec.Command(bin, "-url", ts.URL, "-token", filepath.Join(t.TempDir(), "token"))
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	wait := func(what string, cond func() bool) {
		t.Helper()
		for end := time.Now().Add(15 * time.Second); !cond(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: never\n%s", what, out.String())
			}
		}
	}
	card := func(title string) *platform.IslandCard {
		for _, c := range cards() {
			if c.ID == "x:dev.orbit-demo:build" && (title == "" || c.Title == title) {
				return &c
			}
		}
		return nil
	}

	wait("the connect request", func() bool { return len(e.srv.xtList().Pending) == 1 })
	req := e.srv.xtList().Pending[0]
	if req.Manifest.ID != "dev.orbit-demo" || strings.Join(req.Manifest.Permissions, ",") != "notify,island,commands,devices" {
		t.Fatalf("request %+v", req)
	}
	if w := e.req("POST", "/api/extensions/pending/"+req.Request, local, testKey, `{"allow":true}`); w.Code != 200 {
		t.Fatalf("allow: %d %s", w.Code, w.Body)
	}
	wait("connected", func() bool {
		l := e.srv.xtList()
		return len(l.Extensions) == 1 && l.Extensions[0].State == "connected"
	})
	wait("the build card with progress", func() bool { c := card("Orbit demo: Building"); return c != nil && c.Progress > 0 })
	wait("the commands", func() bool { return len(e.srv.xtList().Extensions[0].Commands) == 2 })

	e.srv.cardClicked("x:dev.orbit-demo:build", "stop")
	wait("the Stop click", func() bool {
		return strings.Contains(out.String(), `event action {"button":"stop","card":"build","source":"island"}`)
	})
	wait("the stopped card", func() bool { return card("Orbit demo: Build stopped") != nil })

	if w := e.req("POST", "/api/extensions/dev.orbit-demo/action", local, testKey, `{"source":"command","command":"ping"}`); w.Code != 200 {
		t.Fatalf("command: %d %s", w.Code, w.Body)
	}
	wait("the command's notification", func() bool {
		e.srv.feedMu.Lock()
		defer e.srv.feedMu.Unlock()
		for _, it := range e.srv.feed {
			if it.From == "x:dev.orbit-demo" && it.Title == "Pong" {
				return true
			}
		}
		return false
	})
}
