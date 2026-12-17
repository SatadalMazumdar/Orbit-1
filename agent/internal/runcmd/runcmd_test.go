// SPDX-License-Identifier: GPL-3.0-or-later

package runcmd

import (
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/config"
)

// hostile is text a shell would love to read twice: every one of these must reach the shell as one argument,
// byte for byte.
var hostile = []string{
	`echo "a b" 'c d'`,
	`echo a & echo b | more && del /q *`,
	`echo %USERPROFILE% %PATH:~0,3% !x!`,
	`echo $(id) ` + "`whoami`" + ` ${HOME} $((1+1))`,
	"line one\nline two\r\nline three",
	`trailing backslash \`,
	`quote then backslash \" \\" \\\`,
	`" --exec /bin/sh -c "rm -rf ~`,
	`-d Other --user root`,
	`héllo wörld ✓ 你好 🚀`,
	`a;b;c > out.txt 2>&1 < in.txt`,
	`^caret ^& "unbalanced`,
	"tab\there",
	`--% stop parsing`,
}

func exeFor(shell string) (string, error) {
	return map[string]string{config.ShellCmd: `C:\Windows\System32\cmd.exe`, config.ShellPowerShell: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
		config.ShellPwsh: `C:\Program Files\PowerShell\7\pwsh.exe`, config.ShellWSL: `C:\Windows\System32\wsl.exe`, config.ShellSh: "/bin/sh"}[shell], nil
}

func cmdOf(shell, text string) config.SavedCommand {
	return config.SavedCommand{ID: "c0ffee01", Name: "Test", Text: text, Shell: shell}
}

// sh, PowerShell and WSL: the text is exactly one argument, the last one, unchanged; everything before it is fixed.
func TestBuildPassesTheTextAsOneArgument(t *testing.T) {
	fixed := map[string][]string{
		config.ShellSh:         {"-c"},
		config.ShellPowerShell: {"-NoLogo", "-NoProfile", "-NonInteractive", "-Command"},
		config.ShellPwsh:       {"-NoLogo", "-NoProfile", "-NonInteractive", "-Command"},
		config.ShellWSL:        {"--cd", "~", "--exec", "/bin/bash", "-lc"},
	}
	for shell, before := range fixed {
		goos := "windows"
		if shell == config.ShellSh {
			goos = "linux"
		}
		for _, text := range hostile {
			p, err := Build(cmdOf(shell, text), goos, exeFor)
			if err != nil {
				t.Fatalf("%s %q: %v", shell, text, err)
			}
			want := append(slices.Clone(before), text)
			if !slices.Equal(p.Args, want) || p.CmdLine != "" {
				t.Errorf("%s %q:\n got %q (command line %q)\nwant %q", shell, text, p.Args, p.CmdLine, want)
			}
			if exe, _ := exeFor(shell); p.Exe != exe {
				t.Errorf("%s: program %q", shell, p.Exe)
			}
		}
	}
}

// Command Prompt doesn't read arguments: it gets cmd.exe /d /s /c "<text>", the text between the outer quotes as it is.
func TestBuildCommandPrompt(t *testing.T) {
	const head = `"C:\Windows\System32\cmd.exe" /d /s /c "`
	for _, text := range hostile {
		if strings.ContainsAny(text, "\r\n") {
			if _, err := Build(cmdOf(config.ShellCmd, text), "windows", exeFor); err == nil {
				t.Errorf("cmd took several lines: %q", text)
			}
			continue
		}
		p, err := Build(cmdOf(config.ShellCmd, text), "windows", exeFor)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if p.CmdLine != head+text+`"` || len(p.Args) != 0 {
			t.Errorf("%q:\n got %q %q", text, p.CmdLine, p.Args)
		}
	}
	// the line break a paste ends with doesn't end the command line early
	p, err := Build(cmdOf(config.ShellCmd, "  dir /b\r\n"), "windows", exeFor)
	if err != nil || p.CmdLine != head+`dir /b"` {
		t.Errorf("pasted line: %q %v", p.CmdLine, err)
	}
}

