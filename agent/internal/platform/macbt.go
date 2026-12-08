// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// Pure parts of the Mac's Bluetooth link (rfcomm_darwin.go), so the tests run on any OS.

import (
	"encoding/hex"
	"errors"
	"strings"
	"sync"
)

// sdpUUID128 is a 128-bit service UUID ("4f726269-742d-…") as the 16 big-endian bytes an SDP record holds.
func sdpUUID128(s string) ([]byte, error) {
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != 16 {
		return nil, errors.New("bluetooth: bad service UUID")
	}
	return b, nil
}

// btColon is a Bluetooth address in any of macOS's spellings ("ac-12-34-56-78-9a") as Orbit writes it
// ("AC:12:34:56:78:9A"); "" when it isn't one.
func btColon(addr string) string {
	id := strings.TrimPrefix(btAddrID(addr), "bt:")
	if id == "" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < 12; i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(id[i : i+2])
	}
	return b.String()
}

// btPhoneClass: a Class of Device whose major class is phone (like Windows' bonded phones).
func btPhoneClass(cod int64) bool { return (cod>>8)&0x1F == 2 }

// btInbox carries what a Bluetooth link received to the HTTP side: the radio's callbacks push (never blocking),
// a goroutine pops into the pipe. It holds at most max bytes; more means the HTTP side stopped reading, and the
// link is closed rather than grow without end.
type btInbox struct {
	mu     sync.Mutex
	cond   *sync.Cond
	buf    []byte
	max    int
	closed bool
}

func newBTInbox(max int) *btInbox {
	b := &btInbox{max: max}
	b.cond = sync.NewCond(&b.mu)
	return b
}

// push adds p; false = over the limit (or closed): the link should close.
func (b *btInbox) push(p []byte) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || len(b.buf)+len(p) > b.max {
		return false
	}
	b.buf = append(b.buf, p...)
	b.cond.Signal()
	return true
}

// pop waits for bytes and takes them all; nil once closed and empty.
func (b *btInbox) pop() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.buf) == 0 && !b.closed {
		b.cond.Wait()
	}
	p := b.buf
	b.buf = nil
	return p
}

// close ends the inbox: pop returns what is left, then nil.
func (b *btInbox) close() {
	b.mu.Lock()
	b.closed = true
	b.cond.Broadcast()
	b.mu.Unlock()
}
