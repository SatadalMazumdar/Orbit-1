// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"encoding/binary"

	"orbit/internal/audio"
)

// The natural voice's playback on a Mac: an Audio Queue on the default output (audio.StartSpeech), each sentence
// queued in full behind the last.

type macOut struct{ o *audio.SpeechOut }

func openDevice(rate int) (player, error) {
	o, err := audio.StartSpeech(rate)
	if err != nil {
		return nil, err
	}
	return macOut{o}, nil
}

func (m macOut) Play(pcm []int16) error {
	b := make([]byte, 2*len(pcm))
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
	}
	m.o.Play(b)
	return nil
}

func (m macOut) Busy() bool { return m.o.Busy() }
func (m macOut) Reset()     { m.o.Reset() }
func (m macOut) Close()     { m.o.Close() }
