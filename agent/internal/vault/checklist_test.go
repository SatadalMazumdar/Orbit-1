// SPDX-License-Identifier: GPL-3.0-or-later

package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var made = time.Date(2026, 12, 12, 13, 40, 0, 0, time.UTC)

func TestChecklistContent(t *testing.T) {
	got, err := ChecklistContent(NewChecklist{Title: "Deploy", Intro: "Before Friday.\r\n", By: "Claude Code", Made: made.In(time.FixedZone("IST", 19800)), Keep: 7,
		Steps: []ChecklistStep{{Text: "Back up the\ndatabase"}, {Text: "  "}, {Text: "Run the migration", Note: "Takes 5 min.\n\n- [ ] not a step"}, {Text: "Tell the team"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := "---\ntype: checklist\nmade: 2026-12-12T13:40:00Z\nby: Claude Code\nkeep: 7\n---\nBefore Friday.\n\n" +
		"- [ ] Back up the database\n- [ ] Run the migration\n  Takes 5 min.\n  - [ ] not a step\n- [ ] Tell the team\n"
	if got != want {
		t.Errorf("content:\n%s\nwant:\n%s", got, want)
	}
	c, ok := ParseChecklist(got)
	if !ok || c.Steps != 3 || c.Done != 0 || c.Intro != "Before Friday." || c.By != "Claude Code" || c.Keep != 7 ||
		c.Items[1].Note != "Takes 5 min.\n- [ ] not a step" || c.Items[0].Line != 8 || c.Items[2].Text != "Tell the team" {
		t.Errorf("parsed back: %+v", c)
	}
	if c.Made != made.UnixMilli() || c.Expires != made.Add(7*24*time.Hour).UnixMilli() {
		t.Errorf("made %d expires %d", c.Made, c.Expires)
	}
	if _, err := ChecklistContent(NewChecklist{Title: "x", Steps: []ChecklistStep{{Text: " "}}}); err == nil {
		t.Error("no steps accepted")
	}
	many := make([]ChecklistStep, ChecklistMaxSteps+1)
	for i := range many {
		many[i].Text = "s"
	}
	if _, err := ChecklistContent(NewChecklist{Title: "x", Steps: many}); err == nil {
		t.Error("51 steps accepted")
	}
}

func TestParseChecklist(t *testing.T) {
	src := "---\r\ntype: Checklist\r\nmade: 2026-12-12T13:40:00Z\r\nby: You\r\nkeep: 0\r\nextra: [a]\r\n---\r\n# Trip\r\n\r\nPack light.\r\n" +
		"- [x] Passport\r\n    in the drawer\r\n\r\n\tand the visa\r\n- [ ] Tickets\r\nSome text between.\r\n  indented text, not a note\r\n  - [ ] a nested task is not a note\r\n* [X] Charger\r\n- [ ]\r\n"
	c, ok := ParseChecklist(src)
	if !ok {
		t.Fatal("not a checklist")
	}
	if c.Intro != "Pack light." { // the heading isn't shown: the title is
		t.Errorf("intro %q", c.Intro)
	}
	if c.Steps != 4 || c.Done != 2 || c.Keep != 0 || c.Expires != 0 || c.By != "You" {
		t.Errorf("info %+v", c.ChecklistInfo)
	}
	if c.Items[0].Note != "  in the drawer\n\nand the visa" || c.Items[1].Note != "" || !c.Items[2].Done || c.Items[3].Text != "" {
		t.Errorf("items %+v", c.Items)
	}
	lines := strings.Split(src, "\n")
	for _, it := range c.Items {
		if !stepRe.MatchString(strings.TrimRight(lines[it.Line], "\r")) {
			t.Errorf("line %d is %q", it.Line, lines[it.Line])
		}
	}
	for _, not := range []string{"- [ ] a\n", "---\ntype: note\n---\n- [ ] a\n", "---\ntags: [checklist]\n---\n"} {
		if _, ok := ParseChecklist(not); ok {
			t.Errorf("%q read as a checklist", not)
		}
	}
}

func TestChecklistExpiry(t *testing.T) {
	note := func(fm string) string { return "---\ntype: checklist\n" + fm + "---\n- [ ] a\n" }
	for _, c := range []struct {
		fm      string
		at      time.Time
		expired bool
	}{
		{"made: 2026-12-12T13:40:00Z\nkeep: 1\n", made.Add(24*time.Hour - time.Second), false},
		{"made: 2026-12-12T13:40:00Z\nkeep: 1\n", made.Add(24 * time.Hour), true},
		{"made: 2026-12-12T13:40:00Z\nkeep: 0\n", made.Add(10000 * time.Hour), false},
		{"made: 2026-12-12T13:40:00Z\n", made.Add(10000 * time.Hour), false},            // no keep: kept until deleted
		{"made: 2026-12-12T13:40:00Z\nkeep: 2.5\n", made.Add(10000 * time.Hour), false}, // not a whole number: kept
		{"made: 2026-12-12T13:40:00Z\nkeep: -3\n", made.Add(10000 * time.Hour), false},
		{"made: 2026-12-12T13:40:00Z\nkeep: \"2\"\n", made.Add(48 * time.Hour), true},    // a quoted number is a number
		{"made: 2026-12-12T13:40:00Z\nkeep: soon\n", made.Add(10000 * time.Hour), false}, // unreadable keep: kept
		{"made: yesterday\nkeep: 1\n", made.Add(10000 * time.Hour), false},               // unreadable made: kept
		{"keep: 1\n", made.Add(10000 * time.Hour), false},
		{"made: 2026-12-12\nkeep: 3\n", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), true},
	} {
		if got := ChecklistExpired(note(c.fm), c.at); got != c.expired {
			t.Errorf("%q at %v: expired %v", c.fm, c.at, got)
		}
	}
	if ChecklistExpired("---\ntype: note\nmade: 2020-01-01T00:00:00Z\nkeep: 1\n---\n", made) {
		t.Error("a note that isn't a checklist expired")
	}
}

func TestWriteAndSweepChecklists(t *testing.T) {
	v := open(t)
	c := NewChecklist{Title: "Deploy: v2?", By: "Codex", Made: made, Keep: 1, Steps: []ChecklistStep{{Text: "one"}, {Text: "two"}}}
	n1, err := v.WriteChecklist(c)
	if err != nil || n1.Path != "Checklists/Deploy v2.md" {
		t.Fatalf("first: %v %v", n1.Path, err)
	}
	n2, err := v.WriteChecklist(c)
	if err != nil || n2.Path != "Checklists/Deploy v2 2.md" {
		t.Fatalf("second: %v %v", n2.Path, err)
	}
	c.Keep = 0
	n3, _ := v.WriteChecklist(c)
	if _, err := v.Write("Plain.md", "---\nmade: 2020-01-01T00:00:00Z\nkeep: 1\n---\n- [ ] a\n", ""); err != nil {
		t.Fatal(err)
	}
	var e *Entry
	for _, x := range v.List() {
		if x.Path == n1.Path {
			e = &x
		}
	}
	if e == nil || e.Checklist == nil || e.Checklist.Steps != 2 || e.Checklist.Done != 0 || e.Checklist.By != "Codex" || e.Checklist.Keep != 1 {
		t.Fatalf("entry %+v", e)
	}
	// ticking shows in the list
	ticked := strings.Replace(n1.Content, "- [ ] one", "- [x] one", 1)
	if _, err := v.Write(n1.Path, ticked, n1.Hash); err != nil {
		t.Fatal(err)
	}
	for _, x := range v.List() {
		if x.Path == n1.Path && (x.Checklist == nil || x.Checklist.Done != 1) {
			t.Errorf("after a tick: %+v", x.Checklist)
		}
		if x.Path == "Plain.md" && x.Checklist != nil {
			t.Error("a plain note listed as a checklist")
		}
	}
	if gone := v.SweepChecklists(made.Add(time.Hour)); len(gone) != 0 {
		t.Errorf("swept too early: %v", gone)
	}
	// one of them is kept longer (as from the view's "Keep longer"): only the other goes
	if _, err := v.UpdateRow(n2.Path, map[string]any{"keep": 8}, nil, ""); err != nil {
		t.Fatal(err)
	}
	gone := v.SweepChecklists(made.Add(25 * time.Hour))
	if len(gone) != 1 || gone[0] != n1.Path {
		t.Fatalf("swept %v", gone)
	}
	if _, err := v.Read(n1.Path); !errors.Is(err, ErrNotFound) {
		t.Errorf("still there: %v", err)
	}
	for _, p := range []string{n2.Path, n3.Path, "Plain.md"} {
		if _, err := v.Read(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	n2b, _ := v.Read(n2.Path)
	if !strings.HasPrefix(n2b.Content, "---\ntype: checklist\nmade: 2026-12-12T13:40:00Z\nby: Codex\nkeep: 8\n---\n") {
		t.Errorf("keep not changed in place:\n%s", n2b.Content)
	}
}

// The cases every reader (Go, TypeScript, Kotlin) must agree on: web/ui/src/lib/shared/checklist-cases.json.
func TestChecklistSharedCases(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "web", "ui", "src", "lib", "shared", "checklist-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name, Text string
			Now        time.Time
			Expect     struct {
				Checklist bool
				By, Intro string
				Expired   bool
				Steps     []struct {
					Text string
					Done bool
					Note string
				}
			}
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) < 10 {
		t.Fatalf("%d cases", len(f.Cases))
	}
	for _, tc := range f.Cases {
		c, ok := ParseChecklist(tc.Text)
		if ok != tc.Expect.Checklist {
			t.Errorf("%s: checklist %v", tc.Name, ok)
			continue
		}
		if !ok {
			continue
		}
		if c.By != tc.Expect.By || c.Intro != tc.Expect.Intro || c.Expired(tc.Now) != tc.Expect.Expired || len(c.Items) != len(tc.Expect.Steps) {
			t.Errorf("%s: by %q intro %q expired %v steps %d", tc.Name, c.By, c.Intro, c.Expired(tc.Now), len(c.Items))
			continue
		}
		for i, s := range tc.Expect.Steps {
			if it := c.Items[i]; it.Text != s.Text || it.Done != s.Done || it.Note != s.Note {
				t.Errorf("%s: step %d %+v, want %+v", tc.Name, i, it, s)
			}
		}
		if ChecklistExpired(tc.Text, tc.Now) != tc.Expect.Expired {
			t.Errorf("%s: ChecklistExpired", tc.Name)
		}
		// the list's view (docChecklist) counts the same steps
		d := parseDoc("Checklists/x.md", tc.Text)
		if ci := docChecklist(d); ci == nil || ci.Steps != len(tc.Expect.Steps) || ci.Expired(tc.Now) != tc.Expect.Expired {
			t.Errorf("%s: list view %+v", tc.Name, ci)
		}
	}
}
