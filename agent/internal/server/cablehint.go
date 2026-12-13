// SPDX-License-Identifier: GPL-3.0-or-later

package server

// The virtual cable a phone's or another PC's mic plays into (PROTOCOL 15, 29.2): Orbit never installs one. On
// Windows that is VB-CABLE, whose capture side is “CABLE Output”; on a Mac BlackHole (GPL-3.0, existential.audio),
// one device whose input is the microphone apps pick (audio.VirtualMic also takes VB-CABLE for Mac or Loopback).

// cableHint is what to install on pc, and what call apps then pick (the 409 when there is no cable).
func cableHint(pc string) string {
	return "Install " + cableInstall("on "+pc) + " as the microphone in your call app"
}

// cableInstall is the install hint's middle: "<cable> <where> (free, <site>), then pick <its microphone>".
func cableInstall(where string) string {
	if goos == "darwin" {
		return "BlackHole " + where + " (free, existential.audio/blackhole), then pick “BlackHole 2ch”"
	}
	return "VB-CABLE " + where + " (free, vb-audio.com/Cable), then pick “CABLE Output”"
}

// cableMicName is the microphone call apps pick while a phone's mic plays into the cable.
func cableMicName() string {
	if goos == "darwin" {
		return "“BlackHole 2ch”"
	}
	return "“CABLE Output”"
}
