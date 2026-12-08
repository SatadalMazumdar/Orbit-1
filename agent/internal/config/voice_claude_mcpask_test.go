// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "testing"

// The MCP servers outside meetings are none, the ticked ones or all; anything else (a hand-edited file) is none.
func TestVoiceClaudeMCPAsk(t *testing.T) {
	for _, a := range []string{"", ClaudeMCPAskTicked, ClaudeMCPAskAll} {
		v := Voice{Claude: VoiceClaude{MCPAsk: a}}
		if v.fix() || v.Claude.MCPAsk != a {
			t.Fatalf("%q: %q", a, v.Claude.MCPAsk)
		}
	}
	for _, a := range []string{"All", "some", " all"} {
		v := Voice{Claude: VoiceClaude{MCPAsk: a}}
		if !v.fix() || v.Claude.MCPAsk != "" {
			t.Fatalf("%q: %q", a, v.Claude.MCPAsk)
		}
	}
}
