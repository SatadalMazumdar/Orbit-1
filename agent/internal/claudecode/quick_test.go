// SPDX-License-Identifier: GPL-3.0-or-later

package claudecode

import (
	"slices"
	"strings"
	"testing"
)

// A quick call (PROTOCOL 49.20): its own system prompt, no tools at all, no customisations, nothing kept, no permission
// mode that skips asking; MCP servers, folders and a past are refused.
func TestArgsQuick(t *testing.T) {
	o := Options{Exe: `C:\claude.exe`, Dir: `C:\Users\A`, Prompt: absPrompt, Model: "haiku", Quick: true}
	a, err := Args(o)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(a, " ")
	for _, want := range []string{"--system-prompt-file " + absPrompt, `--tools  --allowedTools  --strict-mcp-config`, "--safe-mode",
		"--no-session-persistence", "--permission-mode dontAsk", "--model haiku"} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q in %s", want, line)
		}
	}
	for _, bad := range []string{"append-system-prompt", "bypass", "acceptEdits", "dangerously", "Read", "Bash", "mcp__", "--add-dir", "--resume"} {
		if strings.Contains(line, bad) {
			t.Errorf("%q in %s", bad, line)
		}
	}
	if i := slices.Index(a, "--tools"); i < 0 || a[i+1] != "" {
		t.Fatalf("tools %q", a)
	}
	for _, bad := range []Options{
		{Prompt: absPrompt, Quick: true, MCPServers: []string{"github"}, MCPConfig: absPrompt},
		{Prompt: absPrompt, Quick: true, AddDirs: []string{`C:\Users\A\Notes`}},
		{Prompt: absPrompt, Quick: true, Resume: "0e3b8c6a-8f7e-4b1e-9c1e-2a7f5b6d9e01"},
	} {
		if _, err := Args(bad); err == nil {
			t.Errorf("allowed %+v", bad)
		}
	}
}
