// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/config"
)

// Ask Claude reading Orbit Notes through Orbit's notes tools, with the real Claude Code (PROTOCOL 49.7), run by hand
// on Linux, where Claude Code runs as in WSL: ORBIT_CLAUDE_NOTESTOOLS=<this agent's orbit binary, built for Linux>
// and `claude` signed in on the PATH. It costs a little of the user's Claude usage (the cheapest model, Haiku), so it
// never runs otherwise. WSL is played by this Linux: the vault is a tiny temporary one WSL has no path for (as G:\
// is), Orbit's data folder is C:\Orbit\claude and Orbit's program C:\Orbit\bin\orbit, both "mounted" at a temporary
// folder, and Orbit listens on 127.0.0.1. One question only the vault can answer, then one plain one without the
// tools to compare how long Claude Code takes to start. What happened goes to ORBIT_CLAUDE_NOTESTOOLS_OUT (a folder).
func TestClaudeNotesRealClaude(t *testing.T) {
	bin := os.Getenv("ORBIT_CLAUDE_NOTESTOOLS")
	if bin == "" {
		t.Skip("set ORBIT_CLAUDE_NOTESTOOLS to an orbit binary to run the real Claude Code")
	}
	exe, err := exec.LookPath("claude")
	if err != nil {
		t.Skip("no claude on the PATH")
	}
	ce := newChatEnv(t)
	f := useFakeWSL(t)
	winClaudeDir(t)
	mnt, home := t.TempDir(), t.TempDir()
	cwd, _ := os.Getwd()
	os.MkdirAll(filepath.Join(mnt, "Orbit", "claude"), 0o700)
	os.MkdirAll(filepath.Join(mnt, "Orbit", "bin"), 0o700)
	if err := os.Symlink(filepath.Join(mnt, "Orbit", "claude"), filepath.Join(cwd, `C:\Orbit\claude`)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, filepath.Join(mnt, "Orbit", "bin", "orbit")); err != nil {
		t.Fatal(err)
	}
	oldExe := meetExe
	meetExe = func() (string, error) { return `C:\Orbit\bin\orbit`, nil }
	t.Cleanup(func() { meetExe = oldExe })
	f.mu.Lock()
	f.info.Home, f.info.Claude, f.info.Mounts = home, exe, []claudecode.Mount{{Win: "C:", Dir: mnt}}
	f.mu.Unlock()
	setWhere(ce, config.ClaudeWhereWSL, "", "")
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Model = "haiku"; return nil })

	ln, err := net.Listen("tcp", "127.0.0.1:0") // Orbit, where the notes server asks it
	if err != nil {
		t.Fatal(err)
	}
	hs := &http.Server{Handler: ce.srv.Handler()}
	go hs.Serve(ln)
	t.Cleanup(func() { hs.Close() })
	ce.srv.opt.Port = ln.Addr().(*net.TCPAddr).Port

	vt, err := ce.srv.vaultOpen()
	if err != nil {
		t.Fatal(err)
	}
	for p, text := range map[string]string{
		"Projects/Heron offsite.md": "# Heron offsite\n\nThe Heron team offsite is in Porto from 14 to 16 March. " +
			"The meeting room door code word is \"blue lantern\". Ana books the train.\n",
		"Inbox/Groceries.md": "# Groceries\n\n- oat milk\n- lemons\n",
	} {
		fp := filepath.Join(vt.Root(), filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(fp), 0o700)
		os.WriteFile(fp, []byte(text), 0o600)
	}
	vt.Rescan()

	var mu sync.Mutex
	var did []string // what happened, with times since Claude Code started
	var t0 time.Time
	mark := func(s string) {
		mu.Lock()
		did = append(did, fmt.Sprintf("%6.2fs %s", time.Since(t0).Seconds(), s))
		mu.Unlock()
	}
	claudeStart = func(o claudecode.Options) (claudeConv, error) {
		a, err := claudecode.Args(o)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		t0 = time.Now()
		did = append(did, "claude "+strings.Join(a, " "))
		if o.MCPConfig != "" {
			b, _ := os.ReadFile(o.MCPConfig)
			did = append(did, "MCP file: "+tokenOut(string(b)))
		}
		mu.Unlock()
		seen := map[claudecode.Kind]bool{}
		return startReal(o.Exe, o.Dir, a, func(l claudecode.Line) {
			switch {
			case l.Kind == claudecode.Tool:
				mark("tool: " + l.Tool)
			case l.Kind == claudecode.Init && !seen[l.Kind], l.Kind == claudecode.Text && !seen[l.Kind], l.Kind == claudecode.Result:
				seen[l.Kind] = true
				mark([]string{"", "init", "", "first words", "", "answer", ""}[l.Kind])
			}
		})
	}
	ask := func(q string) chatTurn {
		ce.v.claudeAsk(q) // as "Orbit, ask Claude …" (the voice is a fake one: nothing is heard)
		for i := 0; i < 1200; i++ {
			c := &ce.v.claude
			c.mu.Lock()
			var tr chatTurn
			if c.chat != nil && len(c.chat.turns) > 0 {
				tr = c.chat.turns[len(c.chat.turns)-1]
			}
			c.mu.Unlock()
			if tr.Q == q && tr.State != turnAsking {
				return tr
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("no answer to %q", q)
		return chatTurn{}
	}

	q1 := "What's the code word for the meeting room door at the Heron offsite?"
	tr := ask(q1)
	mark("Q: " + q1)
	mark("A: " + tr.A + nonEmpty(tr.Error, ""))
	ce.v.claudeEndPlain(nil)

	// the same Claude Code without the tools (they can't run): how long it takes to start, to compare
	meetExe = func() (string, error) { return "", os.ErrNotExist }
	q2 := "Reply with just the word: ok"
	tr2 := ask(q2)
	mark("Q: " + q2)
	mark("A: " + tr2.A + nonEmpty(tr2.Error, ""))
	ce.v.claudeEndPlain(nil)

	// the notes server alone, as Claude Code starts it: start, initialize, tools/list (no Claude usage)
	meetExe = func() (string, error) { return `C:\Orbit\bin\orbit`, nil }
	tok, err := ce.v.notesTokenAdd()
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	for range 5 {
		times = append(times, handshake(t, bin, ce.srv.opt.Port, tok))
	}
	slices.Sort(times)
	ce.v.notesTokenDrop(tok)
	mark(fmt.Sprintf("notes server start to tools/list: %v (median of 5; %v to %v)", times[2], times[0], times[4]))

	mu.Lock()
	text := strings.Join(did, "\n") + "\n"
	mu.Unlock()
	t.Log(text)
	if out := os.Getenv("ORBIT_CLAUDE_NOTESTOOLS_OUT"); out != "" {
		os.MkdirAll(out, 0o700)
		os.WriteFile(filepath.Join(out, "real-run.txt"), []byte(text), 0o600)
	}
	if !strings.Contains(strings.ToLower(tr.A), "blue lantern") {
		t.Fatalf("the answer hasn't the note's word: %q", tr.A)
	}
	if left, _ := filepath.Glob(filepath.Join(mnt, "Orbit", "claude", "ask-*")); len(left) != 0 {
		t.Fatalf("left %q", left)
	}
}

// tokenOut is an MCP file with its token hidden.
func tokenOut(s string) string {
	var f map[string]map[string]map[string]any
	if json.Unmarshal([]byte(s), &f) != nil {
		return "?"
	}
	for _, d := range f["mcpServers"] {
		if env, ok := d["env"].(map[string]any); ok {
			for k := range env {
				if strings.Contains(k, "TOKEN") {
					env[k] = "<token>"
				}
			}
		}
	}
	b, _ := json.Marshal(f)
	return string(b)
}

// handshake starts the notes server as Claude Code does and times it to its tool list.
func handshake(t *testing.T, bin string, port int, tok string) time.Duration {
	cmd := exec.Command(bin, "meeting-mcp", "notes")
	cmd.Env = append(os.Environ(), fmt.Sprintf("ORBIT_MEETING_URL=http://127.0.0.1:%d", port), "ORBIT_MEETING_TOKEN="+tok)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	defer in.Close()
	fmt.Fprintln(in, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	fmt.Fprintln(in, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	var names []string
	for sc.Scan() {
		var r struct {
			ID     int `json:"id"`
			Result struct {
				Tools []struct{ Name string } `json:"tools"`
			} `json:"result"`
		}
		json.Unmarshal(sc.Bytes(), &r)
		if r.ID == 2 {
			for _, tl := range r.Result.Tools {
				names = append(names, tl.Name)
			}
			break
		}
	}
	d := time.Since(start)
	sort.Strings(names)
	if !slices.Equal(names, []string{"db_query", "notes_list", "notes_read", "notes_search"}) {
		t.Fatalf("tools %q", names)
	}
	return d
}
