// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

import (
	"errors"
	"strings"
	"testing"
)

// Where nothing holds sleep off (WSL: logind says Permission denied, no desktop session), the dashboard gets one plain
// sentence; the technical reasons stay in the log.
func TestKeepAwakeFailedSaysItPlainly(t *testing.T) {
	err := keepAwakeFailed([]error{errors.New("logind inhibit: Permission denied")})
	if !errors.Is(err, errKeepAwake) || strings.ContainsAny(err.Error(), "\n") || strings.Contains(err.Error(), "logind") {
		t.Fatalf("%q", err)
	}
	if err.Error() != "Couldn't keep this PC awake: Linux didn't allow it" {
		t.Fatalf("%q", err)
	}
}
