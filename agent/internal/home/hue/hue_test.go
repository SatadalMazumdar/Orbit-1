// SPDX-License-Identifier: GPL-3.0-or-later

package hue

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeBridge is a Hue bridge's v1 API: linking, config, lights, groups, scenes and changes.
type fakeBridge struct {
	mu      sync.Mutex
	pressed bool
	puts    []string // "path body"
}

func (f *fakeBridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	const user = "orbitUser0123456789"
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == "POST" && r.URL.Path == "/api":
		if !f.pressed {
			io.WriteString(w, `[{"error":{"type":101,"address":"","description":"link button not pressed"}}]`)
			return
		}
		if !strings.Contains(string(body), `"devicetype":"orbit#pc"`) {
			http.Error(w, "bad", 400)
			return
		}
		io.WriteString(w, `[{"success":{"username":"`+user+`"}}]`)
	case r.URL.Path == "/api/config":
		io.WriteString(w, `{"name":"Hue Bridge","bridgeid":"001788fffe123456","modelid":"BSB002","apiversion":"1.65.0"}`)
	case !strings.HasPrefix(r.URL.Path, "/api/"+user+"/"):
		io.WriteString(w, `[{"error":{"type":1,"address":"/","description":"unauthorized user"}}]`)
	case r.URL.Path == "/api/"+user+"/lights":
		io.WriteString(w, `{"1":{"name":"Desk","type":"Extended color light","state":{"on":true,"bri":127,"hue":21845,"sat":254,"ct":300,"colormode":"hs","reachable":true},
			"capabilities":{"control":{"ct":{"min":153,"max":454}}}},
			"2":{"name":"Plug","type":"On/Off plug-in unit","state":{"on":false,"reachable":false}}}`)
	case r.URL.Path == "/api/"+user+"/groups":
		io.WriteString(w, `{"1":{"name":"Living room","type":"Room","lights":["1","2"],"state":{"all_on":false,"any_on":true},"action":{"on":true,"bri":200}}}`)
	case r.URL.Path == "/api/"+user+"/scenes":
		io.WriteString(w, `{"abcDEF123":{"name":"Relax","type":"GroupScene","group":"1","lights":["1"]},"zz":{"name":"app","type":"LightScene","recycle":true}}`)
	case r.Method == "PUT":
		f.puts = append(f.puts, strings.TrimPrefix(r.URL.Path, "/api/"+user)+" "+string(body))
		io.WriteString(w, `[{"success":{"/lights/1/state/on":true}}]`)
	default:
		http.NotFound(w, r)
	}
}

func newFake(t *testing.T) (*fakeBridge, *Client) {
	f := &fakeBridge{}
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "", nil)
	return f, c
}

func TestLinkAndRead(t *testing.T) {
	f, c := newFake(t)
	ctx := context.Background()
	bc, err := c.Config(ctx) // self-signed certificate accepted
	if err != nil || bc.BridgeID != "001788FFFE123456" || bc.Name != "Hue Bridge" {
		t.Fatalf("config %+v %v", bc, err)
	}
	if _, err := c.Link(ctx, "orbit#pc"); !errors.Is(err, ErrLinkButton) {
		t.Fatalf("not pressed: %v", err)
	}
	f.pressed = true
	user, err := c.Link(ctx, "orbit#pc")
	if err != nil || user != "orbitUser0123456789" {
		t.Fatalf("link %q %v", user, err)
	}
	if _, err := c.Lights(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("before the user: %v", err)
	}
	c.User = user
	lights, err := c.Lights(ctx)
	if err != nil || len(lights) != 2 {
		t.Fatalf("lights %v %v", lights, err)
	}
	desk := lights["1"]
	if !desk.Dimmable() || !desk.HasCT() || !desk.HasColor() || BriPct(*desk.State.Bri) != 50 {
		t.Fatalf("desk %+v", desk)
	}
	if lo, hi := desk.CTRange(); lo != 153 || hi != 454 {
		t.Fatalf("ct range %d %d", lo, hi)
	}
	if p := lights["2"]; p.Dimmable() || p.HasColor() || *p.State.Reachable {
		t.Fatalf("plug %+v", p)
	}
	groups, _ := c.Groups(ctx)
	scenes, _ := c.Scenes(ctx)
	if groups["1"].Type != "Room" || scenes["abcDEF123"].Group != "1" || !scenes["zz"].Recycle {
		t.Fatalf("groups %+v scenes %+v", groups, scenes)
	}
	on, bri := true, PctBri(40)
	if err := c.SetLight(ctx, "1", State{On: &on, Bri: &bri}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetGroup(ctx, "1", State{Scene: "abcDEF123"}); err != nil {
		t.Fatal(err)
	}
	if err := c.SetLight(ctx, "../config", State{On: &on}); err == nil {
		t.Fatal("a path in a light id")
	}
	if len(f.puts) != 2 || f.puts[0] != `/lights/1/state {"on":true,"bri":102}` || f.puts[1] != `/groups/1/action {"scene":"abcDEF123"}` {
		t.Fatalf("puts %q", f.puts)
	}
}

func TestRedirectsNotFollowed(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
	}))
	defer srv.Close()
	c := NewClient(strings.TrimPrefix(srv.URL, "https://"), "", nil)
	if _, err := c.Config(context.Background()); err == nil || !strings.Contains(err.Error(), "302") {
		t.Fatalf("redirect: %v", err)
	}
}

