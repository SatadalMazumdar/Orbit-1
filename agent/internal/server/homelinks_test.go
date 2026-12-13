// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"testing"

	"orbit/internal/config"
	"orbit/internal/home/ha"
	"orbit/internal/home/ha/hatest"
)

// Home Assistant is set up on this PC only; its devices are then used by phones with the home permission, and its
// token never leaves the PC.
func TestHomeAssistantRoutes(t *testing.T) {
	e := newHomeTestSrv(t)
	homeFeatureOn(t, e)
	f := hatest.NewFake([]ha.Entity{
		{EntityID: "light.porch", State: "off", Attributes: map[string]any{"friendly_name": "Porch"}},
		{EntityID: "binary_sensor.gate", State: "off", Attributes: map[string]any{"friendly_name": "Gate", "device_class": "door"}},
	})
	defer f.Srv.Close()
	body := func(url, tok string) string {
		b, _ := json.Marshal(map[string]string{"url": url, "token": tok})
		return string(b)
	}
	if w := e.asPhone(t, "android-1", "PUT", "/api/home/ha", body(f.Srv.URL, hatest.Token)); w.Code != 403 {
		t.Fatalf("phone sets up HA: %d", w.Code)
	}
	if w := e.req("PUT", "/api/home/ha", local, testKey, body("http://example.com", hatest.Token)); w.Code != 400 {
		t.Fatalf("plain http outside: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/home/ha", local, testKey, body(f.Srv.URL, "nope")); w.Code != 502 || !strings.Contains(errorOf(t, w), "token") {
		t.Fatalf("bad token: %d %s", w.Code, w.Body)
	}
	w := e.req("PUT", "/api/home/ha", local, testKey, body(f.Srv.URL, hatest.Token))
	if w.Code != 200 || strings.Contains(w.Body.String(), hatest.Token) {
		t.Fatalf("set up: %d %s", w.Code, w.Body)
	}
	v := homeGetView(t, e)
	if v.HA == nil || !v.HA.HasToken || v.HA.URL != f.Srv.URL || len(v.Devices) != 2 {
		t.Fatalf("view %+v", v)
	}
	// A phone sees and switches the light, never the token or the address.
	w = e.asPhone(t, "android-1", "GET", "/api/home/state", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), hatest.Token) || strings.Contains(w.Body.String(), "homeAssistant") ||
		!strings.Contains(w.Body.String(), `"ha-light.porch"`) {
		t.Fatalf("phone state: %d %s", w.Code, w.Body)
	}
	if w := e.asPhone(t, "android-1", "POST", "/api/home/devices/ha-light.porch/control", `{"on":true}`); w.Code != 200 {
		t.Fatalf("phone control: %d %s", w.Code, w.Body)
	}
	if got := f.CallList(); len(got) != 1 || got[0] != `light.turn_on {"entity_id":"light.porch"}` {
		t.Fatalf("calls %q", got)
	}
	if w := e.asPhone(t, "android-1", "POST", "/api/home/devices/ha-binary_sensor.gate/control", `{"on":true}`); w.Code == 200 {
		t.Fatal("a read-only sensor was switched")
	}
	// Hue and Home Assistant devices take a name and hidden only.
	if w := e.req("PUT", "/api/home/devices/ha-light.porch", local, testKey, `{"ip":"192.168.1.9"}`); w.Code != 400 {
		t.Fatalf("ip on an HA device: %d", w.Code)
	}
	if w := e.req("PUT", "/api/home/devices/ha-light.porch", local, testKey, `{"name":"Front porch"}`); w.Code != 200 {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	// Hue: a bridge that isn't on the home network is refused before anything is sent.
	if w := e.req("POST", "/api/home/hue", local, testKey, `{"host":"8.8.8.8"}`); w.Code != 502 && w.Code != 400 {
		t.Fatalf("hue on the internet: %d %s", w.Code, w.Body)
	}
	if w := e.asPhone(t, "android-1", "POST", "/api/home/hue", `{"host":"192.168.1.2"}`); w.Code != 403 {
		t.Fatalf("phone links hue: %d", w.Code)
	}
	// Forgetting it removes its devices.
	if w := e.req("PUT", "/api/home/ha", local, testKey, `{"url":"","token":""}`); w.Code != 200 || len(homeGetView(t, e).Devices) != 0 {
		t.Fatalf("forget: %d %s", w.Code, w.Body)
	}
}

// Inverter routines: kinds and levels are checked like the PC's other triggers.
func TestInverterRuleValidation(t *testing.T) {
	r := config.Rule{Name: "Cut", Enabled: true, Trigger: config.RuleTrigger{Type: config.TrigInverter, Kind: "battery_below"},
		Actions: []config.RuleAction{{Type: "island_alert", Text: "low"}}}
	n, err := normalizeRule(r)
	if err != nil || n.Trigger.Percent != 30 {
		t.Fatalf("default percent: %+v %v", n.Trigger, err)
	}
	r.Trigger.Kind, r.Trigger.Percent = "on_battery", 40
	if n, err := normalizeRule(r); err != nil || n.Trigger.Percent != 0 {
		t.Fatalf("on_battery keeps no percent: %+v %v", n.Trigger, err)
	}
	r.Trigger.Kind = "melted"
	if _, err := normalizeRule(r); err == nil {
		t.Fatal("unknown kind")
	}
	r.Trigger.Kind, r.Trigger.Percent = "battery_below", 99
	if _, err := normalizeRule(r); err == nil {
		t.Fatal("percent out of range")
	}
	below := config.RuleTrigger{Type: config.TrigInverter, Kind: "battery_below", Percent: 30}
	ev := ruleEvent{typ: config.TrigInverter, kind: "battery_below", level: 29, prev: 30}
	if !ev.matches(below) {
		t.Fatal("crossing 30")
	}
	ev.level, ev.prev = 25, 28
	if ev.matches(below) {
		t.Fatal("already below")
	}
	if (ruleEvent{typ: config.TrigInverter, kind: "on_battery"}).matches(below) {
		t.Fatal("a power cut isn't a level")
	}
	if !(ruleEvent{typ: config.TrigInverter, kind: "on_battery"}).matches(config.RuleTrigger{Type: config.TrigInverter, Kind: "on_battery"}) {
		t.Fatal("power cut")
	}
}
