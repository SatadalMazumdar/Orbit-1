// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// defaultControlLayout is controllayout.ts defaultLayout() as JSON.
const defaultControlLayout = `{
  "name": "", "theme": "orbit", "colors": {}, "glow": true,
  "columns": [
    {"width": 20, "blocks": ["clock", "status", "media", "volume"]},
    {"width": 36, "blocks": ["shortcuts", "home"]},
    {"width": 21, "blocks": ["voice", "phones", "notifications"]}
  ],
  "idle": {"after": 60},
  "takeover": {"calls": true, "agents": true, "notifications": true, "seconds": 8},
  "clock": {"seconds": false, "hour12": null}
}`

func TestControlLayoutValid(t *testing.T) {
	def, err := ParseControlLayout([]byte(defaultControlLayout))
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if def.Clock.Hour12 != nil || len(def.Columns) != 3 || def.Columns[1].Width != 36 || !def.Glow {
		t.Fatalf("default: %+v", def)
	}
	cases := []struct {
		name string
		edit func(l *ControlLayout)
		want string // the error's start; "" valid
	}{
		{"default", func(*ControlLayout) {}, ""},
		{"theme", func(l *ControlLayout) { l.Theme = "paper" }, ""},
		{"colours", func(l *ControlLayout) { l.Colors = map[string]string{"accent": "#FF8A4C", "accentText": "#000000"} }, ""},
		{"long name", func(l *ControlLayout) { l.Name = strings.Repeat("é", MaxControlName) }, ""},
		{"too long name", func(l *ControlLayout) { l.Name = strings.Repeat("x", MaxControlName+1) }, "name:"},
		{"name counts UTF-16", func(l *ControlLayout) { l.Name = strings.Repeat("😀", MaxControlName/2+1) }, "name:"},
		{"name control", func(l *ControlLayout) { l.Name = "a\tb" }, "name:"},
		{"no theme", func(l *ControlLayout) { l.Theme = "" }, "theme:"},
		{"unknown theme", func(l *ControlLayout) { l.Theme = "neon" }, "theme:"},
		{"unknown colour", func(l *ControlLayout) { l.Colors = map[string]string{"border": "#000000"} }, "colors.border:"},
		{"bad colour", func(l *ControlLayout) { l.Colors = map[string]string{"bg": "red"} }, "colors.bg:"},
		{"short colour", func(l *ControlLayout) { l.Colors = map[string]string{"bg": "#fff"} }, "colors.bg:"},
		{"no columns", func(l *ControlLayout) { l.Columns = nil }, "columns:"},
		{"five columns", func(l *ControlLayout) {
			l.Columns = []ControlColumn{{1, []string{"clock"}}, {1, []string{"media"}}, {1, []string{"home"}}, {1, []string{"voice"}}, {1, []string{"phones"}}}
		}, "columns:"},
		{"four columns", func(l *ControlLayout) {
			l.Columns = []ControlColumn{{1, []string{"clock"}}, {100, []string{"media"}}, {2.5, []string{"home"}}, {1, []string{"voice"}}}
		}, ""},
		{"narrow", func(l *ControlLayout) { l.Columns[0].Width = 0.5 }, "columns[0].width:"},
		{"wide", func(l *ControlLayout) { l.Columns[2].Width = 101 }, "columns[2].width:"},
		{"empty column", func(l *ControlLayout) { l.Columns[1].Blocks = nil }, "columns[1].blocks:"},
		{"unknown block", func(l *ControlLayout) { l.Columns[1].Blocks[1] = "weather" }, "columns[1].blocks[1]:"},
		{"twice", func(l *ControlLayout) { l.Columns[2].Blocks[0] = "clock" }, `columns[2].blocks[0]: "clock" is on the screen twice`},
		{"idle never", func(l *ControlLayout) { l.Idle.After = 0 }, ""},
		{"idle day", func(l *ControlLayout) { l.Idle.After = MaxControlIdle }, ""},
		{"idle negative", func(l *ControlLayout) { l.Idle.After = -1 }, "idle.after:"},
		{"idle long", func(l *ControlLayout) { l.Idle.After = MaxControlIdle + 1 }, "idle.after:"},
		{"stay short", func(l *ControlLayout) { l.Takeover.Seconds = MinControlStay - 1 }, "takeover.seconds:"},
		{"stay long", func(l *ControlLayout) { l.Takeover.Seconds = MaxControlStay + 1 }, "takeover.seconds:"},
		{"stay edges", func(l *ControlLayout) { l.Takeover.Seconds = MaxControlStay }, ""},
	}
	for _, c := range cases {
		l := def.clone()
		c.edit(l)
		err := l.Valid()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.HasPrefix(err.Error(), c.want)):
			t.Errorf("%s: %v, want %q…", c.name, err, c.want)
		}
	}
}

func TestParseControlLayout(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"unknown keys", `{"_about":"x","theme":"ember","columns":[{"width":50,"blocks":["clock"],"note":1}],"takeover":{"seconds":3},"later":{"a":1}}`, ""},
		{"not an object", `[1]`, "layout:"},
		{"not JSON", `{`, "layout:"},
		{"null", `null`, "theme:"},
		{"wrong kind", `{"theme":"orbit","glow":"yes"}`, "glow:"},
		{"fraction of a second", `{"theme":"orbit","columns":[{"width":5,"blocks":["clock"]}],"idle":{"after":1.5},"takeover":{"seconds":8}}`, "idle.after:"},
		{"hour12 wrong", `{"theme":"orbit","clock":{"hour12":"yes"}}`, "clock.hour12:"},
	}
	for _, c := range cases {
		_, err := ParseControlLayout([]byte(c.in))
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (err == nil || !strings.HasPrefix(err.Error(), c.want)):
			t.Errorf("%s: %v, want %q…", c.name, err, c.want)
		}
	}
}

func TestControlLayoutKept(t *testing.T) {
	l, err := ParseControlLayout([]byte(defaultControlLayout))
	if err != nil {
		t.Fatal(err)
	}
	h := true
	l.Clock.Hour12, l.Colors = &h, map[string]string{"bg": "#101010"}
	s := Memory(Config{})
	if _, err := s.Update(func(c *Config) error { c.ControlScreen.Layout = l; return nil }); err != nil {
		t.Fatal(err)
	}
	// a copy shares nothing with the stored one
	got := s.Get().ControlScreen.Layout
	got.Columns[0].Blocks[0], got.Colors["bg"], *got.Clock.Hour12 = "media", "#202020", false
	again := s.Get().ControlScreen.Layout
	if again.Columns[0].Blocks[0] != "clock" || again.Colors["bg"] != "#101010" || !*again.Clock.Hour12 {
		t.Fatalf("shared: %+v", again)
	}
	// JSON keeps false and null (the dashboard would read a missing glow as true)
	l.Glow, l.Clock.Hour12 = false, nil
	b, _ := json.Marshal(l)
	if !strings.Contains(string(b), `"glow":false`) || !strings.Contains(string(b), `"hour12":null`) {
		t.Fatalf("json: %s", b)
	}
	// fix drops a layout that isn't valid, and keeps one that is
	cs := ControlScreen{Layout: l}
	if cs.fix() || cs.Layout == nil {
		t.Fatal("fix dropped a good layout")
	}
	cs.Layout = &ControlLayout{Theme: "neon"}
	if !cs.fix() || cs.Layout != nil {
		t.Fatal("fix kept a bad layout")
	}
}
