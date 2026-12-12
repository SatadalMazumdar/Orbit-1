// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/voice"
)

// askMCPFile is a Claude Code file with a user server holding a key, a folder's own server, a server switched off
// for that folder and another folder's server.
func askMCPFile(dir string) []byte {
	b, _ := json.Marshal(map[string]any{
		"mcpServers": map[string]any{
			"github": map[string]any{"command": "npx", "args": []string{"gh-mcp"}, "env": map[string]string{"GITHUB_TOKEN": "ghp_SECRET1"}},
			"gitlab": map[string]any{"command": "glab-mcp"},
		},
		"projects": map[string]any{
			dir:          map[string]any{"mcpServers": map[string]any{"linear": map[string]any{"type": "http", "url": "https://mcp.linear.app/mcp"}}, "disabledMcpServers": []string{"gitlab"}},
			"/elsewhere": map[string]any{"mcpServers": map[string]any{"other": map[string]any{"command": "y"}}},
		},
	})
	return b
}

func setMCPAsk(ce *claudeEnv, ask string, ticked ...string) {
	ce.cfg.Update(func(c *config.Config) error {
		c.Voice.Claude.MCPAsk, c.Voice.Claude.MCP = ask, ticked
		return nil
	})
}

// askOpts asks the plain conversation q and gives the options of the process that answered it.
func (ce *claudeEnv) askOpts(t *testing.T, q string) (claudecode.Options, int) {
	t.Helper()
	ce.post("", `{"q":`+fmt.Sprintf("%q", q)+`}`)
	var o claudecode.Options
	var n int
	claudeWait(t, "the question", func() bool {
		ce.mu.Lock()
		defer ce.mu.Unlock()
		for i, f := range ce.convs {
			if slices.Contains(f.questions(), q) {
				o, n = ce.opts[i], i
				return true
			}
		}
		return false
	})
	claudeWait(t, "the answer", func() bool { return !ce.v.claudeBusy() })
	return o, n
}

// mcpFileServers are the servers in an MCP file, and the file's content.
func mcpFileServers(t *testing.T, p string) ([]string, string) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range f.MCPServers {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, string(b)
}

