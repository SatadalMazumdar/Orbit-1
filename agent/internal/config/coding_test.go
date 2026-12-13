// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"testing"

	"orbit/internal/codingmode"
)

// Coding mode's settings: the defaults on a config without them, each bad value back to its default on load, the
// feature off until turned on, and Get's copy shares nothing.
func TestCodingModeConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	os.WriteFile(path, []byte(`{"id":"pc1","name":"Desk","kind":"pc","port":47800,
		"codingMode":{"schedule":{"mode":"sometimes","idleMinutes":0},"profile":{"cpuMaxPercent":20,"efficiencyMode":{"apps":["x.exe"]}}}}`), 0o600)
	st, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c := st.Get()
	cm := c.CodingMode
	d := codingmode.Defaults()
	if c.CodingOn || cm.Schedule.Mode != d.Schedule.Mode || cm.Schedule.IdleMinutes != 10 || cm.Profile.CPUMaxPercent != 70 ||
		len(cm.Profile.EfficiencyMode.Apps) != 1 || cm.Watchdog.CPUPercent != 25 || len(cm.Schedule.CheapWindows) != 1 {
		t.Errorf("loaded %+v", cm)
	}
	// the fix was saved
	again, err := Read(path)
	if err != nil || again.CodingMode.Schedule.Mode != "auto" {
		t.Errorf("not saved: %v %+v", err, again.CodingMode.Schedule)
	}
	c.CodingMode.Profile.EfficiencyMode.Apps[0] = "changed"
	c.CodingMode.Schedule.CheapWindows[0].Days[0] = "changed"
	if g := st.Get().CodingMode; g.Profile.EfficiencyMode.Apps[0] != "x.exe" || g.Schedule.CheapWindows[0].Days[0] != "mon" {
		t.Error("Get shares Coding mode's lists")
	}
	// a fresh install and an in-memory config: the defaults, feature off
	st2, created, err := Load(filepath.Join(dir, "new.json"))
	if err != nil || !created || st2.Get().CodingOn || st2.Get().CodingMode.Schedule.Mode != "auto" {
		t.Errorf("fresh: %v %+v", err, st2.Get().CodingMode.Schedule)
	}
	if m := Memory(Config{}).Get().CodingMode; m.Watchdog.AutoKill.MaxKillsPerHour != 3 {
		t.Errorf("memory %+v", m.Watchdog)
	}
	// Update validates too
	got, err := st.Update(func(c *Config) error { c.CodingMode.Watchdog.AutoKill.GraceSeconds = 999; return nil })
	if err != nil || got.CodingMode.Watchdog.AutoKill.GraceSeconds != 15 {
		t.Errorf("update %v %d", err, got.CodingMode.Watchdog.AutoKill.GraceSeconds)
	}
}
