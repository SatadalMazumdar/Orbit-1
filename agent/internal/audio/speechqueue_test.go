// SPDX-License-Identifier: GPL-3.0-or-later

package audio

import (
	"bytes"
	"testing"
	"time"
)

func TestSpeechQueue(t *testing.T) {
	var q speechQueue
	t0 := time.Unix(1000, 0)
	if q.busy(t0) {
		t.Fatal("an empty queue is busy")
	}
	q.push([]byte{1, 2, 3})
	q.push(nil)
	q.push([]byte{4, 5})
	if !q.busy(t0) {
		t.Fatal("a queue with sound isn't busy")
	}
	dst := make([]byte, 4)
	if n := q.pull(dst, t0); n != 4 || !bytes.Equal(dst, []byte{1, 2, 3, 4}) {
		t.Fatalf("pull = %d %v", n, dst)
	}
	dst = []byte{9, 9, 9, 9}
	if n := q.pull(dst, t0); n != 1 || !bytes.Equal(dst, []byte{5, 0, 0, 0}) {
		t.Fatalf("second pull = %d %v", n, dst)
	}
	// the last buffers are still playing for a moment after the queue ran dry
	if !q.busy(t0.Add(50*time.Millisecond)) || q.busy(t0.Add(speechTail)) {
		t.Fatal("busy doesn't cover the device's last buffers")
	}
	// nothing is ever dropped, however much is queued; reset drops it all
	big := make([]byte, 10<<20)
	q.push(big)
	q.push([]byte{7})
	if n := q.pull(make([]byte, 4), t0); n != 4 {
		t.Fatalf("pull after a big push = %d", n)
	}
	q.reset()
	if n := q.pull(dst, t0); n != 0 || !bytes.Equal(dst, []byte{0, 0, 0, 0}) {
		t.Fatalf("pull after reset = %d %v", n, dst)
	}
}
