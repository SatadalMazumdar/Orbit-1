// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"slices"
	"testing"
)

func TestMacCandidates(t *testing.T) {
	got := macCandidates("/Users/me")
	want := []string{"/Users/me/.local/bin/claude", "/Users/me/.claude/local/claude", "/opt/homebrew/bin/claude",
		"/usr/local/bin/claude", "/Users/me/.npm-global/bin/claude"}
	if !slices.Equal(got, want) {
		t.Fatalf("macCandidates = %q", got)
	}
	if got := macCandidates(""); !slices.Equal(got, []string{"/opt/homebrew/bin/claude", "/usr/local/bin/claude"}) {
		t.Fatalf("no home: %q", got)
	}
}

func TestMacPath(t *testing.T) {
	// an app opened from the Finder: only the system's folders
	if got := macPath("/Users/me/.nvm/versions/node/v22.1.0/bin/claude", "/usr/bin:/bin:/usr/sbin:/sbin"); got !=
		"/Users/me/.nvm/versions/node/v22.1.0/bin:/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin" {
		t.Fatalf("macPath = %q", got)
	}
	// nothing twice, no empty or relative entries
	if got := macPath("/opt/homebrew/bin/claude", "/opt/homebrew/bin::.:/usr/bin"); got !=
		"/opt/homebrew/bin:/usr/bin:/usr/local/bin:/bin" {
		t.Fatalf("macPath = %q", got)
	}
}
