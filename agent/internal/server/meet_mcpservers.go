// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"orbit/internal/claudecode"
	"orbit/internal/config"
)

// The user's own MCP servers in meetings (PROTOCOL 49.8). Settings lists the MCP servers Claude Code knows on this PC
// (its user servers, and its local ones for Claude's folder, from Claude Code's own file ~/.claude.json; in WSL its file
// there, voice_claude_where.go) by name only,
// each with a tick; none is ticked until the user ticks it (config voice.claude.mcp). A ticked server goes into a
// meeting's session: its definition is copied, as Claude Code has it, into the session's MCP file (only the user can
// read it; deleted when the session ends), and its tools are allowed by name (mcp__<name>). The definition may hold
// the server's secrets (keys in its environment or headers): they stay on this PC, in a file as private as Claude
// Code's own, are never logged and never shown. Servers Claude Code gets from elsewhere (claude.ai's connectors,
// plugins, a project's .mcp.json) can't be added this way.
//
//	GET /api/voice/claude/mcp   (local) → {servers: [{name, on}], allowed: [names], found}
//	PUT /api/voice/claude/mcp   (local) {allowed: [names]} → the same

// claudeConfigFile is Claude Code's own file of settings and MCP servers (a variable for tests).
var claudeConfigFile = func() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" && filepath.IsAbs(d) {
		return filepath.Join(d, ".claude.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude.json")
}

// claudeMCPFile is the MCP servers in Claude Code's file: the user's, and the local ones of each folder.
type claudeMCPFile struct {
	MCPServers map[string]json.RawMessage `json:"mcpServers"`
	Projects   map[string]struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	} `json:"projects"`
}

// claudeMCPParse is the MCP servers Claude Code's file b holds for folder dir, by name (a folder's own wins over the
// user's, as in Claude Code). Only names Orbit can allow are kept, and never Orbit's own meeting server's. same tells
// whether a folder as the file writes it is dir (Claude Code in WSL writes Linux paths: voice_claude_where.go).
func claudeMCPParse(b []byte, dir string, same func(a, b string) bool) (defs map[string]json.RawMessage, found bool) {
	var f claudeMCPFile
	if json.Unmarshal(b, &f) != nil {
		return nil, false
	}
	defs = map[string]json.RawMessage{}
	add := func(m map[string]json.RawMessage) {
		for n, d := range m {
			if config.ClaudeMCPName(n) && claudecode.ValidServer(n) && n != claudecode.MeetingServer && n != claudecode.NotesServer && len(d) > 0 && d[0] == '{' {
				defs[n] = d
			}
		}
	}
	add(f.MCPServers)
	for k, pr := range f.Projects {
		if same(k, dir) {
			add(pr.MCPServers)
		}
	}
	return defs, true
}

// sameDir reports whether a folder as Claude Code writes it (forward slashes on Windows too) is dir.
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(filepath.FromSlash(a)), filepath.Clean(filepath.FromSlash(b))
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// claudeDirNow is the folder Claude works in, where it runs (claudePlaceNow).
func (v *voiceState) claudeDirNow() string { return v.claudePlaceNow().Dir }

// claudeMCPAllowed are the allowed servers Claude Code knows for dir, sorted, and their definitions.
func (v *voiceState) claudeMCPAllowed(dir string) ([]string, map[string]json.RawMessage) {
	allowed := v.s.cfg.Get().Voice.Claude.MCP
	if len(allowed) == 0 {
		return nil, nil
	}
	defs, _ := v.claudeMCPDefsFor(dir)
	var names []string
	out := map[string]json.RawMessage{}
	for n, d := range defs {
		if slices.Contains(allowed, n) {
			names, out[n] = append(names, n), d
		}
	}
	sort.Strings(names)
	return names, out
}

type claudeMCPView struct {
	Servers []claudeMCPServer `json:"servers"` // what Claude Code knows, by name
	Allowed []string          `json:"allowed"` // the ticked ones (some may be gone from Claude Code)
	Found   bool              `json:"found"`   // Claude Code's file was read
}

type claudeMCPServer struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
}

func (s *Server) claudeMCPView() claudeMCPView {
	allowed := s.cfg.Get().Voice.Claude.MCP
	defs, found := s.voice().claudeMCPDefsFor(s.voice().claudeDirNow())
	view := claudeMCPView{Servers: []claudeMCPServer{}, Allowed: append([]string{}, allowed...), Found: found}
	for n := range defs {
		view.Servers = append(view.Servers, claudeMCPServer{Name: n, On: slices.Contains(allowed, n)})
	}
	sort.Slice(view.Servers, func(i, j int) bool { return view.Servers[i].Name < view.Servers[j].Name })
	return view
}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/voice/claude/mcp", s.localOnly(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, s.claudeMCPView())
		}))
		s.mux.Handle("PUT /api/voice/claude/mcp", s.localOnly(s.putClaudeMCP))
	})
}

func (s *Server) putClaudeMCP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Allowed *[]string `json:"allowed"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Allowed == nil {
		writeErr(w, http.StatusBadRequest, "allowed is required")
		return
	}
	var names []string
	for _, n := range *in.Allowed {
		if !config.ClaudeMCPName(n) {
			writeErr(w, http.StatusBadRequest, "that isn't an MCP server's name")
			return
		}
		if !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	if len(names) > config.MaxClaudeMCP {
		writeErr(w, http.StatusBadRequest, "too many MCP servers")
		return
	}
	if _, err := s.cfg.Update(func(c *config.Config) error { c.Voice.Claude.MCP = names; return nil }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.claudeMCPView())
}
