// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/home/ha"
	"orbit/internal/home/ha/hatest"
	"orbit/internal/home/hue"
	"orbit/internal/home/tuya"
)

// events collects a manager's routine events.
type events struct {
	mu   sync.Mutex
	list []Event
}

func (e *events) add(ev Event) { e.mu.Lock(); e.list = append(e.list, ev); e.mu.Unlock() }
func (e *events) wait(t *testing.T, typ, state string) Event {
	t.Helper()
	for range 200 {
		e.mu.Lock()
		for _, ev := range e.list {
			if ev.Type == typ && ev.State == state {
				e.mu.Unlock()
				return ev
			}
		}
		e.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no %s %s event in %+v", typ, state, e.list)
	return Event{}
}

func newTestManager(t *testing.T) (*Manager, *events) {
	t.Helper()
	st, err := Open(t.TempDir(), xorVault{})
	if err != nil {
		t.Fatal(err)
	}
	ev := &events{}
	m := NewManager(st, Hooks{Event: ev.add})
	m.running = true // Control needs a running manager; the loops aren't started
	return m, ev
}

// loopbackOK lets the tests' fakes (on 127.0.0.1) count as the home network.
func loopbackOK(m *Manager) {
	m.SetNetCheck(func(h string) (string, error) {
		if strings.HasPrefix(h, "127.0.0.1:") {
			return h, nil
		}
		return LANHost(h)
	}, func(a netip.Addr) bool { return a.IsLoopback() || LANAddr(a) })
}

// fakeHue is a bridge: lights 1 (colour) and 2 (plug), room 1, scene "abc123" in room 1.
type fakeHue struct {
	mu      sync.Mutex
	pressed bool
	on1     bool
	puts    []string
}

func (f *fakeHue) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	const user = "linkedUser12345"
	b, _ := io.ReadAll(r.Body)
	switch {
	case r.URL.Path == "/api/config":
		io.WriteString(w, `{"name":"Hue Bridge","bridgeid":"001788FFFEABCDEF","modelid":"BSB002"}`)
	case r.Method == "POST" && r.URL.Path == "/api":
		if !f.pressed {
			io.WriteString(w, `[{"error":{"type":101,"description":"link button not pressed"}}]`)
			return
		}
		io.WriteString(w, `[{"success":{"username":"`+user+`"}}]`)
	case r.URL.Path == "/api/"+user+"/lights":
		on := "false"
		if f.on1 {
			on = "true"
		}
		io.WriteString(w, `{"1":{"name":"Desk lamp","type":"Extended color light","state":{"on":`+on+`,"bri":254,"ct":454,"hue":0,"sat":0,"colormode":"ct","reachable":true},"capabilities":{"control":{"ct":{"min":153,"max":454}}}},
			"2":{"name":"Kettle plug","type":"On/Off plug-in unit","state":{"on":false,"reachable":true}}}`)
	case r.URL.Path == "/api/"+user+"/groups":
		io.WriteString(w, `{"1":{"name":"Living room","type":"Room","lights":["1","2"],"state":{"any_on":false},"action":{"on":false,"bri":100}},"9":{"name":"TV","type":"Entertainment"}}`)
	case r.URL.Path == "/api/"+user+"/scenes":
		io.WriteString(w, `{"abc123":{"name":"Relax","type":"GroupScene","group":"1"},"old":{"name":"x","recycle":true}}`)
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/api/"+user+"/"):
		path := strings.TrimPrefix(r.URL.Path, "/api/"+user)
		f.puts = append(f.puts, path+" "+string(b))
		if path == "/lights/1/state" && strings.Contains(string(b), `"on":true`) {
			f.on1 = true
		}
		io.WriteString(w, `[{"success":{}}]`)
	default:
		io.WriteString(w, `[{"error":{"type":1,"description":"unauthorized user"}}]`)
	}
}

