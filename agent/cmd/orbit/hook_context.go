// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// The context an agent's question carries (docs/NOTES.md 6, "context card"): the git branch of its working folder,
// read here from the folder's .git (no git program is run), and the app the agent runs in. They go only to this
// PC's Orbit (or, with --remote, the PC it was paired with), like the folder itself, and from there only to the
// user's own devices.

// gitBranchDepth: how many folders up the .git is looked for.
const gitBranchDepth = 25

// gitBranch is the branch checked out in dir's repository ("" when there's none); a detached HEAD gives its short
// commit. A worktree's .git file ("gitdir: …") is followed.
func gitBranch(dir string) string {
	if dir == "" {
		return ""
	}
	dir = filepath.Clean(dir)
	for range gitBranchDepth {
		dot := filepath.Join(dir, ".git")
		if st, err := os.Stat(dot); err == nil {
			head := filepath.Join(dot, "HEAD")
			if !st.IsDir() { // a worktree or submodule: .git names the real folder
				b, err := os.ReadFile(dot)
				if err != nil || len(b) > 4096 {
					return ""
				}
				g := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir:"))
				if g == "" {
					return ""
				}
				if !filepath.IsAbs(g) {
					g = filepath.Join(dir, g)
				}
				head = filepath.Join(g, "HEAD")
			}
			return headBranch(head)
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return ""
}

func headBranch(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 1024 {
		return ""
	}
	h := strings.TrimSpace(string(b))
	if ref, ok := strings.CutPrefix(h, "ref:"); ok {
		ref = strings.TrimSpace(ref)
		if br, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
			return cleanBranch(br)
		}
		return cleanBranch(ref)
	}
	if len(h) >= 7 && strings.Trim(h, "0123456789abcdef") == "" {
		return h[:7] // detached
	}
	return ""
}

// cleanBranch keeps a branch name to one short printable line.
func cleanBranch(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80]) + "…"
	}
	return s
}

// hookApp: the app the agent runs in, from what that app puts in its environment ("" = a terminal or unknown).
// T3 Code sets T3CODE_THREAD_ID and CLAUDE_CODE_ENTRYPOINT=t3-code for the agents it starts.
func hookApp(env func(string) string) string {
	if env("T3CODE_THREAD_ID") != "" || env("CLAUDE_CODE_ENTRYPOINT") == "t3-code" {
		return "T3 Code"
	}
	return ""
}
