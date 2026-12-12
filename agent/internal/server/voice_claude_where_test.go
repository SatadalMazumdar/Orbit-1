// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/voice"
)

// fakeWSL is WSL on a Windows PC: its distributions, what the probe finds, the folders there and Claude Code's file.
type fakeWSL struct {
	mu      sync.Mutex
	distros []claudecode.Distro
	listErr error
	info    claudecode.WSLInfo
	dirs    []string // folders that are there
	file    []byte   // ~/.claude.json
	read    []string // "distro path" read
	probes  int
}

func useFakeWSL(t *testing.T) *fakeWSL {
	f := &fakeWSL{
		distros: []claudecode.Distro{{Name: "Ubuntu-20.04", Default: true}, {Name: "Debian"}},
		info: claudecode.WSLInfo{Distro: "Ubuntu-20.04", Home: "/home/me", Shell: "/usr/bin/bash", Claude: "/home/me/.local/bin/claude",
			Version: "2.1.337 (Claude Code)", Interop: true, Mounts: []claudecode.Mount{{Win: "C:", Dir: "/mnt/c"}}},
		dirs: []string{"/home/me", "/home/me/src"},
	}
	oldList, oldProbe, oldDir, oldRead, oldExe := wslDistros, wslProbe, wslDirOK, wslRead, wslExe
	wslDistros = func() ([]claudecode.Distro, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.distros, f.listErr
	}
	wslProbe = func(distro string) (claudecode.WSLInfo, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.probes++
		info := f.info
		if distro != "" {
			info.Distro = distro
		}
		return info, nil
	}
	wslDirOK = func(distro, dir string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Contains(f.dirs, dir)
	}
	wslRead = func(distro, p string) ([]byte, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.read = append(f.read, distro+" "+p)
		if f.file == nil {
			return nil, errors.New("no such file")
		}
		return f.file, nil
	}
	wslExe = func() (string, error) { return `C:\Windows\System32\wsl.exe`, nil }
	t.Cleanup(func() { wslDistros, wslProbe, wslDirOK, wslRead, wslExe = oldList, oldProbe, oldDir, oldRead, oldExe })
	return f
}

// winClaudeDir makes Orbit's data folder for Claude a Windows path (C:\Orbit\claude), as WSL maps it: created
// relative to a temporary working folder on this test's Linux.
func winClaudeDir(t *testing.T) {
	t.Chdir(t.TempDir())
	old := claudeDir
	claudeDir = func() string { return `C:\Orbit\claude` }
	t.Cleanup(func() { claudeDir = old })
}

func setWhere(ce *claudeEnv, where, distro, dir string) {
	ce.cfg.Update(func(c *config.Config) error {
		c.Voice.Claude.Where, c.Voice.Claude.Distro, c.Voice.Claude.WSLDir = where, distro, dir
		return nil
	})
}

// In WSL, Claude Code starts there: its Linux path and folder, wsl.exe with the login shell, Orbit's files as WSL
// mounts them; the plain errors say what's missing.
func TestClaudeWSLOptions(t *testing.T) {
	ce := newClaudeEnv(t)
	f := useFakeWSL(t)
	winClaudeDir(t)
	setWhere(ce, config.ClaudeWhereWSL, "", "")
	o, err := ce.v.claudeOptions()
	if err != nil {
		t.Fatal(err)
	}
	// no folder chosen: an empty one of Orbit's, as WSL mounts it, never the home folder (audit 5.1.0, ai-agents 1)
	if o.WSL == nil || o.Exe != "/home/me/.local/bin/claude" || o.Dir != "/mnt/c/Orbit/claude/work" || o.NoFetch || o.WSL.Distro != "Ubuntu-20.04" ||
		o.WSL.Shell != "/usr/bin/bash" || o.WSL.Exe != `C:\Windows\System32\wsl.exe` || len(o.AddDirs) != 0 {
		t.Fatalf("options %+v %+v", o, o.WSL)
	}
	a, err := claudecode.Args(o)
	if err != nil || !slices.Contains(a, "/mnt/c/Orbit/claude/prompt.txt") {
		t.Fatalf("args %q %v", a, err)
	}
	if p := ce.v.claudePlaceNow(); p != (claudePlace{WSL: true, Dir: "/mnt/c/Orbit/claude/work"}) {
		t.Fatalf("place %+v", p)
	}
	ce.v.claudeAsk("what's in my src folder?")
	meetWait(t, "the answer", func() bool { f := ce.conv(0); return f != nil && len(f.questions()) == 1 })
	if ce.opts[0].WSL == nil {
		t.Fatal("not started in WSL")
	}

	setWhere(ce, config.ClaudeWhereWSL, "Debian", "/home/me/src")
	if o, err := ce.v.claudeOptions(); err != nil || o.Dir != "/home/me/src" || o.WSL.Distro != "Debian" || o.NoFetch {
		t.Fatalf("Debian: %+v %v", o, err)
	}
	// the home folder chosen by the user: web search, but no web fetch
	for _, d := range []string{"/home/me", "/home", "/"} {
		f.mu.Lock()
		f.dirs = append(f.dirs, d)
		f.mu.Unlock()
		setWhere(ce, config.ClaudeWhereWSL, "", d)
		if o, err := ce.v.claudeOptions(); err != nil || o.Dir != d || !o.NoFetch {
			t.Fatalf("%s: %+v %v", d, o, err)
		}
	}
	for _, c := range []struct {
		distro, dir string
		set         func()
		want        string
	}{
		{"", "/home/me/gone", nil, "Claude's folder isn't there in Ubuntu-20.04"},
		{"Arch", "", nil, "Arch isn't installed in WSL"},
		{"", "", func() { f.info.Claude = "" }, "Claude Code isn't installed in Ubuntu-20.04"},
		{"", "", func() { f.listErr = claudecode.ErrNoWSL }, "WSL isn't installed on this PC"},
	} {
		if c.set != nil {
			f.mu.Lock()
			c.set()
			f.mu.Unlock()
		}
		ce.v.wslForget()
		setWhere(ce, config.ClaudeWhereWSL, c.distro, c.dir)
		if _, err := ce.v.claudeOptions(); err == nil || err.Error() != c.want {
			t.Errorf("%+v: %v, want %q", c, err, c.want)
		}
	}
	if ok, _ := ce.v.claudeStatus(); ok {
		t.Error("found without WSL")
	}
}

