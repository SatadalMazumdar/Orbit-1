// SPDX-License-Identifier: GPL-3.0-or-later

package tuya

// LAN discovery: Tuya devices broadcast who they are every few seconds. 3.1 devices send plain JSON in a 55AA frame
// to UDP 6666; 3.3 and 3.4 devices send it AES-ECB encrypted with the fixed key MD5("yGAdlopoPVldABfn") to 6667;
// 3.5 devices send a 6699 frame (AES-GCM, the same key) to 7000. The JSON says
// {"ip":"192.168.1.20","gwId":"<device id>","active":2,"encrypt":true,"productKey":"…","version":"3.3"}.
// Orbit listens for a few seconds when the user asks it to look for devices; nothing is sent.

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

// Found is one device heard on the network.
type Found struct {
	ID      string `json:"id"`
	IP      string `json:"ip"`
	Version string `json:"version"`
	Product string `json:"productKey,omitempty"`
}

var udpKey = func() []byte { s := md5.Sum([]byte("yGAdlopoPVldABfn")); return s[:] }()

// ParseBroadcast reads one broadcast packet (any of the three kinds).
func ParseBroadcast(b []byte) (Found, bool) {
	var plain []byte
	if f, n, err := DecodeGCM(b, udpKey); err == nil && n > 0 {
		plain = f.Payload
	} else if f, n, err := Decode(b, nil); err == nil && n > 0 {
		plain = f.Payload
		if len(plain) > 0 && plain[0] != '{' {
			if p, err := ECBDecrypt(udpKey, plain); err == nil {
				plain = p
			} else {
				return Found{}, false
			}
		}
	} else {
		return Found{}, false
	}
	var m struct {
		IP      string `json:"ip"`
		GwID    string `json:"gwId"`
		Version string `json:"version"`
		Product string `json:"productKey"`
	}
	if json.Unmarshal(plain, &m) != nil || m.GwID == "" || net.ParseIP(m.IP) == nil {
		return Found{}, false
	}
	return Found{ID: m.GwID, IP: m.IP, Version: m.Version, Product: m.Product}, true
}

// Discover listens on the broadcast ports until ctx ends and returns every device heard, by id. A port another
// program holds is skipped; when none can be opened it is an error.
func Discover(ctx context.Context) (map[string]Found, error) {
	var (
		mu     sync.Mutex
		found  = map[string]Found{}
		wg     sync.WaitGroup
		opened int
	)
	for _, port := range []string{"6666", "6667", "7000"} {
		pc, err := net.ListenPacket("udp4", ":"+port)
		if err != nil {
			continue
		}
		opened++
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer pc.Close()
			stop := context.AfterFunc(ctx, func() { pc.SetReadDeadline(time.Now()) })
			defer stop()
			buf := make([]byte, 4096)
			for {
				n, _, err := pc.ReadFrom(buf)
				if err != nil {
					return
				}
				if f, ok := ParseBroadcast(buf[:n]); ok {
					mu.Lock()
					found[f.ID] = f
					mu.Unlock()
				}
			}
		}()
	}
	if opened == 0 {
		return nil, errors.New("can't listen for Tuya devices: UDP ports 6666, 6667 and 7000 are taken by another program")
	}
	wg.Wait()
	return found, nil
}

// ValidVersion reports whether v is a protocol version spoken here.
func ValidVersion(v string) bool { return validVersion(strings.TrimSpace(v)) }
