// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "testing"

func TestSaverVerb(t *testing.T) {
	for _, v := range []string{"on", "off", "toggle", "status"} {
		if got, err := saverVerb([]string{v}); err != nil || got != v {
			t.Errorf("%s: %q %v", v, got, err)
		}
	}
	for _, bad := range [][]string{nil, {"maybe"}, {"on", "now"}} {
		if _, err := saverVerb(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	if _, ok := saverPipe("coding on"); ok {
		t.Error("saverPipe took another command")
	}
}