// What WSL said is kept a while: asking again doesn't run wsl.exe again.
func TestClaudeWSLCache(t *testing.T) {
	ce := newClaudeEnv(t)
	f := useFakeWSL(t)
	setWhere(ce, config.ClaudeWhereWSL, "", "")
	for range 3 {
		if ok, ver := ce.v.claudeStatus(); !ok || ver != "2.1.337" {
			t.Fatalf("status %v %q", ok, ver)
		}
	}
	if f.probes != 1 {
		t.Fatalf("%d probes", f.probes)
	}
}

// The key changes with the place, so a running conversation ends and the next one starts in the new place.
func TestClaudeKeyWhere(t *testing.T) {
	a := config.Voice{Enabled: true, Claude: config.VoiceClaude{Enabled: true}}
	keys := map[string]bool{claudeKey(a): true}
	for _, c := range []config.VoiceClaude{{Enabled: true, Where: "wsl"}, {Enabled: true, Where: "wsl", Distro: "Debian"},
		{Enabled: true, Where: "wsl", WSLDir: "/home/me/src"}} {
		b := a
		b.Claude = c
		if keys[claudeKey(b)] {
			t.Errorf("%+v: same key", c)
		}
		keys[claudeKey(b)] = true
	}
}

func TestClaudeWhereAPI(t *testing.T) {
	ce := newClaudeEnv(t)
	useFakeWSL(t)
	ce.cfg.Update(func(c *config.Config) error { // voice can be saved on this test's OS too
		c.Voice = config.Voice{Mic: "mic1", Enabled: voice.Supported()}
		return nil
	})
	var view struct {
		Claude voiceClaudeView `json:"claude"`
	}
	get := func() {
		w := ce.req("GET", "/api/voice", local, testKey, "")
		if w.Code != 200 {
			t.Fatalf("GET %d", w.Code)
		}
		view.Claude = voiceClaudeView{}
		json.Unmarshal(w.Body.Bytes(), &view)
	}
	get()
	if c := view.Claude; c.Where != "" || c.WSLHome != "" || !c.WSL.Available || !slices.Equal(c.WSL.Distros, []string{"Ubuntu-20.04", "Debian"}) ||
		c.WSL.Default != "Ubuntu-20.04" {
		t.Fatalf("GET %+v", c)
	}
	for body, want := range map[string]string{
		`{"claude":{"where":"docker"}}`:                    `where is "" (this computer) or "wsl"`,
		`{"claude":{"where":"wsl","distro":"Arch"}}`:       "Arch isn't installed in WSL",
		`{"claude":{"where":"wsl","distro":"a;b"}}`:        "that isn't a WSL distribution's name",
		`{"claude":{"where":"wsl","wslDir":"src"}}`:        "that isn't a full Linux path (it starts with /)",
		`{"claude":{"where":"wsl","wslDir":"/home/gone"}}`: "that folder isn't there in Ubuntu-20.04",
		`{"claude":{"wslDir":"/a\u0000b"}}`:                "that isn't a full Linux path (it starts with /)",
	} {
		w := ce.req("PUT", "/api/voice", local, testKey, body)
		var e struct{ Error string }
		json.Unmarshal(w.Body.Bytes(), &e)
		if w.Code != 400 || e.Error != want {
			t.Errorf("%s: %d %s, want %q", body, w.Code, w.Body, want)
		}
	}
	if c := ce.cfg.Get().Voice.Claude; c.Where != "" || c.Distro != "" || c.WSLDir != "" {
		t.Fatalf("a refused PUT saved %+v", c)
	}
	w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"where":"wsl","distro":"debian","wslDir":" /home/me/src/ "}}`)
	if w.Code != 200 {
		t.Fatalf("PUT %d %s", w.Code, w.Body)
	}
	if c := ce.cfg.Get().Voice.Claude; c.Where != "wsl" || c.Distro != "Debian" || c.WSLDir != "/home/me/src" {
		t.Fatalf("saved %+v", c)
	}
	get()
	if c := view.Claude; c.Where != "wsl" || c.Distro != "Debian" || c.WSLDir != "/home/me/src" || c.WSLHome != "/home/me" ||
		voice.Supported() && (!c.Found || c.Version != "2.1.337") {
		t.Fatalf("GET %+v", c)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"where":"pc"}}`); w.Code != 200 || ce.cfg.Get().Voice.Claude.Where != "" {
		t.Fatalf("back to this PC: %d %s", w.Code, w.Body)
	}

	goos = "darwin" // a Mac has no WSL
	get()
	if view.Claude.WSL.Available || view.Claude.WSL.Distros == nil {
		t.Fatalf("Mac %+v", view.Claude.WSL)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"where":"wsl"}}`); w.Code != 400 {
		t.Fatalf("WSL on a Mac: %d", w.Code)
	}
}

// A meeting's session in WSL: the MCP servers are Claude Code's own there (its file, Linux folders), and Orbit's
// meeting server is Orbit.exe as WSL mounts it, its URL and token going across with WSLENV.
func TestMeetSessionWSL(t *testing.T) {
	se := newMeetSessEnv(t)
	f := useFakeWSL(t)
	winClaudeDir(t)
	setWhere(se.claudeEnv, config.ClaudeWhereWSL, "", "/home/me/src")
	b, _ := json.Marshal(map[string]any{
		"mcpServers": map[string]any{"github": map[string]any{"command": "npx", "args": []string{"gh-mcp"}}},
		"projects": map[string]any{
			"/home/me/src": map[string]any{"mcpServers": map[string]any{"linear": map[string]any{"command": "uvx"}}},
			"/home/me":     map[string]any{"mcpServers": map[string]any{"other": map[string]any{"command": "y"}}},
		},
	})
	f.file = b
	w := se.req("GET", "/api/voice/claude/mcp", local, testKey, "")
	if w.Code != 200 || w.Body.String() != `{"servers":[{"name":"github","on":false},{"name":"linear","on":false}],"allowed":[],"found":true}`+"\n" {
		t.Fatalf("GET %d %s", w.Code, w.Body)
	}
	if !slices.Contains(f.read, "Ubuntu-20.04 /home/me/.claude.json") {
		t.Fatalf("read %q", f.read)
	}
	se.cfg.Update(func(c *config.Config) error { c.Voice.Claude.MCP = []string{"linear"}; return nil })
	if err := se.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	se.v.claudeAsk("what did they say?")
	meetWait(t, "the question", func() bool { f := se.conv(0); return f != nil && len(f.questions()) == 1 })
	se.claudeEnv.mu.Lock()
	o := se.opts[0]
	se.claudeEnv.mu.Unlock()
	if o.WSL == nil || !slices.Equal(o.MCPServers, []string{claudecode.MeetingServer, "linear"}) {
		t.Fatalf("options %+v", o)
	}
	cfg, _ := os.ReadFile(o.MCPConfig)
	var got struct {
		MCPServers map[string]struct {
			Command string            `json:"command"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	json.Unmarshal(cfg, &got)
	m := got.MCPServers[claudecode.MeetingServer]
	if m.Command != "/mnt/c/Program Files/Orbit/Orbit.exe" || m.Env["WSLENV"] != "ORBIT_MEETING_URL/w:ORBIT_MEETING_TOKEN/w" ||
		m.Env["ORBIT_MEETING_TOKEN"] == "" || got.MCPServers["linear"].Command != "uvx" {
		t.Fatalf("MCP file %s", cfg)
	}
	if a, err := claudecode.Args(o); err != nil || !slices.Contains(a, "/mnt/c/Orbit/claude/"+strings.ReplaceAll(o.MCPConfig[len(`C:\Orbit\claude\`):], `\`, "/")) {
		t.Fatalf("args %q %v", a, err)
	}
}

func TestMeetWSLServer(t *testing.T) {
	w := &claudecode.WSL{Mounts: claudecode.Mounts{Distro: "Ubuntu-20.04", List: []claudecode.Mount{{Win: "C:", Dir: "/mnt/c"}}}}
	env := map[string]string{}
	if _, err := meetWSLServer(w, `C:\Orbit\Orbit.exe`, env); err == nil || !strings.Contains(err.Error(), "can't be started from Ubuntu-20.04") {
		t.Fatalf("no interop: %v", err)
	}
	w.Interop = true
	if _, err := meetWSLServer(w, `\\nas\apps\Orbit.exe`, env); err == nil {
		t.Fatal("a share WSL doesn't mount")
	}
	if p, err := meetWSLServer(w, `C:\Users\Me\AppData\Local\Programs\Orbit\Orbit.exe`, env); err != nil ||
		p != "/mnt/c/Users/Me/AppData/Local/Programs/Orbit/Orbit.exe" || env["WSLENV"] == "" {
		t.Fatalf("%q %v %v", p, err, env)
	}
}
