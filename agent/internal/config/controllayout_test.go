// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ownerLayoutV1 is a layout as the first control screen stored it (version 1: no version, the first columns).
const ownerLayoutV1 = `{"name":"","theme":"aurora","colors":{},"glow":true,"columns":[{"width":20,"blocks":["clock","status","media","volume"]},{"width":36,"blocks":["shortcuts","home"]},{"width":21,"blocks":["voice","phones","notifications"]}],"idle":{"after":60},"takeover":{"calls":true,"agents":true,"notifications":true,"seconds":8},"clock":{"seconds":false,"hour12":null}}`

func TestControlLayoutValid(t *testing.T) {
	def, err := ParseControlLayout([]byte(`{}`))
	if err != nil {
		t.Fatalf("default: %v", err)
	}
	if def.Version != 2 || def.Clock.Hour12 != nil || len(def.Columns) != 3 || def.Columns[0].Width != 46 || def.Columns[0].Blocks[0] != "agents" || !def.Glow || def.Alerts.Sound.Volume != 40 {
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
		{"twice", func(l *ControlLayout) { l.Columns[2].Blocks[0] = "agents" }, `columns[2].blocks[0]: "agents" is on the screen twice`},
		{"clock as a block", func(l *ControlLayout) { l.Columns[2].Blocks[0] = "clock" }, ""},
		{"density", func(l *ControlLayout) { l.Density = "roomy" }, ""},
		{"no density", func(l *ControlLayout) { l.Density = "" }, "density: one of compact, comfortable, roomy"},
		{"portrait", func(l *ControlLayout) { l.Portrait = []string{"clock", "agents", "media"} }, ""},
		{"portrait unknown", func(l *ControlLayout) { l.Portrait = []string{"clock", "weather"} }, "portrait[1]: one of agents,"},
		{"portrait twice", func(l *ControlLayout) { l.Portrait = []string{"media", "media"} }, `portrait[1]: "media" is on the screen twice`},
		{"clock style", func(l *ControlLayout) { l.Clock.Style = "flip" }, ""},
		{"clock style unknown", func(l *ControlLayout) { l.Clock.Style = "analog" }, "clock.style:"},
		{"edge size", func(l *ControlLayout) { l.Alerts.Edge.Size = "huge" }, "alerts.edge.size:"},
		{"sound set", func(l *ControlLayout) { l.Alerts.Sound.Set = "bell" }, "alerts.sound.set:"},
		{"silent", func(l *ControlLayout) { l.Alerts.Sound.Volume = 0 }, ""},
		{"too loud", func(l *ControlLayout) { l.Alerts.Sound.Volume = 101 }, "alerts.sound.volume:"},
		{"film", func(l *ControlLayout) { l.Alerts.Film = "on" }, ""},
		{"film unknown", func(l *ControlLayout) { l.Alerts.Film = "maybe" }, "alerts.film:"},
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
		{"null", `null`, "layout:"},
		{"version text", `{"version":"2"}`, "version:"},
		{"version fraction", `{"version":1.5}`, "version:"},
		{"newer version", `{"version":9,"density":"roomy"}`, ""},
		{"volume fraction", `{"alerts":{"sound":{"volume":1.5}}}`, "alerts.sound.volume:"},
		{"portrait text", `{"portrait":"agents"}`, "portrait:"},
		{"block of the wrong kind", `{"version":2,"columns":[{"width":50,"blocks":["clock",2]}]}`, "columns[0].blocks[1]:"},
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
	l, err := ParseControlLayout([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	l.Portrait = []string{"clock"}
	h := true
	l.Clock.Hour12, l.Colors = &h, map[string]string{"bg": "#101010"}
	s := Memory(Config{})
	if _, err := s.Update(func(c *Config) error { c.ControlScreen.Layout = l; return nil }); err != nil {
		t.Fatal(err)
	}
	// a copy shares nothing with the stored one
	got := s.Get().ControlScreen.Layout
	got.Columns[0].Blocks[0], got.Colors["bg"], *got.Clock.Hour12, got.Portrait[0] = "media", "#202020", false, "home"
	again := s.Get().ControlScreen.Layout
	if again.Columns[0].Blocks[0] != "agents" || again.Colors["bg"] != "#101010" || !*again.Clock.Hour12 || again.Portrait[0] != "clock" {
		t.Fatalf("shared: %+v", again)
	}
	// JSON keeps false, null, the version and empty lists (the dashboard would read a missing glow as true)
	l.Glow, l.Clock.Hour12, l.Portrait, l.Colors, l.Version = false, nil, nil, nil, 0
	b, _ := json.Marshal(l)
	for _, want := range []string{`"version":2`, `"glow":false`, `"hour12":null`, `"portrait":[]`, `"colors":{}`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("json has no %s: %s", want, b)
		}
	}
	if b2, _ := json.Marshal(*l); string(b2) != string(b) {
		t.Fatalf("value and pointer write differently: %s, %s", b2, b)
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

// A layout stored by the first control screen loads as today's: version 2, its theme kept, today's columns. One
// that can't be read is dropped without stopping the load.
func TestControlLayoutConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	write := func(layout string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(`{"controlScreen":{"enabled":true,"monitor":"DISPLAY2","layout":`+layout+`}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(ownerLayoutV1)
	s, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	l := s.Get().ControlScreen.Layout
	if l == nil {
		t.Fatal("layout dropped")
	}
	want := DefaultControlLayout()
	if l.Version != 2 || l.Theme != "aurora" || !reflect.DeepEqual(l.Columns, want.Columns) || l.Alerts != want.Alerts || l.Density != "comfortable" {
		t.Fatalf("loaded as %+v", l)
	}
	c, err := Read(path)
	if err != nil || c.ControlScreen.Layout == nil || c.ControlScreen.Layout.Theme != "aurora" || c.ControlScreen.Layout.Columns[0].Width != 46 {
		t.Fatalf("read: %v %+v", err, c.ControlScreen.Layout)
	}
	// written back and read again: the same
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ParseControlLayout(b)
	if err != nil || !reflect.DeepEqual(again, l) {
		t.Fatalf("round trip: %v\n%+v\n%+v", err, again, l)
	}

	for _, bad := range []string{`{"alerts":{"sound":{"volume":"loud"}}}`, `{"theme":"neon"}`, `[1]`, `{"version":0}`} {
		write(bad)
		s, _, err := Load(path)
		if err != nil {
			t.Fatalf("%s: load failed: %v", bad, err)
		}
		if cs := s.Get().ControlScreen; cs.Layout != nil || !cs.Enabled {
			t.Fatalf("%s: %+v", bad, cs)
		}
	}
}
