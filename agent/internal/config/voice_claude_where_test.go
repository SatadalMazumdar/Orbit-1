// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"strings"
	"testing"
)

func TestVoiceClaudeWhere(t *testing.T) {
	v := Voice{Claude: VoiceClaude{Where: ClaudeWhereWSL, Distro: "Ubuntu-20.04", WSLDir: "/home/me/My Projects"}}
	if v.fix() {
		t.Fatalf("good values changed: %+v", v.Claude)
	}
	for _, bad := range []VoiceClaude{
		{Where: "docker"}, {Distro: "Ubuntu 20.04"}, {Distro: "-d"}, {WSLDir: "home/me"}, {WSLDir: "/home/../etc"},
		{WSLDir: "/a\nb"}, {WSLDir: "/" + strings.Repeat("a", MaxClaudeDir)}, {WSLDir: "/home/me/"},
	} {
		v := Voice{Claude: bad}
		if !v.fix() || v.Claude.Where != "" || v.Claude.Distro != "" || v.Claude.WSLDir != "" {
			t.Errorf("%+v: kept %+v", bad, v.Claude)
		}
	}
	c := VoiceClaude{Where: ClaudeWhereWSL, MCP: []string{"a"}}.clone()
	if c.Where != ClaudeWhereWSL {
		t.Errorf("clone: %+v", c)
	}
}
