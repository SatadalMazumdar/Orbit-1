// SPDX-License-Identifier: GPL-3.0-or-later

package codingmode

import (
	"slices"
	"testing"
	"time"
)

func TestParsePS(t *testing.T) {
	out := `    1     0     0   1:23.45 /sbin/launchd
  512     1   501   0:00.12 /Applications/Google Chrome.app/Contents/MacOS/Google Chrome
  513   512   501 125:01.50 /Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Framework.framework/Versions/1/Helpers/Google Chrome Helper (Renderer).app/Contents/MacOS/Google Chrome Helper (Renderer)
  600   599   501   0:00.01 -zsh
  700     1   502 1:02:03.00 /usr/local/bin/node
garbage line
  800     1   501   0:00.00 (Slack)
`
	got := ParsePS(out)
	if len(got) != 6 {
		t.Fatalf("parsed %d lines: %+v", len(got), got)
	}
	if got[1].PID != 512 || got[1].PPID != 1 || got[1].UID != 501 || ProgramName(got[1].Comm) != "Google Chrome" {
		t.Errorf("chrome %+v", got[1])
	}
	if got[2].CPU != 125*time.Minute+1500*time.Millisecond || ProgramName(got[2].Comm) != "Google Chrome Helper (Renderer)" {
		t.Errorf("helper %+v %q", got[2], ProgramName(got[2].Comm))
	}
	if ProgramName(got[3].Comm) != "zsh" || got[4].CPU != time.Hour+2*time.Minute+3*time.Second || ProgramName(got[5].Comm) != "Slack" {
		t.Errorf("zsh/node/slack %+v", got[3:])
	}
	if !SystemPath(got[0].Comm) || SystemPath(got[1].Comm) || SystemPath("/usr/local/bin/node") {
		t.Error("system paths")
	}
	if AppBundle(got[2].Comm) != "/Applications/Google Chrome.app" || AppBundle("/usr/local/bin/node") != "" ||
		AppBundle("/Applications/Slack.app/Contents/MacOS/Slack --flag") != "/Applications/Slack.app" {
		t.Error("app bundle")
	}
}

func TestParseCPUTime(t *testing.T) {
	for s, want := range map[string]time.Duration{"0:00.00": 0, "0:01.23": 1230 * time.Millisecond, "61:00.00": 61 * time.Minute,
		"1:00:00": time.Hour, "2-01:00:00": 49 * time.Hour} {
		if got, err := ParseCPUTime(s); err != nil || got != want {
			t.Errorf("%s: %v %v", s, got, err)
		}
	}
	for _, s := range []string{"", "12", "a:b", "1:2:3:4", "-1:00", "0:99"} {
		if _, err := ParseCPUTime(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestParseLsof(t *testing.T) {
	if ParseLsofCwd("p123\nfcwd\nn/Users/me/src\n") != "/Users/me/src" || ParseLsofCwd("p1\n") != "" {
		t.Error("lsof cwd")
	}
	if ParseLsappPID(`"pid"=4321`+"\n") != 4321 || ParseLsappPID("") != 0 || ParseLsappPID(`"pid"=[ NULL ]`) != 0 {
		t.Error("lsappinfo pid")
	}
}

// The Mac's default names validate cleanly (no duplicates, nothing dropped) and put the right apps on each side.
func TestMacDefaults(t *testing.T) {
	defer func(a, p []string) { platformApps, platformProtect = a, p }(platformApps, platformProtect)
	platformApps, platformProtect = MacApps, MacProtect
	d := Defaults()
	got, problems := Validate(d)
	if len(problems) > 0 || !slices.Equal(got.Profile.EfficiencyMode.Apps, d.Profile.EfficiencyMode.Apps) ||
		!slices.Equal(got.Profile.EfficiencyMode.Protect, d.Profile.EfficiencyMode.Protect) {
		t.Fatalf("problems %v\napps %v\nprotect %v", problems, got.Profile.EfficiencyMode.Apps, got.Profile.EfficiencyMode.Protect)
	}
	ef := d.Profile.EfficiencyMode
	for _, n := range []string{"Google Chrome", "Google Chrome Helper (Renderer)", "Slack", "Slack Helper (GPU)", "Spotify", "firefox", "Dropbox"} {
		if !MatchAny(ef.Apps, n) || MatchAny(ef.Protect, n) {
			t.Errorf("%s isn't slowed down", n)
		}
	}
	for _, n := range []string{"Terminal", "iTerm2", "zsh", "node", "claude", "Code Helper (Renderer)", "Cursor", "Orbit", "docker"} {
		if !MatchAny(ef.Protect, n) {
			t.Errorf("%s isn't protected", n)
		}
	}
	if c := Defaults(); c.Profile.EfficiencyMode.Apps[0] != "chrome.exe" {
		t.Error("the Windows names don't come first")
	}
}
