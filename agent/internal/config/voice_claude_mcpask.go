// SPDX-License-Identifier: GPL-3.0-or-later

package config

// The MCP servers "Orbit, ask Claude" may use outside meetings (PROTOCOL 49.17, VoiceClaude.MCPAsk).
const (
	ClaudeMCPAskTicked = "ticked" // the ones ticked for meetings (VoiceClaude.MCP)
	ClaudeMCPAskAll    = "all"    // every one Claude Code has where it runs
)

// ClaudeMCPAskOK reports whether a can be VoiceClaude.MCPAsk: "" (none, the default), ticked or all.
func ClaudeMCPAskOK(a string) bool {
	return a == "" || a == ClaudeMCPAskTicked || a == ClaudeMCPAskAll
}