// Outside meetings Ask Claude gets no MCP server by default, the ticked ones or all of them (less those switched off
// in Claude Code) by choice: in a file of their own that goes with the process, each allowed by name, still strict;
// the conversation keeps its id when they change; the log says how many, never what.
func TestClaudeAskMCP(t *testing.T) {
	ce := newChatEnv(t)
	var mu sync.Mutex
	var logged []string
	oldLog := logf
	logf = func(format string, a ...any) {
		mu.Lock()
		logged = append(logged, fmt.Sprintf(format, a...))
		mu.Unlock()
	}
	t.Cleanup(func() { logf = oldLog })
	dir := ce.cfg.Get().Voice.Claude.Dir
	os.WriteFile(claudeConfigFile(), askMCPFile(filepath.ToSlash(dir)), 0o600)
	setMCPAsk(ce, "", "github")

	o, _ := ce.askOpts(t, "none?")
	if o.MCPConfig != "" || len(o.MCPServers) != 0 {
		t.Fatalf("no setting: %+v", o)
	}
	if cv := ce.chat(t); len(cv.MCP) != 0 {
		t.Fatalf("chat %q", cv.MCP)
	}

	// a crash left a file: it goes at the next start
	crash := filepath.Join(claudeDir(), "ask-crashed")
	os.MkdirAll(crash, 0o700)
	os.WriteFile(filepath.Join(crash, "mcp.json"), []byte("{}"), 0o600)

	setMCPAsk(ce, config.ClaudeMCPAskTicked, "github", "gitlab")
	if cv := ce.chat(t); !slices.Equal(cv.MCP, []string{"github"}) {
		t.Fatalf("chat %q", cv.MCP)
	}
	first := ce.conv(0)
	o, n := ce.askOpts(t, "ticked?")
	if n != 1 || first.Alive() || o.Resume != first.sess {
		t.Fatalf("the conversation didn't go on with its servers: %d %v %q", n, first.Alive(), o.Resume)
	}
	if !slices.Equal(o.MCPServers, []string{"github"}) || o.NoWeb {
		t.Fatalf("ticked: %q", o.MCPServers)
	}
	if _, err := os.Stat(crash); !os.IsNotExist(err) {
		t.Fatal("a crash's file stayed")
	}
	if d := filepath.Dir(o.MCPConfig); filepath.Dir(d) != claudeDir() || !strings.HasPrefix(filepath.Base(d), "ask-") {
		t.Fatalf("file %s", o.MCPConfig)
	}
	if st, err := os.Stat(o.MCPConfig); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v %v", st, err)
	}
	if names, _ := mcpFileServers(t, o.MCPConfig); !slices.Equal(names, []string{"github"}) {
		t.Fatalf("file %q", names)
	}
	a, err := claudecode.Args(o)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(a, " ")
	if !strings.Contains(line, "--allowedTools Read(/"+filepath.ToSlash(o.Dir)+"/**),WebSearch,WebFetch,mcp__github ") || !strings.Contains(line, "--permission-mode dontAsk") ||
		!strings.Contains(line, "--strict-mcp-config") || !strings.Contains(line, "--mcp-config "+o.MCPConfig) ||
		!strings.Contains(line, "--tools "+claudecode.Tools+" ") {
		t.Fatalf("args %q", a)
	}

	// all of them, less the one switched off for this folder; the running conversation goes on with them
	setMCPAsk(ce, config.ClaudeMCPAskAll, "github")
	if cv := ce.chat(t); !slices.Equal(cv.MCP, []string{"github", "linear"}) {
		t.Fatalf("chat %q", cv.MCP)
	}
	prev, prevFile := ce.conv(1), o.MCPConfig
	o, n = ce.askOpts(t, "all?")
	if n != 2 || prev.Alive() || o.Resume != first.sess || !slices.Equal(o.MCPServers, []string{"github", "linear"}) {
		t.Fatalf("all: %d %q %q", n, o.Resume, o.MCPServers)
	}
	if _, err := os.Stat(filepath.Dir(prevFile)); !os.IsNotExist(err) {
		t.Fatal("the last process's file stayed")
	}
	names, content := mcpFileServers(t, o.MCPConfig)
	if !slices.Equal(names, []string{"github", "linear"}) || !strings.Contains(content, "gh-mcp") || !strings.Contains(content, "mcp.linear.app") {
		t.Fatalf("file %s", content)
	}

	// the same servers: the same process
	if _, n = ce.askOpts(t, "again?"); n != 2 {
		t.Fatalf("restarted without a change: %d", n)
	}
	// Claude Code's list changes (seen after claudeAskFor): it goes on with the new list
	old := claudeAskFor
	claudeAskFor = 0
	t.Cleanup(func() { claudeAskFor = old })
	b, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"github": map[string]any{"command": "npx"}}})
	os.WriteFile(claudeConfigFile(), b, 0o600)
	if o, n = ce.askOpts(t, "fewer?"); n != 3 || !slices.Equal(o.MCPServers, []string{"github"}) || o.Resume != first.sess {
		t.Fatalf("list changed: %d %q", n, o.MCPServers)
	}

	// the process ends: its file goes
	ce.v.claudeEndPlain(nil)
	if _, err := os.Stat(filepath.Dir(o.MCPConfig)); !os.IsNotExist(err) {
		t.Fatal("the file outlived its process")
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(logged, "voice: Claude's conversation started (MCP servers: 2)") ||
		!slices.Contains(logged, "voice: Claude's conversation started (MCP servers: 1)") {
		t.Fatalf("log %q", logged)
	}
	for _, l := range logged {
		if strings.Contains(l, "SECRET") || strings.Contains(l, "gh-mcp") {
			t.Fatalf("logged %q", l)
		}
	}
}

