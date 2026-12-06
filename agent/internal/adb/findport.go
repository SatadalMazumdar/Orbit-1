// SPDX-License-Identifier: GPL-3.0-or-later

package adb

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// Finding the Wireless debugging port (PROTOCOL 24, v4.9.1). Android picks a new port every time Wireless debugging
// is turned on, and mDNS (adb's own way to find it) doesn't cross Tailscale. FindPort connects to the phone's TCP
// ports and asks each open one an adb question (a CNXN header); adbd answers STLS (Wireless debugging), AUTH or
// CNXN. Only the paired phone's own address is ever looked at, and nothing but that header is sent.

// adb wire commands (adb's protocol.txt).
const (
	aCNXN = 0x4e584e43
	aAUTH = 0x48545541
	aSTLS = 0x534c5453
)

// Ports looked at: unprivileged ones; Wireless debugging uses Linux's ephemeral range in practice, which goes first.
var (
	findLo, findHi = 1024, 65535
	findFirstLo    = 30000
	findWorkers    = 512
	findDial       = 1200 * time.Millisecond
	findAsk        = 1500 * time.Millisecond
)

// ErrNoPort: nothing on the phone answers like adb — Wireless debugging is off (Android turns it off when the phone
// leaves Wi-Fi).
var ErrNoPort = errors.New("Wireless debugging isn't on: on the phone, open Settings → Developer options → Wireless debugging and turn it on (the phone must be on Wi-Fi)")

// cnxn is adb's CNXN message from a host: version 0x01000001, max payload 256 KB, "host::\x00".
func cnxn() []byte {
	payload := []byte("host::\x00")
	b := make([]byte, 24, 24+len(payload))
	binary.LittleEndian.PutUint32(b[0:], aCNXN)
	binary.LittleEndian.PutUint32(b[4:], 0x01000001)
	binary.LittleEndian.PutUint32(b[8:], 256<<10)
	binary.LittleEndian.PutUint32(b[12:], uint32(len(payload)))
	var sum uint32
	for _, c := range payload {
		sum += uint32(c)
	}
	binary.LittleEndian.PutUint32(b[16:], sum)
	binary.LittleEndian.PutUint32(b[20:], aCNXN^0xffffffff)
	return append(b, payload...)
}

// IsADBReply: a 24-byte adb header that adbd sends back to a CNXN.
func IsADBReply(h []byte) bool {
	if len(h) < 24 {
		return false
	}
	cmd, magic := binary.LittleEndian.Uint32(h[0:]), binary.LittleEndian.Uint32(h[20:])
	return magic == cmd^0xffffffff && (cmd == aSTLS || cmd == aAUTH || cmd == aCNXN)
}

// askADB: does the service at addr answer like adb?
func askADB(ctx context.Context, d net.Dialer, addr string) bool {
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(findAsk))
	if _, err := c.Write(cnxn()); err != nil {
		return false
	}
	h := make([]byte, 24)
	_, err = io.ReadFull(c, h)
	return err == nil && IsADBReply(h)
}

// FindPort returns the port of Wireless debugging at host (an IP address), ErrNoPort when there's none, ctx's error
// when it ends first.
func FindPort(parent context.Context, host string) (int, error) {
	a, err := netip.ParseAddr(host)
	if err != nil || a.Zone() != "" || a.IsUnspecified() {
		return 0, errors.New("the phone has no usable IP address")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	ports := make(chan int)
	go func() {
		defer close(ports)
		order := func(lo, hi int) bool {
			for p := lo; p <= hi; p++ {
				select {
				case ports <- p:
				case <-ctx.Done():
					return false
				}
			}
			return true
		}
		if order(findFirstLo, findHi) {
			order(findLo, findFirstLo-1)
		}
	}()
	var (
		mu    sync.Mutex
		found int
		wg    sync.WaitGroup
	)
	d := net.Dialer{Timeout: findDial}
	ip := a.Unmap().String()
	for range findWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range ports {
				if askADB(ctx, d, net.JoinHostPort(ip, strconv.Itoa(p))) {
					mu.Lock()
					if found == 0 {
						found = p
					}
					mu.Unlock()
					cancel()
					return
				}
			}
		}()
	}
	wg.Wait()
	if found != 0 {
		return found, nil
	}
	if err := parent.Err(); err != nil {
		return 0, err
	}
	return 0, ErrNoPort
}
