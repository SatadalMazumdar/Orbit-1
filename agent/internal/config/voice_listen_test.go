// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// Live is the default (an older config, nothing written for it); On demand is kept; anything else goes back to Live.
// The mode isn't part of Key: switching it doesn't restart a meeting's listener by itself.
func TestVoiceListen(t *testing.T) {
	var old Config
	if err := json.Unmarshal([]byte(`{"voice":{"enabled":true,"mic":"m"}}`), &old); err != nil {
		t.Fatal(err)
	}
	v := old.Voice
	if v.fix() || !v.Live() || v.Listen != ListenLive {
		t.Fatalf("an older config: %+v", v)
	}
	if b, _ := json.Marshal(v); strings.Contains(string(b), `"listen"`) {
		t.Fatalf("live written: %s", b)
	}
	d := v
	d.Listen = ListenDemand
	if d.fix() || d.Live() {
		t.Fatalf("on demand: %+v", d)
	}
	if d.Key() != v.Key() || d.Key() == "" {
		t.Fatalf("key: %q vs %q", d.Key(), v.Key())
	}
	bad := v
	bad.Listen = "sometimes"
	if !bad.fix() || bad.Listen != ListenLive || !bad.Live() {
		t.Fatalf("bad: %+v", bad)
	}
}
