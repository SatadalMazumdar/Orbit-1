// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orbit/internal/home/tuya"
)

// xorVault stands for platform.ProtectSecret in tests: the file must not hold the plain text.
type xorVault struct{}

func (xorVault) Protect(b []byte) ([]byte, error) {
	out := bytes.Clone(b)
	for i := range out {
		out[i] ^= 0x5a
	}
	return out, nil
}
func (v xorVault) Unprotect(b []byte) ([]byte, error) { return v.Protect(b) }

func TestStoreSecrets(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, xorVault{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(func(c *Config) error {
		c.Tuya = TuyaCloud{Region: "in", AccessID: "abc"}
		c.Cameras = append(c.Cameras, Camera{ID: "c01020304", Name: "Door", Host: "192.168.1.43:8000"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSecrets(map[string]string{SecretTuya(): "tuya-secret-value", SecretCamera("c01020304"): "cam-pass-value"}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"home.json", "secrets.bin"} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		if bytes.Contains(b, []byte("tuya-secret-value")) || bytes.Contains(b, []byte("cam-pass-value")) {
			t.Errorf("%s holds a secret in plain", f)
		}
	}
	s2, err := Open(dir, xorVault{})
	if err != nil {
		t.Fatal(err)
	}
	if s2.Secret(SecretTuya()) != "tuya-secret-value" || s2.Get().Cameras[0].Name != "Door" || s2.Get().Recording.PreSec != 10 {
		t.Errorf("reloaded %+v", s2.Get())
	}
	s2.DropSecretsWithPrefix("cam.c01020304.")
	if s2.HasSecret(SecretCamera("c01020304")) || !s2.HasSecret(SecretTuya()) {
		t.Error("drop by prefix")
	}
}

func TestLANHost(t *testing.T) {
	for _, ok := range []string{"192.168.1.43", "169.254.10.20", "192.168.1.43:8000", "10.0.0.5", "http://172.16.0.9:80/onvif/device_service"} {
		if _, err := LANHost(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"8.8.8.8", "example.com", "127.0.0.1", "169.254.169.254:80x", "169.254.169.254", "169.254.169.254:80", "[fd00:ec2::254]:80", ""} {
		if _, err := LANHost(bad); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

func f64(v float64) *float64 { return &v }

var lamp = Device{ID: "d1", Name: "Lamp", Kind: "light", DPs: []tuya.DP{
	{ID: 20, Code: "switch_led", Type: "bool"},
	{ID: 21, Code: "work_mode", Type: "enum", Range: []string{"white", "colour", "scene"}},
	{ID: 22, Code: "bright_value_v2", Type: "value", Min: f64(10), Max: f64(1000)},
	{ID: 23, Code: "temp_value_v2", Type: "value", Min: f64(0), Max: f64(1000)},
	{ID: 24, Code: "colour_data_v2", Type: "string"},
}}

func TestValuesAndState(t *testing.T) {
	on, b := true, 50
	v, err := values(lamp, DeviceState{}, Command{On: &on, Brightness: &b})
	if err != nil || v["switch_led"] != true || v["bright_value_v2"] != 505 || v["work_mode"] != "white" {
		t.Fatalf("values %v %v", v, err)
	}
	n, err := byNumber(lamp, v)
	if err != nil || n["20"] != true || n["22"] != 505 {
		t.Fatalf("by number %v %v", n, err)
	}
	v, _ = values(lamp, DeviceState{On: &on}, Command{Toggle: true})
	if v["switch_led"] != false {
		t.Errorf("toggle %v", v)
	}
	v, _ = values(lamp, DeviceState{}, Command{Color: &HSV{H: 120, S: 100, V: 50}})
	if v["colour_data_v2"] != `{"h":120,"s":1000,"v":500}` || v["work_mode"] != "colour" {
		t.Errorf("colour %v", v)
	}
	if _, err := values(lamp, DeviceState{}, Command{Mode: "disco"}); err == nil {
		t.Error("unknown mode accepted")
	}
	plug := Device{ID: "p", Name: "Plug"}
	if v, err := values(plug, DeviceState{}, Command{On: &on}); err != nil || v["1"] != true {
		t.Errorf("no model: %v %v", v, err)
	}
	st := stateOf(lamp, byCode(lamp, map[string]any{"20": true, "22": 1000.0, "24": `{"h":30,"s":500,"v":1000}`}))
	if st.On == nil || !*st.On || *st.Brightness != 100 || st.Color.H != 30 || st.Color.S != 50 {
		t.Errorf("state %+v", st)
	}
	door := stateOf(Device{ID: "s"}, map[string]any{"doorcontact_state": true, "battery_percentage": 80.0})
	if door.Sensor != "open" || *door.Battery != 80 {
		t.Errorf("door %+v", door)
	}
}

func TestRetention(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	clips := []Clip{
		{ID: "a", Start: now.Add(-20 * 24 * time.Hour), Bytes: 1 << 30},
		{ID: "b", Start: now.Add(-2 * 24 * time.Hour), Bytes: 2 << 30},
		{ID: "c", Start: now.Add(-time.Hour), Bytes: 2 << 30},
		{ID: "d", Start: now.Add(-time.Minute), Bytes: 1 << 30, Live: true},
	}
	got := Retention(clips, 14, 4, now)
	if strings.Join(got, ",") != "a,b" {
		t.Errorf("got %v", got)
	}
	if got := Retention(clips, 0, 0, now); len(got) != 0 {
		t.Errorf("keep all: %v", got)
	}
}

func TestClips(t *testing.T) {
	s, _ := Open(t.TempDir(), nil)
	dir := filepath.Join(s.clipsDir(), "c01020304")
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "20261213-101500.mp4"), []byte("x"), 0o600)
	b, _ := json.Marshal(Clip{Name: "Door", Seconds: 12})
	os.WriteFile(filepath.Join(dir, "20261213-101500.json"), b, 0o600)
	os.WriteFile(filepath.Join(dir, "notes.mp4"), []byte("x"), 0o600)
	list := s.Clips("")
	if len(list) != 1 || list[0].ID != "c01020304/20261213-101500" || list[0].Name != "Door" || list[0].Seconds != 12 {
		t.Fatalf("%+v", list)
	}
	for _, bad := range []string{"../x", "c01020304/../../etc", "c0102030/20261213-101500"} {
		if ValidClipID(bad) {
			t.Errorf("%q valid", bad)
		}
	}
	if err := s.DeleteClip("c01020304/20261213-101500"); err != nil || len(s.Clips("")) != 0 {
		t.Errorf("delete %v", err)
	}
}
