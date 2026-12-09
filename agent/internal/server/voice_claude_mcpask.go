// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/config"
)

// MCP servers outside meetings (PROTOCOL 49.17). The plain conversation ("Orbit, ask Claude", the chat) gets none by
// default. With config voice.claude.mcpAsk "ticked" it gets the servers ticked for meetings (voice.claude.mcp), with
// "all" every server Claude Code has where it runs (the list Settings shows: claudeMCPDefsFor), less the ones switched
// off for its folder in Claude Code's own settings. As in a meeting's session, their definitions are copied into an
// MCP file only the user can read, in a folder of its own under <data>/claude/ (deleted when the process ends, and
// what a crash left at the next start), still with --strict-mcp-config, and each server is allowed by name. A
// conversation without the web (one that had other people's words) never gets them. The definitions may hold keys:
// never logged, never shown; the chat shows only the names.

// claudeAskFor is how long the servers worked out for the plain conversation are kept (Claude Code's file is read
// again after that: in WSL through wsl.exe).
var claudeAskFor = 15 * time.Second

// claudeAskState is the plain conversation's MCP servers (claudeState.ask; under its mu).
type claudeAskState struct {
	run claudeAskFile // what the running conversation started with

	at     time.Time // the servers worked out last (claudeAskServers), for what
	forKey string
	names  []string
	defs   map[string]json.RawMessage

	notes map[string]bool // the notes tools' tokens of the conversations alive (voice_claude_notes.go)
}

// claudeAskFile is a plain conversation's MCP file.
type claudeAskFile struct {
	cwd   string   // the conversation's working folder
	dir   string   // its folder ("" = none: no servers)
	key   string   // the user's servers in the file, hashed ("" = none)
	names []string // the user's servers allowed, sorted
	// notesTok: the file also has Orbit's notes server, with this token (voice_claude_notes.go; "" = not)
	notesTok string
}

// askConv is a plain conversation with an MCP file: the file (and its notes token) goes when it ends.
type askConv struct {
	claudeConv
	end func()
}

func (a *askConv) Close() {
	a.claudeConv.Close()
	a.end()
}

// claudeAskDrop removes f's folder and its notes token (its conversation ended, or didn't start).
func (v *voiceState) claudeAskDrop(f claudeAskFile) {
	if f.dir != "" {
		os.RemoveAll(f.dir)
	}
	if f.notesTok != "" {
		v.notesTokenDrop(f.notesTok)
	}
}

// claudeAskServers are the MCP servers the plain conversation may use in folder dir now, sorted, and their
// definitions (none when voice.claude.mcpAsk is ""). Kept claudeAskFor.
func (v *voiceState) claudeAskServers(dir string) ([]string, map[string]json.RawMessage) {
	cl := v.s.cfg.Get().Voice.Claude
	if cl.MCPAsk == "" {
		return nil, nil
	}
	want := strings.Join([]string{cl.MCPAsk, strings.Join(cl.MCP, ","), cl.Where, cl.Distro, dir}, "\x00")
	c := &v.claude
	c.mu.Lock()
	if a := &c.ask; a.forKey == want && time.Since(a.at) < claudeAskFor {
		names, defs := a.names, a.defs
		c.mu.Unlock()
		return names, defs
	}
	c.mu.Unlock()
	var names []string
	defs := map[string]json.RawMessage{}
	if b, same, ok := v.claudeMCPFileFor(); ok {
		all, _ := claudeMCPParse(b, dir, same)
		off := claudeMCPOff(b, dir, same)
		for n, d := range all {
			if !slices.Contains(off, n) && (cl.MCPAsk == config.ClaudeMCPAskAll || slices.Contains(cl.MCP, n)) {
				names, defs[n] = append(names, n), d
			}
		}
	}
	sort.Strings(names)
	c.mu.Lock()
	c.ask.at, c.ask.forKey, c.ask.names, c.ask.defs = time.Now(), want, names, defs
	c.mu.Unlock()
	return names, defs
}

// claudeMCPOff are the servers switched off for folder dir in Claude Code's file b (its /mcp list: the folder's
// disabledMcpServers).
func claudeMCPOff(b []byte, dir string, same func(a, b string) bool) []string {
	var f struct {
		Projects map[string]struct {
			Off []string `json:"disabledMcpServers"`
		} `json:"projects"`
	}
	if json.Unmarshal(b, &f) != nil {
		return nil
	}
	var off []string
	for k, p := range f.Projects {
		if same(k, dir) {
			off = append(off, p.Off...)
		}
	}
	return off
}

// claudeAskMCP is the MCP file of the plain conversation in folder dir as it would start now: its content, its key
// and the servers it allows (no servers: no file, key "").
func claudeAskMCP(names []string, defs map[string]json.RawMessage) (file []byte, key string, err error) {
	if len(names) == 0 {
		return nil, "", nil
	}
	if file, err = json.MarshalIndent(map[string]any{"mcpServers": defs}, "", "  "); err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(file)
	return file, hex.EncodeToString(h[:]), nil
}

// claudeAskKey is the key of the MCP file the plain conversation would start with in folder dir now: when it isn't
// the running one's, the conversation restarts with the new servers (claudeConvNow).
func (v *voiceState) claudeAskKey(dir string) string {
	_, key, _ := claudeAskMCP(v.claudeAskServers(dir))
	return key
}

// claudeAskWrite gives o (a plain conversation, about to start; noWeb: without the web) its MCP servers: their file,
// in a folder of its own, and their names: the user's own (never without the web), and Orbit's notes server when
// Claude Code can't reach the vault's folder (claudeAskNotes). Folders a crash left go first. The caller drops the
// file (claudeAskDrop) if the start fails.
func (v *voiceState) claudeAskWrite(o *claudecode.Options, noWeb bool) (claudeAskFile, error) {
	c := &v.claude
	c.mu.Lock()
	live := c.ask.run.dir
	c.mu.Unlock()
	if old, _ := filepath.Glob(filepath.Join(claudeDir(), "ask-*")); len(old) > 0 {
		for _, d := range old {
			if d != live {
				os.RemoveAll(d)
			}
		}
	}
	var names []string
	var defs map[string]json.RawMessage
	if !noWeb && v.s.cfg.Get().Voice.Claude.MCPAsk != "" {
		names, defs = v.claudeAskServers(o.Dir)
	}
	_, key, err := claudeAskMCP(names, defs)
	if err != nil {
		return claudeAskFile{}, err
	}
	if key == "" && v.notesWayOf(*o) != notesTools {
		return claudeAskFile{}, nil
	}
	id, err := meetToken()
	if err != nil {
		return claudeAskFile{}, err
	}
	f := claudeAskFile{dir: filepath.Join(claudeDir(), "ask-"+id[:12]), key: key, names: names}
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return claudeAskFile{}, err
	}
	fail := func(err error) (claudeAskFile, error) {
		v.claudeAskDrop(f)
		return claudeAskFile{}, err
	}
	servers := map[string]any{}
	for n, d := range defs {
		servers[n] = d
	}
	allowed := slices.Clone(names)
	notes, err := v.claudeAskNotes(o, &f, servers)
	if err != nil {
		return fail(err)
	}
	if notes {
		allowed = append(allowed, claudecode.NotesServer)
	}
	if len(allowed) == 0 { // the notes tools can't run there, and no server of the user's
		return fail(nil)
	}
	file, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
	if err != nil {
		return fail(err)
	}
	o.MCPConfig = filepath.Join(f.dir, "mcp.json")
	if err := os.WriteFile(o.MCPConfig, file, 0o600); err != nil {
		return fail(err)
	}
	o.MCPServers = allowed
	return f, nil
}
