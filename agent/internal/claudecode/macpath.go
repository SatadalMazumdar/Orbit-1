// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"path/filepath"
	"slices"
	"strings"
)

// macCandidates are where Claude Code's installers put it on a Mac, in the order looked at: the native installer
// (~/.local/bin), the older local install (~/.claude/local), Homebrew on Apple silicon and on Intel (npm's global
// folder and the cask), and npm's global folder when set to ~/.npm-global.
func macCandidates(home string) []string {
	var c []string
	if home != "" {
		c = append(c, filepath.Join(home, ".local", "bin", "claude"), filepath.Join(home, ".claude", "local", "claude"))
	}
	c = append(c, "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
	if home != "" {
		c = append(c, filepath.Join(home, ".npm-global", "bin", "claude"))
	}
	return c
}

// macPath is the PATH Claude Code runs with on a Mac: its own folder first (node sits next to an npm install), then
// what Orbit has, then Homebrew's folders when missing.
func macPath(exe, cur string) string {
	var dirs []string
	add := func(d string) {
		if d != "" && d != "." && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	if filepath.IsAbs(exe) {
		add(filepath.Dir(exe))
	}
	for _, d := range strings.Split(cur, ":") {
		add(d)
	}
	for _, d := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"} {
		add(d)
	}
	return strings.Join(dirs, ":")
}
