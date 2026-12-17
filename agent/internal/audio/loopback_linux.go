// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package audio

// What the PC plays, for meetings and a phone (PROTOCOL 29): the default sink's monitor, recorded like a microphone.
// pw-cat records it with stream.capture.sink (WirePlumber links the stream to the default sink's monitor and moves
// it when the default output changes); pacat records @DEFAULT_MONITOR@. Unlike Windows' loopback, packets keep
// coming (silence) while nothing plays.

// LoopbackAvailable: a stream tool is installed and the sound server answers.
func LoopbackAvailable() bool {
	if usePwCat() {
		return true
	}
	if !have("pacat") || !have("pactl") {
		return false
	}
	_, err := run("pactl", "info")
	return err == nil
}

// StartLoopback captures what the default output plays as 48 kHz stereo PCM16 and calls onPCM with each 20 ms
// packet (a fresh slice); onPCM must not block.
func StartLoopback(onPCM func([]byte)) (Stream, error) {
	s, err := startStream(true, "", 48000, 2, true, onPCM)
	if err != nil {
		return nil, err
	}
	return s, nil
}