func TestScales(t *testing.T) {
	for _, p := range []int{0, 1, 50, 99, 100} {
		if got := BriPct(PctBri(p)); p > 0 && got != p {
			t.Errorf("bri %d → %d", p, got)
		}
		if got := CTPct(PctCT(p, 153, 500), 153, 500); got != p {
			t.Errorf("ct %d → %d", p, got)
		}
	}
	if PctBri(0) != 1 || PctBri(200) != 254 || PctCT(0, 153, 500) != 500 || PctCT(100, 153, 500) != 153 {
		t.Error("ends")
	}
	if HueDeg(DegHue(120)) != 120 || SatPct(PctSat(70)) != 70 {
		t.Error("colour")
	}
	if got := SortedIDs(map[string]int{"10": 1, "2": 1, "1": 1}); strings.Join(got, ",") != "1,2,10" {
		t.Errorf("sorted %v", got)
	}
}

// mdnsAnswer builds an answer: PTR _hue._tcp.local → "Hue Bridge - 123456._hue._tcp.local", its TXT with the bridge
// id and an A record, names compressed as bridges send them.
func mdnsAnswer() []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b[2:], 0x8400)
	binary.BigEndian.PutUint16(b[6:], 3)
	name := func(labels ...string) []byte {
		var o []byte
		for _, l := range labels {
			o = append(o, byte(len(l)))
			o = append(o, l...)
		}
		return append(o, 0)
	}
	rr := func(nm []byte, typ uint16, data []byte) {
		b = append(b, nm...)
		h := make([]byte, 10)
		binary.BigEndian.PutUint16(h, typ)
		binary.BigEndian.PutUint16(h[2:], 1)
		binary.BigEndian.PutUint16(h[8:], uint16(len(data)))
		b = append(b, h...)
		b = append(b, data...)
	}
	svcOff := len(b)
	svc := name("_hue", "_tcp", "local")
	inst := append([]byte{byte(len("Hue Bridge - 123456"))}, "Hue Bridge - 123456"...)
	inst = append(inst, 0xC0, byte(svcOff))
	rr(svc, 12, inst)
	instOff := svcOff + len(svc) + 10
	txt := []byte("\x19bridgeid=001788fffe123456\x0cmodelid=BSB002")
	rr([]byte{0xC0, byte(instOff)}, 16, txt)
	rr(name("ecb5fa123456", "local"), 1, []byte{192, 168, 1, 20})
	return b
}

func TestParseMDNS(t *testing.T) {
	hue, ips, id, name := parseMDNS(mdnsAnswer())
	if !hue || len(ips) != 1 || ips[0].String() != "192.168.1.20" || id != "001788FFFE123456" || name != "Hue Bridge - 123456" {
		t.Fatalf("got %v %v %q %q", hue, ips, id, name)
	}
	if hue, _, _, _ := parseMDNS([]byte{1, 2, 3}); hue {
		t.Fatal("short")
	}
	// A loop of pointers ends.
	bad := append(make([]byte, 12), 0xC0, 12)
	binary.BigEndian.PutUint16(bad[6:], 1)
	parseMDNS(bad)
	if q := mdnsQuery(); len(q) != 12+len("\x04_hue\x04_tcp\x05local\x00")+4 {
		t.Fatalf("query %x", q)
	}
}

func TestDiscoverCloud(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{{"id": "001788fffe123456", "internalipaddress": "192.168.1.20", "port": 443},
			{"id": "x", "internalipaddress": "not an ip"}, {"id": "", "internalipaddress": "10.0.0.5", "port": 8443}})
	}))
	defer srv.Close()
	old := CloudURL
	CloudURL = srv.URL
	defer func() { CloudURL = old }()
	got, err := DiscoverCloud(context.Background(), nil)
	if err != nil || len(got) != 2 || got[0].Host != "192.168.1.20" || got[0].ID != "001788FFFE123456" || got[1].Host != "10.0.0.5:8443" {
		t.Fatalf("got %+v %v", got, err)
	}
}
