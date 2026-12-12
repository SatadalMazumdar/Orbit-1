// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/adb"
)

// Orbit's own adb server is stopped a while after the last adb command ends, not while one runs, and never adb's
// shared server.
func TestAdbStopsWhenIdle(t *testing.T) {
	e := newEnv(t, nil)
	var mu sync.Mutex
	var ran []string
	oldE, oldF := adbExec, adbFinder
	t.Cleanup(func() { adbExec, adbFinder = oldE, oldF })
	const wait = 50 * time.Millisecond
	e.srv.ext().adb.wait = wait
	adbFinder = func() adb.Finder {
		return adb.Finder{GOOS: "linux", LookPath: func(string) (string, error) { return "/fake/adb", nil }, IsFile: func(p string) bool { return p == "/fake/adb" }}
	}
	adbExec = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		mu.Lock()
		ran = append(ran, strings.Join(args, " "))
		mu.Unlock()
		return exec.CommandContext(ctx, "true")
	}
	kills := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, r := range ran {
			if r == "kill-server" {
				n++
			}
		}
		return n
	}
	c := e.srv.adbClient()
	if c.Port != adb.ServerPort {
		t.Fatalf("port %d", c.Port)
	}
	// a stream: its command lives as long as its context
	stream, end := context.WithCancel(context.Background())
	c.Exec(stream, c.Path, "exec-out", "screenrecord")
	if _, err := c.Version(context.Background()); err != nil { // a quick command meanwhile
		t.Fatal(err)
	}
	time.Sleep(4 * wait)
	if kills() != 0 {
		t.Fatal("stopped while a stream runs")
	}
	end()
	deadline := time.Now().Add(2 * time.Second)
	for kills() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if kills() != 1 {
		t.Fatalf("not stopped once idle: %v", ran)
	}
	// used again, then Orbit quits: stopped at once
	c.Version(context.Background())
	e.srv.StopAdb()
	if kills() != 2 {
		t.Fatalf("not stopped on quit: %v", ran)
	}
	time.Sleep(3 * wait)
	if kills() != 2 {
		t.Fatalf("stopped twice: %v", ran)
	}
	// adb's shared server (port 0 or 5037) is never counted nor stopped
	old := adbPort
	adbPort = 0
	defer func() { adbPort = old }()
	c0 := e.srv.adbClient()
	c0.Version(context.Background())
	time.Sleep(3 * wait)
	if kills() != 2 {
		t.Fatalf("the shared server was stopped: %v", ran)
	}
}