// WSL: the distribution and the folder are their own arguments, checked before; the folder is a Linux one.
func TestBuildWSL(t *testing.T) {
	c := cmdOf(config.ShellWSL, "make test")
	c.Distro, c.Dir = "Ubuntu-24.04", "/home/me/my project"
	p, err := Build(c, "windows", exeFor)
	want := []string{"-d", "Ubuntu-24.04", "--cd", "/home/me/my project", "--exec", "/bin/bash", "-lc", "make test"}
	if err != nil || !slices.Equal(p.Args, want) || p.Dir != "" {
		t.Errorf("got %q dir %q err %v", p.Args, p.Dir, err)
	}
	for _, distro := range []string{"-u", "Ubuntu --exec", "a b", "x;y", `"`, "--cd"} {
		c.Distro = distro
		if _, err := Build(c, "windows", exeFor); err == nil {
			t.Errorf("distribution %q was accepted", distro)
		}
	}
}

// A shell that belongs to another system, or isn't installed, starts nothing.
func TestBuildRefuses(t *testing.T) {
	for _, shell := range []string{config.ShellCmd, config.ShellPowerShell, config.ShellPwsh, config.ShellWSL} {
		if _, err := Build(cmdOf(shell, "x"), "linux", exeFor); !errors.Is(err, ErrNotHere) {
			t.Errorf("%s on Linux: %v", shell, err)
		}
		if _, err := Build(cmdOf(shell, "x"), "darwin", exeFor); !errors.Is(err, ErrNotHere) {
			t.Errorf("%s on macOS: %v", shell, err)
		}
	}
	if _, err := Build(cmdOf(config.ShellSh, "x"), "windows", exeFor); !errors.Is(err, ErrNotHere) {
		t.Errorf("sh on Windows: %v", err)
	}
	if _, err := Build(cmdOf("fish", "x"), "linux", exeFor); err == nil {
		t.Error("an unknown shell was planned")
	}
	gone := errors.New("PowerShell 7 isn't installed on this PC")
	if _, err := Build(cmdOf(config.ShellPwsh, "x"), "windows", func(string) (string, error) { return "", gone }); !errors.Is(err, gone) {
		t.Errorf("a shell that isn't installed: %v", err)
	}
	c := cmdOf(config.ShellPowerShell, "x")
	c.Dir = `C:\My Projects`
	if p, _ := Build(c, "windows", exeFor); p.Dir != `C:\My Projects` {
		t.Errorf("folder %q", p.Dir)
	}
}

func TestOutputStripsTerminalCodes(t *testing.T) {
	cases := map[string]string{
		"\x1b[31mred\x1b[0m plain":                          "red plain",
		"\x1b[1;32;40mok\x1b[m\r\n":                         "ok\n",
		"\x1b]0;window title\x07after":                      "after",
		"\x1b]8;;https://x.example\x1b\\link\x1b]8;;\x1b\\": "link",
		"a\rb":                               "a\nb",
		"a\r\nb\r\n":                         "a\nb\n",
		"bell\x07 null\x00 back\x08 del\x7f": "bell null back del",
		"tab\tkept":                          "tab\tkept",
		"\x1b(Bcharset \x1b=keypad":          "charset keypad",
		"\x1b[2K\x1b[1Gprogress 50%\x1b[2K\x1b[1Gdone": "progress 50%done",
		"héllo ✓ 你好":                                   "héllo ✓ 你好",
		"bad \xff byte":                                "bad \uFFFD byte",
	}
	for in, want := range cases {
		var o Output
		o.Write([]byte(in))
		if got, cut := o.Text(); got != want || cut {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
		// the same however the stream is cut into writes
		var b Output
		for i := 0; i < len(in); i++ {
			b.Write([]byte{in[i]})
		}
		if got, _ := b.Text(); got != want {
			t.Errorf("%q byte by byte → %q, want %q", in, got, want)
		}
	}
}

func TestOutputIsCut(t *testing.T) {
	var o Output
	line := strings.Repeat("x", 99) + "\n"
	for i := 0; i < 2000; i++ { // 200 KB
		if n, err := o.Write([]byte(line)); n != len(line) || err != nil {
			t.Fatalf("write: %d %v", n, err)
		}
	}
	text, cut := o.Text()
	if !cut || !strings.HasSuffix(text, "\n"+CutMark) || len(text) > MaxOutput+len(CutMark)+1 || len(text) < MaxOutput {
		t.Errorf("cut %v, %d bytes, ends %q", cut, len(text), text[len(text)-60:])
	}
	// never half a character at the cut
	var u Output
	u.Write([]byte("a" + strings.Repeat("你", MaxOutput)))
	if text, cut := u.Text(); !cut || strings.Contains(text, "\uFFFD") {
		t.Errorf("a character was split at the cut (cut %v)", cut)
	}
	var small Output
	small.Write([]byte("short"))
	if text, cut := small.Text(); cut || text != "short" {
		t.Errorf("a short output: %q %v", text, cut)
	}
}

// ---- the runs, with a pretend process -----------------------------------------------------------------------

type fakeProc struct {
	out    io.Writer
	exit   chan int
	killed chan struct{}
	once   sync.Once
}

func (p *fakeProc) Wait() int {
	select {
	case c := <-p.exit:
		return c
	case <-p.killed:
		return -1
	}
}
func (p *fakeProc) Kill() { p.once.Do(func() { close(p.killed) }) }

type fakeShell struct {
	mu      sync.Mutex
	procs   []*fakeProc
	started []config.SavedCommand
	fail    error
	timers  []func()
	limits  []time.Duration
	ended   []Run
}

func (f *fakeShell) manager() *Manager {
	return &Manager{
		Start: func(c config.SavedCommand, out io.Writer) (Proc, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.fail != nil {
				return nil, f.fail
			}
			p := &fakeProc{out: out, exit: make(chan int, 1), killed: make(chan struct{})}
			f.procs, f.started = append(f.procs, p), append(f.started, c)
			return p, nil
		},
		After: func(d time.Duration, fn func()) func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.timers, f.limits = append(f.timers, fn), append(f.limits, d)
			return func() bool { return true }
		},
		OnEnd: func(r Run) {
			f.mu.Lock()
			f.ended = append(f.ended, r)
			f.mu.Unlock()
		},
	}
}

