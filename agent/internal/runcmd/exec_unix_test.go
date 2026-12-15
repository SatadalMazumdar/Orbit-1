// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package runcmd

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"orbit/internal/config"
)

// The real thing, with harmless commands only: echo, exit, sleep.

func realRun(t *testing.T, c config.SavedCommand) (*Manager, Run) {
	t.Helper()
	m := &Manager{}
	r, err := m.Run(c, "Desk", "")
	if err != nil {
		t.Fatal(err)
	}
	return m, r
}

func waitEnd(t *testing.T, m *Manager, id string) Run {
	t.Helper()
	for i := 0; i < 1000; i++ {
		if r, ok := m.Get(id); ok && r.State != Running {
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the run didn't end")
	return Run{}
}

func TestRealEchoAndExitCode(t *testing.T) {
	c := cmdOf(config.ShellSh, `echo "out $((2+3))"; echo err >&2; printf '\033[31mred\033[0m\n'; exit 3`)
	m, r := realRun(t, c)
	got := waitEnd(t, m, r.ID)
	if got.State != Failed || got.Exit != 3 {
		t.Errorf("state %s exit %d", got.State, got.Exit)
	}
	for _, want := range []string{"out 5\n", "err\n", "red\n"} {
		if !strings.Contains(got.Output, want) {
			t.Errorf("output %q has no %q", got.Output, want)
		}
	}
	if strings.Contains(got.Output, "\x1b") {
		t.Errorf("escape codes in %q", got.Output)
	}
	m2, r2 := realRun(t, cmdOf(config.ShellSh, "echo fine"))
	if got := waitEnd(t, m2, r2.ID); got.State != Done || got.Exit != 0 || got.Output != "fine\n" {
		t.Errorf("a command that works: %+v", got)
	}
}

// Hostile text reaches sh as it was saved: what sh prints is what a terminal would print for it.
func TestRealTextIsNotReadTwice(t *testing.T) {
	c := cmdOf(config.ShellSh, `printf '%s\n' 'a "b" $HOME `+"`id`"+` & | ; \'`)
	m, r := realRun(t, c)
	if got := waitEnd(t, m, r.ID); got.Output != `a "b" $HOME `+"`id`"+` & | ; \`+"\n" {
		t.Errorf("output %q", got.Output)
	}
}

func TestRealFolder(t *testing.T) {
	dir := t.TempDir()
	c := cmdOf(config.ShellSh, "pwd")
	c.Dir = dir
	m, r := realRun(t, c)
	if got := waitEnd(t, m, r.ID); strings.TrimSpace(got.Output) != dir {
		t.Errorf("ran in %q, want %q", got.Output, dir)
	}
	home, _ := os.UserHomeDir()
	m2, r2 := realRun(t, cmdOf(config.ShellSh, "pwd"))
	if got := waitEnd(t, m2, r2.ID); strings.TrimSpace(got.Output) != home {
		t.Errorf("without a folder it ran in %q, want %q", got.Output, home)
	}
	c.Dir = "/no/such/folder/here"
	m3, r3 := realRun(t, c)
	if got := waitEnd(t, m3, r3.ID); got.State != Failed || got.Error == "" || strings.Contains(got.Error, "such/folder") {
		t.Errorf("a folder that isn't there: %+v", got)
	}
}

func alive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	// gone but not yet collected by its new parent counts as dead
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return err == nil && !strings.Contains(string(stat), ") Z ")
}

func childPID(t *testing.T, m *Manager, id string) int {
	t.Helper()
	for i := 0; i < 500; i++ {
		r, _ := m.Get(id)
		if line, _, ok := strings.Cut(r.Output, "\n"); ok {
			pid, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil {
				t.Fatalf("no pid in %q", r.Output)
			}
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the command didn't print its child's pid")
	return 0
}

func gone(t *testing.T, pid int, what string) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if !alive(pid) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	syscall.Kill(pid, syscall.SIGKILL)
	t.Errorf("%s: the child process %d is still alive", what, pid)
}

// The time limit ends the command and what it started.
func TestRealTimeoutKillsTheTree(t *testing.T) {
	c := cmdOf(config.ShellSh, "sleep 60 & echo $!; wait")
	c.TimeoutSec = 1
	m, r := realRun(t, c)
	pid := childPID(t, m, r.ID)
	if !alive(pid) {
		t.Fatal("the child isn't running")
	}
	got := waitEnd(t, m, r.ID)
	if got.State != TimedOut || got.Ms < 900 || got.Ms > 8000 {
		t.Errorf("state %s after %d ms", got.State, got.Ms)
	}
	gone(t, pid, "after the time limit")
}

func TestRealStopKillsTheTree(t *testing.T) {
	m, r := realRun(t, cmdOf(config.ShellSh, "sleep 60 & echo $!; wait"))
	pid := childPID(t, m, r.ID)
	if !m.Stop(r.ID, nil) {
		t.Fatal("Stop found nothing")
	}
	if got := waitEnd(t, m, r.ID); got.State != Stopped {
		t.Errorf("state %s", got.State)
	}
	gone(t, pid, "after Stop")
}

// A command that floods its output doesn't block and doesn't grow Orbit: the first 64 KB are kept.
func TestRealOutputFlood(t *testing.T) {
	m, r := realRun(t, cmdOf(config.ShellSh, "head -c 3000000 /dev/zero | tr '\\0' 'x'; echo; echo end"))
	got := waitEnd(t, m, r.ID)
	if got.State != Done || !got.Cut || !strings.HasSuffix(got.Output, CutMark) || len(got.Output) > MaxOutput+100 {
		t.Errorf("state %s cut %v, %d bytes", got.State, got.Cut, len(got.Output))
	}
}