// A conversation without the web (other people's words: a meeting's continued in the chat) never gets them.
func TestClaudeAskMCPNoWeb(t *testing.T) {
	ce := newChatEnv(t)
	dir := ce.cfg.Get().Voice.Claude.Dir
	os.WriteFile(claudeConfigFile(), askMCPFile(filepath.ToSlash(dir)), 0o600)
	setMCPAsk(ce, config.ClaudeMCPAskAll, "github")
	if _, err := ce.v.claudeConvNow(true); err != nil {
		t.Fatal(err)
	}
	ce.mu.Lock()
	o := ce.opts[0]
	ce.mu.Unlock()
	if !o.NoWeb || o.MCPConfig != "" || len(o.MCPServers) != 0 {
		t.Fatalf("no web: %+v", o)
	}
	if m, _ := filepath.Glob(filepath.Join(claudeDir(), "ask-*")); len(m) != 0 {
		t.Fatalf("files %q", m)
	}
	// the same conversation stays (no restart for servers it may not have)
	if conv, _ := ce.v.claudeConvNow(true); conv != ce.conv(0) {
		t.Fatal("restarted")
	}
	ce.v.claude.mu.Lock()
	ce.v.claude.chat.noWeb = true
	ce.v.claude.mu.Unlock()
	if cv := ce.chat(t); cv.Web || len(cv.MCP) != 0 {
		t.Fatalf("chat %+v", cv)
	}
}

// In WSL the servers are Claude Code's there, less those switched off for its folder; the file is given as WSL sees it.
func TestClaudeAskMCPWSL(t *testing.T) {
	ce := newChatEnv(t)
	f := useFakeWSL(t)
	winClaudeDir(t)
	setWhere(ce, config.ClaudeWhereWSL, "", "/home/me/src")
	f.file = askMCPFile("/home/me/src")
	setMCPAsk(ce, config.ClaudeMCPAskAll)
	o, _ := ce.askOpts(t, "in WSL?")
	if o.WSL == nil || !slices.Equal(o.MCPServers, []string{"github", "linear"}) {
		t.Fatalf("options %+v", o)
	}
	if names, _ := mcpFileServers(t, o.MCPConfig); !slices.Equal(names, []string{"github", "linear"}) {
		t.Fatalf("file %q", names)
	}
	a, err := claudecode.Args(o)
	if err != nil {
		t.Fatal(err)
	}
	rel := strings.ReplaceAll(o.MCPConfig[len(`C:\Orbit\claude\`):], `\`, "/")
	if !slices.Contains(a, "/mnt/c/Orbit/claude/"+rel) || !strings.HasPrefix(rel, "ask-") || !slices.Contains(a, "--strict-mcp-config") {
		t.Fatalf("args %q", a)
	}
	setMCPAsk(ce, config.ClaudeMCPAskTicked, "linear", "gitlab")
	if o, n := ce.askOpts(t, "ticked in WSL?"); n != 1 || !slices.Equal(o.MCPServers, []string{"linear"}) {
		t.Fatalf("ticked: %d %q", n, o.MCPServers)
	}
	ce.v.claudeEndPlain(nil)
	if m, _ := filepath.Glob(filepath.Join(claudeDir(), "ask-*")); len(m) != 0 {
		t.Fatalf("files left %q", m)
	}
}

// GET /api/voice says the choice; PUT takes "", ticked or all and nothing else.
func TestClaudeAskMCPAPI(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = voice.Supported(); return nil }) // as TestVoiceClaudeAPI
	if w := ce.req("GET", "/api/voice", local, testKey, ""); !strings.Contains(w.Body.String(), `"mcpAsk":""`) {
		t.Fatalf("GET %s", w.Body)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"mcpAsk":"some"}}`); w.Code != 400 ||
		!strings.Contains(w.Body.String(), `mcpAsk is \"\" (none), \"ticked\" or \"all\"`) {
		t.Fatalf("bad value: %d %s", w.Code, w.Body)
	}
	if w := ce.req("PUT", "/api/voice", tsPeer, testKey, `{"claude":{"mcpAsk":"all"}}`); w.Code != 403 {
		t.Fatalf("from another device: %d", w.Code)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"mcpAsk":"all"}}`); w.Code != 200 || ce.cfg.Get().Voice.Claude.MCPAsk != "all" {
		t.Fatalf("PUT %d %s", w.Code, w.Body)
	}
	if w := ce.req("GET", "/api/voice", local, testKey, ""); !strings.Contains(w.Body.String(), `"mcpAsk":"all"`) {
		t.Fatalf("GET %s", w.Body)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"followUp":false}}`); w.Code != 200 || ce.cfg.Get().Voice.Claude.MCPAsk != "all" {
		t.Fatal("another change dropped it")
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"mcpAsk":""}}`); w.Code != 200 || ce.cfg.Get().Voice.Claude.MCPAsk != "" {
		t.Fatalf("off: %d", w.Code)
	}
}
