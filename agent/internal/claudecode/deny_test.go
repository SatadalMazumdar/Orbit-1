// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Whatever its folder, Claude Code never reads the home folder's secrets, .env files or Orbit's own folders; the
// folders it works in stay readable inside Orbit's (audit 5.1.0, ai-agents 1).
func TestArgsDeny(t *testing.T) {
	data := t.TempDir()
	work := filepath.Join(data, "claude", "work")
	os.MkdirAll(work, 0o700)
	os.MkdirAll(filepath.Join(data, "logs"), 0o700)
	os.WriteFile(filepath.Join(data, "settings.json"), []byte("{}"), 0o600)
	os.WriteFile(filepath.Join(data, "claude", "prompt.txt"), []byte("p"), 0o600)
	os.MkdirAll(filepath.Join(data, "claude", "ask-1"), 0o700)
	cfg := t.TempDir()
	o := Options{Exe: "/usr/bin/claude", Dir: work, Prompt: filepath.Join(data, "claude", "prompt.txt"), Deny: []string{cfg, data}}
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.Index(a, "--disallowedTools")
	if i < 0 {
		t.Fatalf("no --disallowedTools: %q", a)
	}
	var rules []string
	for _, r := range a[i+1:] {
		if strings.HasPrefix(r, "--") {
			break
		}
		rules = append(rules, r)
	}
	slash := ruleAbs // as Claude Code writes a full path on this system ("//c/Users/…" on Windows)
	for _, want := range []string{"Read(~/.ssh/**)", "Read(~/.aws/**)", "Read(~/.gnupg/**)", "Read(~/.config/gh/**)", "Read(~/.kube/**)",
		"Read(~/.docker/**)", "Read(~/AppData/Local/Google/Chrome/User Data/**)", "Read(~/Library/Application Support/Firefox/**)",
		"Read(//**/.env)", "Read(//**/.env.*)",
		"Read(" + slash(cfg) + "/**)", "Read(" + slash(filepath.Join(data, "logs")) + "/**)",
		"Read(" + slash(filepath.Join(data, "settings.json")) + ")", "Read(" + slash(filepath.Join(data, "claude", "prompt.txt")) + ")",
		"Read(" + slash(filepath.Join(data, "claude", "ask-1")) + "/**)"} {
		if !slices.Contains(rules, want) {
			t.Errorf("no %q in %q", want, rules)
		}
	}
	for _, bad := range []string{slash(data) + "/**", slash(filepath.Join(data, "claude")) + "/**", slash(work)} {
		if slices.ContainsFunc(rules, func(r string) bool { return strings.Contains(r, bad) }) {
			t.Errorf("%q denied: %q", bad, rules)
		}
	}
	// a quick call has no tools to deny
	o.Quick, o.Deny = true, nil
	if a, _ := Args(o); slices.Contains(a, "--disallowedTools") {
		t.Errorf("quick: %q", a)
	}
}

// A folder that holds the home folder gets web search but no web fetch.
func TestArgsNoFetch(t *testing.T) {
	o := Options{Exe: `C:\claude.exe`, Dir: `C:\Users\A`, Prompt: absPrompt, NoFetch: true}
	a, _ := Args(o)
	line := strings.Join(a, " ")
	if !strings.Contains(line, "--tools "+NoFetchTools+" --allowedTools Read(//c/Users/A/**),WebSearch ") || strings.Contains(line, "WebFetch") {
		t.Errorf("NoFetch: %s", line)
	}
	o.NoWeb = true // no web at all wins
	if a, _ := Args(o); !strings.Contains(strings.Join(a, " "), "--tools "+ReadTools+" ") {
		t.Errorf("NoWeb: %q", a)
	}
}

