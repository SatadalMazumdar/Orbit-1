// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"path"
	"regexp"
	"unicode/utf8"
)

// Where Claude Code runs for "Orbit, ask Claude" (PROTOCOL 49.13): on this computer, or inside WSL on Windows.

// ClaudeWhereWSL is VoiceClaude.Where for Claude Code inside WSL.
const ClaudeWhereWSL = "wsl"

var claudeDistroRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ClaudeDistro reports whether n can be a WSL distribution's name (VoiceClaude.Distro).
func ClaudeDistro(n string) bool { return claudeDistroRe.MatchString(n) }

// ClaudeWSLDir reports whether d can be VoiceClaude.WSLDir: an absolute, clean Linux path of at most MaxClaudeDir
// bytes, valid UTF-8, without control characters.
func ClaudeWSLDir(d string) bool {
	if d == "" || d[0] != '/' || len(d) > MaxClaudeDir || !utf8.ValidString(d) || path.Clean(d) != d {
		return false
	}
	for _, r := range d {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// fixWhere drops a bad place (a hand-edited file): this computer, WSL's default distribution, the home folder.
func (c *VoiceClaude) fixWhere() (changed bool) {
	if c.Where != "" && c.Where != ClaudeWhereWSL {
		c.Where, changed = "", true
	}
	if c.Distro != "" && !ClaudeDistro(c.Distro) {
		c.Distro, changed = "", true
	}
	if c.WSLDir != "" && !ClaudeWSLDir(c.WSLDir) {
		c.WSLDir, changed = "", true
	}
	return changed
}