func (f *fakeShell) proc(i int) *fakeProc {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.procs[i]
}

func waitState(t *testing.T, m *Manager, id, want string) Run {
	t.Helper()
	for i := 0; i < 400; i++ {
		if r, ok := m.Get(id); ok && r.State == want {
			return r
		}
		time.Sleep(5 * time.Millisecond)
	}
	r, _ := m.Get(id)
	t.Fatalf("run %s is %q, want %q", id, r.State, want)
	return Run{}
}

func TestRunLifecycle(t *testing.T) {
	f := &fakeShell{}
	m := f.manager()
	c := cmdOf(config.ShellSh, "make")
	c.TimeoutSec = 90
	r, err := m.Run(c, "Pixel", "ph1")
	if err != nil || r.State != Running || r.ID == "" || r.By != "Pixel" || r.Command != c.ID || r.Name != "Test" {
		t.Fatalf("start: %+v %v", r, err)
	}
	if f.limits[0] != 90*time.Second {
		t.Errorf("time limit %v", f.limits[0])
	}
	f.proc(0).out.Write([]byte("\x1b[32mbuilding\x1b[0m\r\n"))
	if got, _ := m.Get(r.ID); got.Output != "building\n" || got.State != Running {
		t.Errorf("while running: %+v", got)
	}
	f.proc(0).exit <- 0
	done := waitState(t, m, r.ID, Done)
	if done.Exit != 0 || done.Output != "building\n" {
		t.Errorf("done: %+v", done)
	}
	if last, ok := m.Last(c.ID); !ok || last.State != Done || last.Output != "" {
		t.Errorf("last: %+v", last)
	}
	// a failure keeps its exit code
	r2, _ := m.Run(c, "Pixel", "ph1")
	f.proc(1).exit <- 3
	if got := waitState(t, m, r2.ID, Failed); got.Exit != 3 {
		t.Errorf("failed: %+v", got)
	}
	// what OnEnd hears has no output in it
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.ended) != 2 || f.ended[0].Output != "" || f.ended[0].State != Done || f.ended[1].Exit != 3 {
		t.Errorf("ended: %+v", f.ended)
	}
}