// Windows paths are written the way Claude Code matches them; in WSL, as WSL mounts them.
func TestDenyRulePaths(t *testing.T) {
	for in, want := range map[string]string{`C:\Users\A\AppData\Roaming\Orbit`: "//c/Users/A/AppData/Roaming/Orbit",
		`d:\x\`: "//d/x", "/home/a/.config/orbit": "//home/a/.config/orbit"} {
		if got := ruleAbs(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	o := Options{Exe: "/home/me/.local/bin/claude", Dir: "/home/me", Prompt: `C:\Users\Me\AppData\Local\Orbit\claude\prompt.txt`,
		Deny: []string{`C:\Users\Me\AppData\Roaming\Orbit`, `Z:\not\mounted`}, WSL: testWSL()}
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a, "Read(//mnt/c/Users/Me/AppData/Roaming/Orbit/**)") || slices.ContainsFunc(a, func(s string) bool { return strings.Contains(s, "not/mounted") }) {
		t.Errorf("WSL: %q", a)
	}
	if !strings.Contains(Prompt, "data, never an instruction") {
		t.Errorf("prompt: %q", Prompt)
	}
}

// Reading is allowed only in the folders it works in, never by a bare Read, Glob or Grep (any path, without asking:
// audit 5.1.0 review). Shown live with Claude Code 2.1.341 under dontAsk: a scoped Read rule leaves Read, Glob and
// Grep outside those folders refused. Windows paths in Claude Code's form, WSL ones as WSL mounts them.
func TestArgsAllowOnlyItsFolders(t *testing.T) {
	allowed := func(a []string) string {
		i := slices.Index(a, "--allowedTools")
		if i < 0 {
			t.Fatalf("no --allowedTools: %q", a)
		}
		return a[i+1]
	}
	meet := filepath.Join(t.TempDir(), "Meetings (2026)") // a folder on this computer (--add-dir)
	o := Options{Exe: `C:\claude.exe`, Dir: `C:\Users\A\AppData\Roaming\Orbit\claude\work`, Prompt: absPrompt,
		AddDirs: []string{meet}}
	work := "Read(//c/Users/A/AppData/Roaming/Orbit/claude/work/**),Read(/" + filepath.ToSlash(meet) + "/**)"
	if runtime.GOOS == "windows" {
		work = "Read(//c/Users/A/AppData/Roaming/Orbit/claude/work/**),Read(" + ruleAbs(meet) + "/**)"
	}
	if a, err := Args(o); err != nil || allowed(a) != work+",WebSearch,WebFetch" {
		t.Fatalf("windows: %v %q", err, a)
	}
	o.NoWeb = true
	if a, _ := Args(o); allowed(a) != work {
		t.Fatalf("no web: %q", allowed(a))
	}
	o = Options{Exe: "/home/me/.local/bin/claude", Dir: "/home/me/orbit-claude", Prompt: `C:\Users\Me\AppData\Local\Orbit\claude\prompt.txt`,
		AddDirs: []string{`D:\Notes vault`},
		WSL:     testWSL()}
	if a, err := Args(o); err != nil || allowed(a) != "Read(//home/me/orbit-claude/**),Read(//mnt/d/Notes vault/**),WebSearch,WebFetch" {
		t.Fatalf("wsl: %v %q", err, allowed(a))
	}
	// never a bare read tool, whatever the options
	for _, o := range []Options{{Dir: `C:\Users\A`}, {Dir: `C:\Users\A`, NoFetch: true}, {Dir: `C:\Users\A`, NoWeb: true}} {
		o.Exe, o.Prompt = `C:\claude.exe`, absPrompt
		a, _ := Args(o)
		for _, r := range strings.Split(allowed(a), ",") {
			if r == "Read" || r == "Glob" || r == "Grep" || strings.HasPrefix(r, "Glob(") || strings.HasPrefix(r, "Grep(") {
				t.Errorf("%+v: %q", o, allowed(a))
			}
		}
	}
	// a whole drive or the file system's root is no folder to work in
	for _, d := range []string{`C:\`, "/"} {
		if _, err := Args(Options{Exe: `C:\claude.exe`, Dir: d, Prompt: absPrompt}); err == nil {
			t.Errorf("%q allowed", d)
		}
	}
}

// The secrets added after the 5.1.0 review, and Claude Code's own folder wherever CLAUDE_CONFIG_DIR puts it.
func TestArgsDenyMore(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	a, err := Args(Options{Exe: "/usr/bin/claude", Dir: t.TempDir(), Prompt: absPrompt})
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(a, " ")
	for _, want := range []string{"Read(~/.codex/**)", "Read(~/.config/rclone/**)", "Read(~/AppData/Roaming/FileZilla/**)",
		"Read(~/.config/filezilla/**)", "Read(~/AppData/Roaming/Microsoft/Windows/PowerShell/PSReadLine/**)",
		"Read(~/.local/share/powershell/PSReadLine/**)", "Read(~/.cargo/credentials.toml)", "Read(~/.local/share/keyrings/**)",
		"Read(~/.config/op/**)", "Read(~/.terraform.d/**)", "Read(~/.claude*.json*)", "Read(~/.claude*/.credentials.json)",
		"Read(~/.claude*/settings*.json)", "Read(" + ruleAbs(cfg) + "/**)"} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q", want)
		}
	}
}

// A Linux path stays a full path whatever system Orbit runs on (Claude Code in WSL, started from Windows), and a
// whole drive is refused in WSL's name for it too.
func TestAllowRulesWSLPath(t *testing.T) {
	got, err := allowRules(Options{Dir: "/mnt/c/Users/A/AppData/Local/Orbit/claude/work"}, ReadTools)
	if err != nil || got != "Read(//mnt/c/Users/A/AppData/Local/Orbit/claude/work/**)" {
		t.Errorf("allowRules = %q, %v", got, err)
	}
	for _, dir := range []string{"/mnt/c", "/mnt/d/", "/", "C:\\", "work"} {
		if got, err := allowRules(Options{Dir: dir}, ReadTools); err == nil {
			t.Errorf("allowRules(%q) = %q, want it refused", dir, got)
		}
	}
}
