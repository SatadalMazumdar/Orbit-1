// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"testing"
)

// Commands with output are PC ↔ PC (PROTOCOL 28): a paired phone can't run them, even holding the permission.
func TestRunCommandPCsOnly(t *testing.T) {
	e := newEnv(t, nil)
	phone := e.pair(t, "ph1", "phone", "100.64.1.9")
	if w := e.req("POST", "/api/commands/steam/run?stream=1", "100.64.1.9:5000", phone, ""); w.Code != 403 {
		t.Errorf("phone ran a command: %d %s", w.Code, w.Body)
	}
	if got := e.exec.got(); len(got) != 0 {
		t.Errorf("exec: %v", got)
	}
	if w := e.req("POST", "/api/commands/steam/run?stream=1", tsPeer, testKey, ""); w.Code != 200 {
		t.Errorf("paired PC: %d %s", w.Code, w.Body)
	}
}
