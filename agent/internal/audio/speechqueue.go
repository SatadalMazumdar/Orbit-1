// SPDX-License-Identifier: GPL-3.0-or-later

package audio

import (
	"sync"
	"time"
)

// speechQueue holds whole sentences of PCM for a speech player (StartSpeech, macOS): unlike a stream's queue it never
// drops what is pushed, and it remembers when the last of it went to the device, so the player counts as busy until
// that last buffer has been heard.
type speechQueue struct {
	mu      sync.Mutex
	chunks  [][]byte
	off     int       // bytes of chunks[0] already played
	emptied time.Time // when the queue last ran dry while pulling
}

// speechTail is how long after the queue ran dry the device may still be playing its last buffers (Audio Queue
// holds three of 20 ms).
const speechTail = 100 * time.Millisecond

func (q *speechQueue) push(pcm []byte) {
	if len(pcm) == 0 {
		return
	}
	q.mu.Lock()
	q.chunks = append(q.chunks, pcm)
	q.mu.Unlock()
}

// pull fills dst with queued bytes and the rest with silence; it returns how many were real.
func (q *speechQueue) pull(dst []byte, now time.Time) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for n < len(dst) && len(q.chunks) > 0 {
		c := copy(dst[n:], q.chunks[0][q.off:])
		n += c
		if q.off += c; q.off == len(q.chunks[0]) {
			q.chunks[0] = nil
			q.chunks, q.off = q.chunks[1:], 0
			if len(q.chunks) == 0 {
				q.emptied = now
			}
		}
	}
	clear(dst[n:])
	return n
}

// busy: something queued is still to be heard.
func (q *speechQueue) busy(now time.Time) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.chunks) > 0 || now.Sub(q.emptied) < speechTail
}

// reset drops everything queued.
func (q *speechQueue) reset() {
	q.mu.Lock()
	q.chunks, q.off = nil, 0
	q.mu.Unlock()
}
