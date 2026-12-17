// SPDX-License-Identifier: GPL-3.0-or-later

package intent

import (
	"fmt"
	"slices"
	"testing"
)

func TestCodingSentences(t *testing.T) {
	on := Ctx{Devices: []Device{{ID: "desk", Name: "Desk", Kind: "pc", Self: true, Actions: append(slices.Clone(pcActs), "coding_on", "coding_off")},
		{ID: "lap", Name: "Laptop", Kind: "laptop", Actions: pcActs}}}
	cases := []struct{ in, want string }{
		{"coding mode on", "coding_on|0|"},
		{"Coding mode", "coding_on|0|"},
		{"turn on coding mode", "coding_on|0|"},
		{"turn coding mode on", "coding_on|0|"},
		{"coding on", "coding_on|0|"},
		{"coding 2h", "coding_on|120|"},
		{"coding for 2 hours", "coding_on|120|"},
		{"coding mode for 30 minutes", "coding_on|30|"},
		{"coding until 9", "coding_on|0|09:00"},
		{"coding until 09:00", "coding_on|0|09:00"},
		{"coding mode until 9 pm", "coding_on|0|21:00"},
		{"coding until 9:30am", "coding_on|0|09:30"},
		{"coding mode off", "coding_off|0|"},
		{"coding off", "coding_off|0|"},
		{"stop coding mode", "coding_off|0|"},
		{"turn off coding mode", "coding_off|0|"},
		// not commands
		{"coding for 2 days", "-"},
		{"coding until 25", "-"},
		{"coding until 13 pm", "-"},
		{"coding mode now please and lock", "-"},
	}
	for _, c := range cases {
		got := "-"
		if cmd := Parse(c.in, on); cmd != nil {
			if cmd.Kind != KindAction || cmd.Device != "desk" {
				t.Errorf("%q: %+v", c.in, cmd)
				continue
			}
			got = fmt.Sprintf("%s|%d|%s", cmd.Action, cmd.Minutes, cmd.Until)
		}
		if got != c.want {
			t.Errorf("%q = %s, want %s", c.in, got, c.want)
		}
	}
	// a PC without Coding mode (the feature is off): no command, and "turn off coding mode" is never a shutdown
	for _, in := range []string{"coding mode on", "turn off coding mode", "coding 2h"} {
		if cmd := Parse(in, home); cmd != nil {
			t.Errorf("%q without coding: %+v", in, cmd)
		}
	}
	if cmd := Parse("coding 2h", on); cmd.Text != "Coding mode for 2 h" {
		t.Errorf("text %q", cmd.Text)
	}
}

// Orbit power saver (PROTOCOL 18): "eco" and "save power" moved here from Coding mode; an older PC's power_saver_on
// is the same switch.
func TestSaverSentences(t *testing.T) {
	desk := Device{ID: "desk", Name: "Desk", Kind: "pc", Self: true, Actions: append(slices.Clone(pcActs), "coding_on", "coding_off",
		"orbit_saver_on", "orbit_saver_off", "power_saver_on", "power_saver_off")}
	on := Ctx{Devices: []Device{desk}}
	cases := []struct{ in, want string }{
		{"power saver on", "orbit_saver_on"},
		{"orbit power saver", "orbit_saver_on"},
		{"turn on orbit power saver", "orbit_saver_on"},
		{"eco", "orbit_saver_on"},
		{"eco mode", "orbit_saver_on"},
		{"save power", "orbit_saver_on"},
		{"please save power", "orbit_saver_on"},
		{"battery saver on", "orbit_saver_on"},
		{"power saver off", "orbit_saver_off"},
		{"turn off eco mode", "orbit_saver_off"},
		{"stop power saver", "orbit_saver_off"},
		{"coding mode on", "coding_on"},
	}
	for _, c := range cases {
		got := "-"
		if cmd := Parse(c.in, on); cmd != nil && cmd.Device == "desk" {
			got = cmd.Action
		}
		if got != c.want {
			t.Errorf("%q = %s, want %s", c.in, got, c.want)
		}
	}
	old := desk
	old.Actions = append(slices.Clone(pcActs), "power_saver_on", "power_saver_off")
	if cmd := Parse("eco", Ctx{Devices: []Device{old}}); cmd == nil || cmd.Action != "power_saver_on" {
		t.Errorf("an older PC: %+v", cmd)
	}
	if cmd := Parse("eco", home); cmd != nil && cmd.Action != "" && cmd.Action != "power_saver_on" {
		t.Errorf("without the switch: %+v", cmd)
	}
}