func TestHue(t *testing.T) {
	m, ev := newTestManager(t)
	f := &fakeHue{}
	srv := httptest.NewTLSServer(f)
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "https://")
	ctx := context.Background()

	if _, err := m.HueLink(ctx, host); err == nil {
		t.Fatal("loopback isn't the home network")
	}
	if _, err := m.HueLink(ctx, "169.254.169.254"); err == nil {
		t.Fatal("metadata address")
	}
	loopbackOK(m)
	if _, err := m.HueLink(ctx, host); !errors.Is(err, hue.ErrLinkButton) {
		t.Fatalf("button not pressed: %v", err)
	}
	f.pressed = true
	b, err := m.HueLink(ctx, host)
	if err != nil || b.ID != "001788FFFEABCDEF" {
		t.Fatalf("link %+v %v", b, err)
	}
	if m.store.Secret(SecretHue(b.ID)) != "linkedUser12345" {
		t.Fatal("username not in the secrets")
	}
	raw, _ := os.ReadFile(filepath.Join(m.store.Dir(), "home.json"))
	if strings.Contains(string(raw), "linkedUser12345") {
		t.Fatal("username in home.json")
	}
	devs := m.store.Get().Devices
	ids := []string{}
	for _, d := range devs {
		ids = append(ids, d.ID+"="+d.Kind)
	}
	want := []string{"hue-abcdef-l1=light", "hue-abcdef-l2=plug", "hue-abcdef-g1=light", "hue-abcdef-s1-abc123=scene"}
	if !slices.Equal(ids, want) {
		t.Fatalf("devices %v", ids)
	}
	st, _ := m.State("hue-abcdef-l1")
	if st.On == nil || *st.On || st.Brightness == nil || *st.Brightness != 100 || st.Temp == nil || *st.Temp != 0 || st.Mode != "white" {
		t.Fatalf("lamp state %+v", st)
	}
	// Control: on at 40 %, cool white; a room; a scene.
	bri, temp, on := 40, 100, true
	st, err = m.Control(ctx, "hue-abcdef-l1", Command{On: &on, Brightness: &bri, Temp: &temp})
	if err != nil || st.On == nil || !*st.On {
		t.Fatalf("control %+v %v", st, err)
	}
	ev.wait(t, "device_state", "on")
	if _, err := m.Control(ctx, "hue-abcdef-g1", Command{Toggle: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Control(ctx, "hue-abcdef-s1-abc123", Command{On: &on}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Control(ctx, "hue-abcdef-l1", Command{Mode: "party"}); err == nil {
		t.Fatal("modes on Hue")
	}
	f.mu.Lock()
	puts := slices.Clone(f.puts)
	f.mu.Unlock()
	want = []string{`/lights/1/state {"on":true,"bri":102,"ct":153}`, `/groups/1/action {"on":true}`, `/groups/1/action {"scene":"abc123"}`}
	if !slices.Equal(puts, want) {
		t.Fatalf("puts %q", puts)
	}
	// A Tuya sync keeps them; renaming keeps across a Hue sync; forgetting removes them and the username.
	m.store.Update(func(c *Config) error {
		c.Devices[0].Name = "Lamp"
		c.Scenes = []Scene{{ID: "s1", Name: "Night", Steps: []SceneStep{{Device: "hue-abcdef-l1", Set: Command{On: &on}}}}}
		return nil
	})
	if err := m.HueSync(ctx, b.ID); err != nil || m.store.Get().Devices[0].Name != "Lamp" {
		t.Fatalf("sync %v %+v", err, m.store.Get().Devices[0])
	}
	if err := m.HueForget(b.ID); err != nil {
		t.Fatal(err)
	}
	if c := m.store.Get(); len(c.Devices) != 0 || len(c.Hue) != 0 || len(c.Scenes[0].Steps) != 0 || m.store.HasSecret(SecretHue(b.ID)) {
		t.Fatalf("after forget %+v", c)
	}
}

func TestHueState(t *testing.T) {
	on := true
	s, err := hueState(Command{Color: &HSV{H: 120, S: 50, V: 80}}, DeviceState{}, 153, 500)
	if err != nil || *s.Hue != hue.DegHue(120) || *s.Sat != hue.PctSat(50) || *s.Bri != hue.PctBri(80) || s.On != nil {
		t.Fatalf("colour %+v %v", s, err)
	}
	s, _ = hueState(Command{Toggle: true}, DeviceState{On: &on}, 153, 500)
	if s.On == nil || *s.On {
		t.Fatal("toggle off")
	}
	if _, err := hueState(Command{}, DeviceState{}, 153, 500); err == nil {
		t.Fatal("empty")
	}
}

func haEntities() []ha.Entity {
	a := func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	return []ha.Entity{
		{EntityID: "light.kitchen", State: "on", Attributes: a("friendly_name", "Kitchen", "brightness", 255.0, "color_temp_kelvin", 2700.0,
			"min_color_temp_kelvin", 2000.0, "max_color_temp_kelvin", 6500.0, "color_mode", "color_temp")},
		{EntityID: "switch.heater", State: "off", Attributes: a("friendly_name", "Heater", "device_class", "outlet")},
		{EntityID: "climate.bedroom", State: "cool", Attributes: a("friendly_name", "Bedroom AC", "temperature", 24.0, "current_temperature", 27.5,
			"hvac_modes", []any{"off", "cool", "heat"}, "hvac_action", "cooling")},
		{EntityID: "cover.blinds", State: "open", Attributes: a("friendly_name", "Blinds", "current_position", 70.0)},
		{EntityID: "lock.front", State: "locked", Attributes: a("friendly_name", "Front door lock")},
		{EntityID: "scene.movie", State: "2026-12-13T10:00:00", Attributes: a("friendly_name", "Movie")},
		{EntityID: "binary_sensor.hall_motion", State: "off", Attributes: a("friendly_name", "Hall motion", "device_class", "motion")},
		{EntityID: "binary_sensor.back_door", State: "off", Attributes: a("friendly_name", "Back door", "device_class", "door")},
		{EntityID: "sensor.outside", State: "12.5", Attributes: a("friendly_name", "Outside", "unit_of_measurement", "°C", "device_class", "temperature")},
		{EntityID: "media_player.tv", State: "playing", Attributes: a("friendly_name", "TV")},
		{EntityID: "automation.lights", State: "on", Attributes: a("friendly_name", "An automation")},
		{EntityID: "light.gone", State: "unavailable", Attributes: a()},
	}
}

func TestHomeAssistant(t *testing.T) {
	m, ev := newTestManager(t)
	f := hatest.NewFake(haEntities())
	defer f.Srv.Close()
	ctx := context.Background()
	if err := m.HASet(ctx, f.Srv.URL, "wrong"); !errors.Is(err, ha.ErrToken) {
		t.Fatalf("wrong token: %v", err)
	}
	if err := m.HASet(ctx, "http://example.com", hatest.Token); err == nil {
		t.Fatal("plain http to the internet")
	}
	if err := m.HASet(ctx, f.Srv.URL, hatest.Token); err != nil {
		t.Fatal(err)
	}
	if m.store.Secret(SecretHA()) != hatest.Token || strings.Contains(mustJSON(m.store.Get()), hatest.Token) {
		t.Fatal("the token must be in the secrets only")
	}
	kinds := map[string]string{}
	for _, d := range m.store.Get().Devices {
		kinds[d.Ref] = d.Kind
		if d.Ref == "media_player.tv" && (!d.ReadOnly || !d.Hidden) {
			t.Fatalf("unknown domain %+v", d)
		}
	}
	wantKinds := map[string]string{"light.kitchen": "light", "switch.heater": "plug", "climate.bedroom": "ac", "cover.blinds": "cover",
		"lock.front": "lock", "scene.movie": "scene", "binary_sensor.hall_motion": "sensor", "binary_sensor.back_door": "sensor",
		"sensor.outside": "reading", "media_player.tv": "other", "light.gone": "light"}
	if len(kinds) != len(wantKinds) {
		t.Fatalf("kinds %v", kinds)
	}
	for k, v := range wantKinds {
		if kinds[k] != v {
			t.Errorf("%s: %s, want %s", k, kinds[k], v)
		}
	}
	st, _ := m.State("ha-light.kitchen")
	if !*st.On || *st.Brightness != 100 || *st.Temp != 16 || st.Mode != "white" {
		t.Fatalf("kitchen %+v", st)
	}
	st, _ = m.State("ha-climate.bedroom")
	if *st.Target != 24 || *st.Current != 27.5 || st.Mode != "cool" || st.Text != "Cooling" {
		t.Fatalf("ac %+v", st)
	}
	if st, _ := m.State("ha-cover.blinds"); *st.Position != 70 {
		t.Fatalf("blinds %+v", st)
	}
	if st, _ := m.State("ha-lock.front"); !*st.Locked {
		t.Fatalf("lock %+v", st)
	}
	if st, _ := m.State("ha-sensor.outside"); st.Text != "12.5 °C" {
		t.Fatalf("reading %+v", st)
	}
	if st, _ := m.State("ha-light.gone"); st.Online {
		t.Fatalf("unavailable %+v", st)
	}
	// Commands become service calls.
	bri, pos, locked, target := 30, 20, false, 22.5
	on := true
	for _, c := range []struct {
		id string
		c  Command
	}{
		{"ha-light.kitchen", Command{Brightness: &bri}},
		{"ha-switch.heater", Command{Toggle: true}},
		{"ha-climate.bedroom", Command{Mode: "heat", Target: &target}},
		{"ha-cover.blinds", Command{Position: &pos}},
		{"ha-lock.front", Command{Locked: &locked}},
		{"ha-scene.movie", Command{On: &on}},
	} {
		if _, err := m.Control(ctx, c.id, c.c); err != nil {
			t.Fatalf("%s: %v", c.id, err)
		}
	}
	want := []string{
		`light.turn_on {"brightness_pct":30,"entity_id":"light.kitchen"}`,
		`switch.turn_on {"entity_id":"switch.heater"}`,
		`climate.set_hvac_mode {"entity_id":"climate.bedroom","hvac_mode":"heat"}`,
		`climate.set_temperature {"entity_id":"climate.bedroom","temperature":22.5}`,
		`cover.set_cover_position {"entity_id":"cover.blinds","position":20}`,
		`lock.unlock {"entity_id":"lock.front"}`,
		`scene.turn_on {"entity_id":"scene.movie"}`,
	}
	if got := f.CallList(); !slices.Equal(got, want) {
		t.Fatalf("calls\n%s", strings.Join(got, "\n"))
	}
	for id, c := range map[string]Command{"ha-sensor.outside": {On: &on}, "ha-media_player.tv": {On: &on}, "ha-climate.bedroom": {Mode: "turbo"},
		"ha-lock.front": {On: &on}} {
		if _, err := m.Control(ctx, id, c); err == nil {
			t.Errorf("%s: %+v accepted", id, c)
		}
	}

	// Live: the WebSocket brings state changes; motion and doors are routine events.
	lctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	go func() { m.haLoop(lctx); close(done) }()
	for i := 0; !m.HAStatus().Connected; i++ {
		if i > 300 {
			t.Fatalf("never connected: %+v", m.HAStatus())
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.Push(ha.Entity{EntityID: "binary_sensor.hall_motion", State: "on", Attributes: map[string]any{"device_class": "motion"}})
	e := ev.wait(t, "sensor", "motion")
	if e.ID != "ha-binary_sensor.hall_motion" {
		t.Fatalf("event %+v", e)
	}
	f.Push(ha.Entity{EntityID: "binary_sensor.back_door", State: "on", Attributes: map[string]any{"device_class": "door"}})
	ev.wait(t, "sensor", "open")
	f.Push(ha.Entity{EntityID: "switch.heater", State: "on", Attributes: map[string]any{}})
	ev.wait(t, "device_state", "on")
	// Forgetting it removes the devices and the token, and the loop lets go.
	if err := m.HASet(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if len(m.store.Get().Devices) != 0 || m.store.HasSecret(SecretHA()) {
		t.Fatal("forget")
	}
	for i := 0; m.HAStatus().Connected; i++ {
		if i > 1000 {
			t.Fatal("still connected after forgetting")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestInverter(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	dps := []tuya.DP{
		{ID: 101, Code: "work_mode", Type: "enum", Range: []string{"mains", "battery", "bypass"}},
		{ID: 102, Code: "battery_capacity", Type: "value", Min: f(0), Max: f(100)},
		{ID: 103, Code: "input_voltage", Type: "value", Scale: 1, Unit: "V"},
		{ID: 104, Code: "output_voltage", Type: "value", Scale: 1, Unit: "V"},
		{ID: 105, Code: "load_percentage", Type: "value"},
		{ID: 106, Code: "output_power", Type: "value", Unit: "W"},
		{ID: 107, Code: "charge_state", Type: "enum", Range: []string{"charging", "float", "discharging"}},
		{ID: 108, Code: "buzzer_switch", Type: "bool"},
	}
	d := Device{ID: "inv1", Name: "Microtek", Category: "nbq", Kind: KindOf("nbq"), DPs: dps}
	if d.Kind != "inverter" || KindOf("ups") != "inverter" || KindOf("znrb") != "inverter" {
		t.Fatal("kind")
	}
	// The cloud status answers by code; the LAN by number (byCode maps it).
	st := stateOf(d, byCode(d, map[string]any{"101": "mains", "102": 87.0, "103": 2318.0, "104": 2300.0, "105": 34.0, "106": 412.0,
		"107": "charging", "108": true}))
	inv := st.Inverter
	if inv == nil || inv.Mode != "mains" || *inv.OnBattery || *inv.Battery != 87 || *inv.InputV != 231.8 || *inv.OutputV != 230 ||
		*inv.LoadPct != 34 || *inv.LoadW != 412 || !*inv.Charging || inv.Charge != "charging" {
		t.Fatalf("inverter %+v", inv)
	}
	if *st.Battery != 87 || *st.Power != 412 || st.Values["buzzer_switch"] != true {
		t.Fatalf("state %+v", st)
	}
	// Other makers' words: a mains flag, a SoC, no mode at all (input voltage decides).
	inv = inverterOf(Device{Kind: "inverter"}, map[string]any{"mains_status": false, "soc": 40.0, "charging": false})
	if inv.Mode != "battery" || !*inv.OnBattery || *inv.Battery != 40 || *inv.Charging {
		t.Fatalf("flag %+v", inv)
	}
	inv = inverterOf(Device{Kind: "inverter"}, map[string]any{"input_voltage": 0.0, "status": "unknown_word"})
	if inv.Mode != "battery" {
		t.Fatalf("no voltage %+v", inv)
	}
	inv = inverterOf(Device{Kind: "inverter"}, map[string]any{"ups_status": "Battery Mode"})
	if inv.Mode != "battery" || inv.Charging == nil || *inv.Charging {
		t.Fatalf("words %+v", inv)
	}
	inv = inverterOf(Device{Kind: "inverter"}, map[string]any{"nothing": 1.0})
	if inv.Mode != "" || inv.OnBattery != nil || inv.Battery != nil {
		t.Fatalf("unknown %+v", inv)
	}

	// A power cut and the battery falling are routine events.
	m, ev := newTestManager(t)
	m.store.Update(func(c *Config) error { c.Devices = []Device{d}; return nil })
	m.setState(d, stateOf(d, map[string]any{"work_mode": "mains", "battery_capacity": 50.0}))
	m.setState(d, stateOf(d, map[string]any{"work_mode": "battery", "battery_capacity": 49.0}))
	ev.wait(t, "inverter", "battery")
	lvl := ev.wait(t, "inverter_level", "battery")
	if lvl.Level != 49 || lvl.Prev != 50 {
		t.Fatalf("level %+v", lvl)
	}
	m.setState(d, stateOf(d, map[string]any{"work_mode": "mains", "battery_capacity": 49.0}))
	ev.wait(t, "inverter", "mains")
}
