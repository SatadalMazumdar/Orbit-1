// SPDX-License-Identifier: GPL-3.0-or-later

package audio

import (
	"errors"
	"fmt"
	"time"
)

// SpeechOut plays sentences read aloud (speak's natural voice) on the Mac's default output through an Audio Queue:
// 16-bit mono at the voice's rate, every sentence queued in full behind the last (nothing is dropped, unlike
// StartRender's stream). Nothing here changes the volume or any other audio setting.
type SpeechOut struct {
	s *aqStream
	q *speechQueue
}

// StartSpeech opens the default output for 16-bit mono at rate.
func StartSpeech(rate int) (*SpeechOut, error) {
	if rate < 8000 || rate > 192000 {
		return nil, errors.New("audio: unsupported speech rate")
	}
	q := &speechQueue{}
	s := &aqStream{talk: q}
	if err := aqStart(s, pcm16Format(rate, 1), false, aqBufs, uint32(bytesFor(aqBuf, rate, 1))); err != nil {
		return nil, fmt.Errorf("audio: speech: %w", err)
	}
	return &SpeechOut{s: s, q: q}, nil
}

// Play queues PCM16LE mono behind what is queued.
func (o *SpeechOut) Play(pcm []byte) { o.q.push(pcm) }

// Busy reports whether something queued is still to be heard.
func (o *SpeechOut) Busy() bool { return o.q.busy(time.Now()) }

// Reset drops everything queued (what the device already holds, at most 60 ms, still plays).
func (o *SpeechOut) Reset() { o.q.reset() }

// Close lets go of the device.
func (o *SpeechOut) Close() { o.s.Stop() }
