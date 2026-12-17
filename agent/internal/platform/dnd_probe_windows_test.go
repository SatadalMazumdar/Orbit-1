// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"os"
	"testing"
)

// TestDNDProbe prints every Do Not Disturb source dnd_windows.go reads. Read-only. Run on real hardware with
//
//	ORBIT_PROBE=1 orbit-probe.test.exe -test.run TestDNDProbe -test.v
func TestDNDProbe(t *testing.T) {
	if os.Getenv("ORBIT_PROBE") != "1" {
		t.Skip("set ORBIT_PROBE=1 to probe this machine")
	}
	p, err := quietProfile()
	t.Logf("QuietHoursSettings profile: %q err=%v", p, err)
	w, err := wnfQuietProfile()
	t.Logf("WNF active profile:         %d err=%v", w, err)
	q, err := quietNotificationState()
	t.Logf("SHQueryUserNotificationState: %d err=%v", q, err)
	fa, ok := focusSessionActive()
	t.Logf("FocusSessionManager active: %v supported=%v", fa, ok)
	on, ok := DNDState()
	t.Logf("DNDState: on=%v ok=%v  DNDSettable=%v  route=%s", on, ok, DNDSettable(), dndRoute())
}
