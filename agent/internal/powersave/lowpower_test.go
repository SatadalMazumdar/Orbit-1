// SPDX-License-Identifier: GPL-3.0-or-later

package powersave

import (
	"slices"
	"strings"
	"testing"
)

const pmsetLaptop = `Battery Power:
 lidwake              1
 lowpowermode         0
 standby              1
 powernap             0
AC Power:
 lidwake              1
 lowpowermode         1
 powernap             1
`

const pmsetHighPower = `Battery Power:
 powermode            0
AC Power:
 powermode            2
 sleep                1
`

const pmsetOld = `AC Power:
 sleep                1
 displaysleep         10
`

func TestParseLowPower(t *testing.T) {
	lp, err := ParseLowPower(pmsetLaptop)
	if err != nil || lp.Key != "lowpowermode" || lp.Vals["b"] != 0 || lp.Vals["c"] != 1 || len(lp.Vals) != 2 {
		t.Fatalf("laptop: %+v, %v", lp, err)
	}
	if lp.Encode() != "lowpowermode b=0 c=1" || lp.On() {
		t.Errorf("encode %q on %v", lp.Encode(), lp.On())
	}
	lp, err = ParseLowPower(pmsetHighPower)
	if err != nil || lp.Key != "powermode" || lp.Vals["c"] != 2 {
		t.Fatalf("high power: %+v, %v", lp, err)
	}
	if _, err := ParseLowPower(pmsetOld); err == nil {
		t.Error("a Mac without Low Power Mode has it")
	}
	desk, err := ParseLowPower("AC Power:\n lowpowermode         1\n")
	if err != nil || !desk.On() || desk.Encode() != "lowpowermode c=1" {
		t.Errorf("desktop: %+v, %v", desk, err)
	}
	both, err := ParseLowPower("AC Power:\n powermode 2\n lowpowermode 0\n")
	if err != nil || both.Key != "lowpowermode" || both.Vals["c"] != 0 {
		t.Errorf("both keys: %+v, %v", both, err)
	}
}

func TestDecodeLowPower(t *testing.T) {
	for _, s := range []string{"lowpowermode b=0 c=1", "powermode c=2", "lowpowermode u=1 b=1"} {
		lp, err := DecodeLowPower(s)
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		for _, c := range lp.Commands() {
			if !ValidCommand(c) {
				t.Errorf("%q: invalid command %v", s, c)
			}
		}
	}
	lp, _ := DecodeLowPower("lowpowermode b=0 c=1")
	if got := lp.Commands(); !slices.Equal(got[0], []string{"-b", "lowpowermode", "0"}) || !slices.Equal(got[1], []string{"-c", "lowpowermode", "1"}) {
		t.Errorf("commands %v", got)
	}
	for _, s := range []string{"", "lowpowermode", "sleep b=0", "lowpowermode x=1", "lowpowermode b=3", "lowpowermode b=01",
		"lowpowermode b=0 b=1", "lowpowermode b=0;reboot", "a1841308-3541-4fab-bc81-f71556f20b4a"} {
		if _, err := DecodeLowPower(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestValidCommand(t *testing.T) {
	for _, c := range [][]string{{"-a", "lowpowermode", "1"}, {"-c", "powermode", "2"}, {"-u", "lowpowermode", "0"}} {
		if !ValidCommand(c) {
			t.Errorf("%v refused", c)
		}
	}
	for _, c := range [][]string{{"-a", "sleep", "1"}, {"-a", "lowpowermode", "3"}, {"-x", "lowpowermode", "1"},
		{"-a", "lowpowermode"}, {"-a", "lowpowermode", "1", "-a"}, {"-a", "lowpowermode", "1; reboot"}} {
		if ValidCommand(c) {
			t.Errorf("%v allowed", c)
		}
	}
}

func TestSudoersRuleAndShell(t *testing.T) {
	if SudoersRule("bad name") != "" || SudoersRule("a'b") != "" || SudoersRule("") != "" {
		t.Error("an unsafe user name gets a rule")
	}
	rule := SudoersRule("ansh")
	if !strings.Contains(rule, "\nansh ALL=(root) NOPASSWD: /usr/bin/pmset -a lowpowermode 0, ") ||
		strings.Contains(rule, "ALL=(ALL)") || strings.Count(rule, PmsetPath) != 4*2*3 {
		t.Errorf("rule %q", rule)
	}
	sh, err := AdminShell(rule, OnCommands("lowpowermode"))
	if err != nil || !strings.Contains(sh, "visudo -cf") || !strings.HasSuffix(sh, "/usr/bin/pmset -a lowpowermode 1") {
		t.Errorf("shell %q, %v", sh, err)
	}
	if strings.Count(sh, "'") != 4 { // the format and the rule are the only quoted texts and carry no quote
		t.Errorf("quoting %q", sh)
	}
	sh, err = AdminShell("", [][]string{{"-b", "lowpowermode", "0"}, {"-c", "lowpowermode", "1"}})
	if err != nil || sh != "/usr/bin/pmset -b lowpowermode 0 && /usr/bin/pmset -c lowpowermode 1" {
		t.Errorf("no rule: %q, %v", sh, err)
	}
	if _, err := AdminShell("", [][]string{{"-a", "lowpowermode", "1; rm -rf /"}}); err == nil {
		t.Error("an invalid command was let through")
	}
	if _, err := AdminShell(rule, nil); err == nil {
		t.Error("nothing to do was accepted")
	}
	if got := shellQuote("a'b"); got != `'a'\''b'` {
		t.Errorf("quote %s", got)
	}
}
