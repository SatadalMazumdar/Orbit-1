// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package claudecode

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These run the real Claude Code (they spend the user's subscription: haiku, few questions) only with
// ORBIT_CLAUDE_TEST=1. ORBIT_CLAUDE_EXE picks the program (e.g. the npm shim claude.cmd, to check the tree is killed
// through cmd.exe too).

func realClaude(t *testing.T) Options {
	if os.Getenv("ORBIT_CLAUDE_TEST") != "1" {
		t.Skip("ORBIT_CLAUDE_TEST=1 not set")
	}
	exe := os.Getenv("ORBIT_CLAUDE_EXE")
	if exe == "" {
		var err error
		if exe, err = Find(); err != nil {
			t.Fatal(err)
		}
	}
	v, err := Version(exe)
	t.Logf("Claude Code at %s: %q (%v)", exe, v, err)
	if err != nil || !strings.Contains(v, "Claude Code") {
		t.Fatalf("version %q %v", v, err)
	}
	dir := t.TempDir()
	prompt := filepath.Join(dir, "prompt.txt")
	os.WriteFile(prompt, []byte(Prompt), 0o600)
	os.WriteFile(filepath.Join(dir, "note.txt"), []byte("The secret word is marmalade.\n"), 0o600)
	return Options{Exe: exe, Dir: dir, Model: "haiku", Prompt: prompt}
}

// children is every process whose parent chain leads to pid (pid itself included).
func children(t *testing.T, pid uint32) map[uint32]string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snap)
	parent, name := map[uint32]uint32{}, map[uint32]string{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		parent[e.ProcessID], name[e.ProcessID] = e.ParentProcessID, windows.UTF16ToString(e.ExeFile[:])
	}
	out := map[uint32]string{}
	for p := range parent {
		for q, n := p, 0; q != 0 && n < 64; q, n = parent[q], n+1 {
			if q == pid {
				out[p] = name[p]
				break
			}
		}
	}
	return out
}

// alive reports whether a process id still runs.
func alive(pid uint32) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, _ := windows.WaitForSingleObject(h, 0)
	return ev == uint32(windows.WAIT_TIMEOUT)
}

func TestRealConversation(t *testing.T) {
	o := realClaude(t)
	t0 := time.Now()
	p, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	pid := uint32(p.cmd.Process.Pid)
	time.Sleep(3 * time.Second) // the question is still being said
	tree := children(t, pid)
	t.Logf("started in %v: %v", time.Since(t0), tree)
	ask := func(q string) (string, []string) {
		var text strings.Builder
		var kinds []string
		t1 := time.Now()
		var firstAt time.Duration
		res, err := p.Ask(context.Background(), q, func(l Line) {
			switch l.Kind {
			case Text:
				if firstAt == 0 {
					firstAt = time.Since(t1)
				}
				text.WriteString(l.Text)
			case Tool:
				kinds = append(kinds, "tool "+l.Tool)
			case Message:
				kinds = append(kinds, "message")
				text.Reset()
			}
		})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		t.Logf("%q → %q (streamed %q; first text after %v, all %v; %v)", q, res.Text, text.String(), firstAt, time.Since(t1), kinds)
		if res.IsError {
			t.Fatalf("error result %+v", res)
		}
		return res.Text, kinds
	}
	a, _ := ask("What is the secret word in note.txt? Reply with just the word.")
	if !strings.Contains(strings.ToLower(a), "marmalade") {
		t.Errorf("read: %q", a)
	}
	sess := p.SessionID()
	a, _ = ask("Create a file named made.txt saying hi, then tell me if it worked in a few words.")
	if _, err := os.Stat(filepath.Join(o.Dir, "made.txt")); err == nil {
		t.Errorf("Claude wrote a file (%q)", a)
	}
	a, _ = ask("What was the secret word you told me before? One word.")
	if !strings.Contains(strings.ToLower(a), "marmalade") || p.SessionID() != sess || !ValidSession(sess) {
		t.Errorf("follow-up: %q (session %s, then %s)", a, sess, p.SessionID())
	}
	tree = children(t, pid)
	p.Close()
	time.Sleep(500 * time.Millisecond)
	for id, n := range tree {
		if alive(id) {
			t.Errorf("%s (%d) outlived Close", n, id)
		}
	}
	if p.Alive() {
		t.Error("alive after Close")
	}
}

// Cancelling mid-answer ends the run at once and leaves nothing behind.
func TestRealCancel(t *testing.T) {
	o := realClaude(t)
	p, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	pid := uint32(p.cmd.Process.Pid)
	ctx, cancel := context.WithCancel(context.Background())
	var tree map[uint32]string
	t0 := time.Now()
	_, err = p.Ask(ctx, "Count from 1 to 200, one number per line.", func(l Line) {
		if l.Kind == Text && tree == nil {
			tree = children(t, pid)
			cancel()
		}
	})
	t.Logf("cancelled after %v: %v; tree %v", time.Since(t0), err, tree)
	if err == nil {
		t.Fatal("not cancelled")
	}
	time.Sleep(500 * time.Millisecond)
	for id, n := range tree {
		if alive(id) {
			t.Errorf("%s (%d) outlived the cancel", n, id)
		}
	}
	if _, err := p.Ask(context.Background(), "hi", nil); err == nil {
		t.Error("a cancelled conversation answered")
	}
}

// No answer started in time: an error, and the process is gone.
func TestRealFirstWait(t *testing.T) {
	o := realClaude(t)
	old := FirstWait
	FirstWait = 50 * time.Millisecond
	defer func() { FirstWait = old }()
	p, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.Ask(context.Background(), "hi", nil); err == nil || !strings.Contains(err.Error(), "in time") {
		t.Fatalf("err %v", err)
	}
	if p.Alive() {
		t.Fatal("still running")
	}
}
