// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"testing"

	"orbit/internal/platform"
)

// A permission the OS can't report (macOS Local Network) is an optional "unknown" row with its button; an optional
// one that is off (Bluetooth) stays red but doesn't count towards "n of m ready".
func TestSetupOSPermStates(t *testing.T) {
	stubs := &setupStubs{backend: "Running", cli: "/usr/bin/tailscale"}
	e := setupEnv(t, stubs, func(o *Options) {
		o.OSPerms = func() []platform.OSPerm {
			return []platform.OSPerm{
				{ID: "notifications", Label: "Notifications", Granted: true},
				{ID: "bluetooth", Label: "Bluetooth", Optional: true},
				{ID: "localnet", Label: "Local Network", Unknown: true, Optional: true},
			}
		}
	})
	m := checksOf(t, e.req("GET", "/api/setup", local, "session", ""))
	if c := m["os.notifications"]; c.State != stOK || c.Optional || c.Fix != nil {
		t.Errorf("notifications = %+v", c)
	}
	if c := m["os.bluetooth"]; c.State != stBad || !c.Optional || c.Fix == nil || c.Fix.ID != "os.bluetooth" {
		t.Errorf("bluetooth = %+v", c)
	}
	if c := m["os.localnet"]; c.State != stUnknown || !c.Optional || c.Fix == nil || c.Fix.ID != "os.localnet" {
		t.Errorf("local network = %+v", c)
	}
	w := e.req("POST", "/api/setup/fix/os.localnet", local, "session", "")
	if w.Code != 200 {
		t.Fatalf("fix: %d %s", w.Code, w.Body)
	}
}
