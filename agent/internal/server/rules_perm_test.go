// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"testing"

	"orbit/internal/auth"
	"orbit/internal/config"
	"orbit/internal/model"
)

// A paired phone edits routines with the scenes permission, but only with triggers and actions it may use itself.
func TestRulesFromPhone(t *testing.T) {
	re := newRulesEnv(t)
	self := re.srv.cfg.ID()
	put := func(rules ...config.Rule) (int, string, []config.Rule) {
		t.Helper()
		if rules == nil {
			rules = []config.Rule{}
		}
		b, _ := json.Marshal(rulesBody{Rules: rules})
		w := re.asPhone(t, "android-1", "PUT", "/api/rules", string(b))
		var out rulesBody
		json.Unmarshal(w.Body.Bytes(), &out)
		msg := ""
		if w.Code != 200 {
			msg = errorOf(t, w)
		}
		return w.Code, msg, out.Rules
	}
	act := func(typ string, f func(*config.RuleAction)) config.Rule {
		a := config.RuleAction{Type: typ}
		if f != nil {
			f(&a)
		}
		return config.Rule{Name: typ, Enabled: true, Trigger: config.RuleTrigger{Type: "battery_below"},
			Actions: []config.RuleAction{a}}
	}
	shutdown := act("device", func(a *config.RuleAction) { a.DeviceID, a.Action = self, model.ActShutdown })

	// Alerts, media and power on this PC allowed; saved commands ask (as a phone's defaults).
	re.asPhone(t, "android-1", "GET", "/api/rules", "")
	re.setPerm("android-1", auth.PermCommands, auth.Ask)
	if code, msg, got := put(alertRule("Low", config.RuleTrigger{Type: "battery_below"}), shutdown); code != 200 || len(got) != 2 {
		t.Fatalf("allowed: %d %s %+v", code, msg, got)
	}
	cmd := act("device", func(a *config.RuleAction) { a.DeviceID, a.Action = self, model.CustomPrefix+"backup" })
	if code, msg, _ := put(cmd); code != 403 || !strings.Contains(msg, "saved commands") {
		t.Fatalf("command (ask): %d %s", code, msg)
	}

	// Without the power permission a shut-down can't be added, to this PC or to every PC.
	saved := re.srv.cfg.Get().Rules
	re.setPerm("android-1", auth.PermPower, auth.Deny)
	other := act("device", func(a *config.RuleAction) { a.DeviceID, a.Action = self, model.ActRestart })
	if code, msg, _ := put(append(saved, other)...); code != 403 || !strings.Contains(msg, "power") {
		t.Fatalf("restart without power: %d %s", code, msg)
	}
	all := act("device", func(a *config.RuleAction) { a.DeviceID, a.Action = config.AllPCs, model.ActSleep })
	if code, _, _ := put(all); code != 403 {
		t.Fatalf("sleep every PC: %d", code)
	}
	// ... but the saved one may stay, be renamed, turned off and removed.
	keep := config.CloneRules(saved)
	keep[1].Name = "Night off"
	if code, msg, _ := put(keep...); code != 200 {
		t.Fatalf("rename: %d %s", code, msg)
	}
	keep[1].Enabled = false
	if code, msg, _ := put(keep...); code != 200 {
		t.Fatalf("turn off: %d %s", code, msg)
	}
	keep[1].Enabled = true
	if code, msg, _ := put(keep...); code != 403 || !strings.Contains(msg, "power") {
		t.Fatalf("turn back on: %d %s", code, msg)
	}
	changed := config.CloneRules(keep)
	changed[1].Enabled = false
	changed[1].Actions[0].Action = model.ActRestart
	if code, _, _ := put(changed...); code != 403 {
		t.Fatalf("changed action while off: %d", code)
	}
	if code, msg, got := put(keep[0]); code != 200 || len(got) != 1 {
		t.Fatalf("remove: %d %s", code, msg)
	}

	// A scene's steps count too.
	re.srv.cfg.Update(func(c *config.Config) error {
		c.Scenes = []model.Scene{{ID: "s:night", Name: "Night", Steps: []model.SceneStep{{DeviceID: self, Action: model.ActShutdown}}}}
		return nil
	})
	if code, _, _ := put(act("scene", func(a *config.RuleAction) { a.SceneID = "s:night" })); code != 403 {
		t.Fatalf("scene with a shut-down: %d", code)
	}

	// Home triggers and actions need the home permission; "ask" isn't enough.
	re.setPerm("android-1", auth.PermHome, auth.Ask)
	motion := alertRule("Motion", config.RuleTrigger{Type: "camera_motion"})
	if code, msg, _ := put(motion); code != 403 || !strings.Contains(msg, "Home") {
		t.Fatalf("home trigger (ask): %d %s", code, msg)
	}
	arm := act("camera_arm", func(a *config.RuleAction) { on := true; a.On = &on })
	if code, _, _ := put(arm); code != 403 {
		t.Fatalf("home action (ask): %d", code)
	}
	re.setPerm("android-1", auth.PermHome, auth.Allow)
	if code, msg, _ := put(motion, arm); code != 200 {
		t.Fatalf("home allowed: %d %s", code, msg)
	}

	// Alerts need notifications; the list still validates as on the PC.
	re.setPerm("android-1", auth.PermNotify, auth.Deny)
	if code, _, _ := put(alertRule("New", config.RuleTrigger{Type: "battery_full"})); code != 403 {
		t.Fatalf("alert without notify: %d", code)
	}
	if code, msg, _ := put(config.Rule{Name: "x", Trigger: config.RuleTrigger{Type: "nope"}, Actions: arm.Actions}); code != 400 ||
		!strings.Contains(msg, "unknown trigger") {
		t.Fatalf("invalid: %d %s", code, msg)
	}

	// Without scenes nothing is saved.
	re.setPerm("android-1", auth.PermScenes, auth.Deny)
	if code, _, _ := put(); code != 403 {
		t.Fatalf("without scenes: %d", code)
	}
}
