// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin && !linux

package voice

// The natural voice runs on Windows, macOS and Linux only.

const NaturalSpeakers = 10

type TTS struct{}

func LoadTTS(p Paths) (*TTS, error) { return nil, errUnsupported }
func (t *TTS) SampleRate() int      { return 0 }
func (t *TTS) Generate(text string, sid int, speed float32) ([]float32, error) {
	return nil, errUnsupported
}
func (t *TTS) Close() {}
