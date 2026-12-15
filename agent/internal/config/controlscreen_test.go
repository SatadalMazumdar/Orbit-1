// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"strings"
	"testing"
)

func TestControlScreenFix(t *testing.T) {
	cases := []struct {
		name    string
		in, out ControlScreen
		changed bool
	}{
		{"zero", ControlScreen{}, ControlScreen{}, false},
		{"good", ControlScreen{Enabled: true, Monitor: `\\.\DISPLAY2`, Label: "1024 × 600"}, ControlScreen{Enabled: true, Monitor: `\\.\DISPLAY2`, Label: "1024 × 600"}, false},
		{"no display", ControlScreen{Enabled: true}, ControlScreen{}, true},
		{"long name", ControlScreen{Enabled: true, Monitor: strings.Repeat("x", MaxControlMonitor+1), Label: "a"}, ControlScreen{}, true},
		{"control char", ControlScreen{Monitor: "a\nb"}, ControlScreen{}, true},
		{"bad label", ControlScreen{Monitor: "m", Label: "a\x00"}, ControlScreen{Monitor: "m"}, true},
	}
	for _, c := range cases {
		got := c.in
		if ch := got.fix(); ch != c.changed || got != c.out {
			t.Errorf("%s: fix() = %v, %+v; want %v, %+v", c.name, ch, got, c.changed, c.out)
		}
	}
}

func TestControlScreenSurvivesUpdate(t *testing.T) {
	s := Memory(Config{})
	c, err := s.Update(func(c *Config) error {
		c.ControlScreen = ControlScreen{Enabled: true, Monitor: `\\.\DISPLAY3`, Label: "800 × 480"}
		return nil
	})
	if err != nil || c.ControlScreen.Monitor != `\\.\DISPLAY3` || !c.ControlScreen.Enabled {
		t.Fatalf("Update: %v, %+v", err, c.ControlScreen)
	}
	if got := s.Get().ControlScreen; got.Label != "800 × 480" {
		t.Fatalf("Get: %+v", got)
	}
}
