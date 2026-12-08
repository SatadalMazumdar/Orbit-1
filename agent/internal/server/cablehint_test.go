// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"strings"
	"testing"
)

func TestCableHintPerOS(t *testing.T) {
	was := goos
	defer func() { goos = was }()
	goos = "windows"
	if h := cableHint("Office PC"); h != "Install VB-CABLE on Office PC (free, vb-audio.com/Cable), then pick “CABLE Output” as the microphone in your call app" {
		t.Errorf("windows: %q", h)
	}
	goos = "darwin"
	if h := cableHint("MacBook"); !strings.HasPrefix(h, "Install BlackHole on MacBook (free, existential.audio/blackhole)") ||
		!strings.Contains(h, "“BlackHole 2ch” as the microphone") {
		t.Errorf("mac: %q", h)
	}
	if !strings.Contains(linkDetail("mic", "Pixel"), "BlackHole") {
		t.Errorf("the consent prompt names the cable: %q", linkDetail("mic", "Pixel"))
	}
}