func TestRunTimeoutAndStop(t *testing.T) {
	f := &fakeShell{}
	m := f.manager()
	c := cmdOf(config.ShellSh, "sleep 999")
	r, _ := m.Run(c, "Desk", "")
	f.timers[0]() // its time limit ends
	if got := waitState(t, m, r.ID, TimedOut); got.Exit != -1 {
		t.Errorf("timed out: %+v", got)
	}
	select {
	case <-f.proc(0).killed:
	default:
		t.Fatal("the time limit didn't kill it")
	}

	r2, _ := m.Run(c, "Pixel", "ph1")
	if m.Stop(r2.ID, func(r Run) bool { return r.ByID == "other" }) {
		t.Error("a device that may not stopped it")
	}
	if got, _ := m.Get(r2.ID); got.State != Running {
		t.Errorf("after a refused stop: %s", got.State)
	}
	if !m.Stop(r2.ID, func(r Run) bool { return r.ByID == "ph1" }) {
		t.Fatal("its own device couldn't stop it")
	}
	waitState(t, m, r2.ID, Stopped)
	if m.Stop(r2.ID, nil) || m.Stop("nope", nil) {
		t.Error("stopped something that wasn't running")
	}
	// a time limit that fires after it ended changes nothing
	f.timers[1]()
	if got, _ := m.Get(r2.ID); got.State != Stopped {
		t.Errorf("after a late timer: %s", got.State)
	}
}

func TestRunConcurrency(t *testing.T) {
	f := &fakeShell{}
	m := f.manager()
	one := cmdOf(config.ShellSh, "x")
	if _, err := m.Run(one, "Desk", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Run(one, "Desk", ""); !errors.Is(err, ErrBusy) {
		t.Errorf("a second run of the same command: %v", err)
	}
	many := one
	many.ID, many.Several = "c0ffee02", true
	for i := 1; i < MaxRunning; i++ {
		if _, err := m.Run(many, "Desk", ""); err != nil {
			t.Fatalf("run %d of a command that allows several: %v", i, err)
		}
	}
	if _, err := m.Run(many, "Desk", ""); !errors.Is(err, ErrFull) {
		t.Errorf("past the limit: %v", err)
	}
	if len(f.started) != MaxRunning {
		t.Errorf("%d processes were started", len(f.started))
	}
	f.proc(0).exit <- 0
	for i := 0; i < 400 && m.Running() == MaxRunning; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := m.Run(one, "Desk", ""); err != nil {
		t.Errorf("after one ended: %v", err)
	}
}

func TestRunsAreARing(t *testing.T) {
	f := &fakeShell{}
	m := f.manager()
	c := cmdOf(config.ShellSh, "x")
	var ids []string
	for i := 0; i < KeepRuns+3; i++ {
		r, err := m.Run(c, "Desk", "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
		f.proc(i).exit <- i
		waitState(t, m, r.ID, map[bool]string{true: Done, false: Failed}[i == 0])
	}
	runs := m.Runs(c.ID)
	if len(runs) != KeepRuns || runs[0].ID != ids[len(ids)-1] || runs[0].Exit != KeepRuns+2 {
		t.Fatalf("kept %d runs, newest %+v", len(runs), runs[0])
	}
	if _, ok := m.Get(ids[0]); ok {
		t.Error("the oldest run is still there")
	}
	m.Forget(c.ID)
	if len(m.Runs(c.ID)) != 0 {
		t.Error("Forget kept runs")
	}
	if _, ok := m.Last(c.ID); ok {
		t.Error("Forget kept a last run")
	}
}

func TestRunThatCannotStart(t *testing.T) {
	f := &fakeShell{fail: errors.New("WSL isn't installed on this PC")}
	m := f.manager()
	r, err := m.Run(cmdOf(config.ShellWSL, "x"), "Desk", "")
	if err != nil || r.State != Failed || r.Error != "WSL isn't installed on this PC" || r.Exit != -1 {
		t.Fatalf("got %+v %v", r, err)
	}
	if m.Running() != 0 {
		t.Error("a run that never started still counts")
	}
	if len(f.ended) != 1 {
		t.Errorf("OnEnd heard %d", len(f.ended))
	}
}

func TestForgetStopsWhatRuns(t *testing.T) {
	f := &fakeShell{}
	m := f.manager()
	c := cmdOf(config.ShellSh, "x")
	r, _ := m.Run(c, "Pixel", "ph1")
	m.Forget(c.ID)
	select {
	case <-f.proc(0).killed:
	case <-time.After(2 * time.Second):
		t.Fatal("Forget didn't stop the run")
	}
	_ = r
	other, _ := m.Run(config.SavedCommand{ID: "c0ffee09", Name: "O", Text: "x", Shell: config.ShellSh}, "Pixel", "ph1")
	m.StopWhere(func(r Run) bool { return r.ByID == "ph1" })
	waitState(t, m, other.ID, Stopped)
}
