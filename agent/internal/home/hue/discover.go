// SPDX-License-Identifier: GPL-3.0-or-later

package hue

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// Found is a bridge seen on the network.
type Found struct {
	ID   string `json:"id,omitempty"` // bridge id (16 hex digits) when known
	Host string `json:"host"`         // its IP address
	Name string `json:"name,omitempty"`
	Via  string `json:"via"` // mdns | cloud
}

// ---- mDNS: _hue._tcp.local ----

const hueService = "_hue._tcp.local."

// mdnsQuery is a DNS query for PTR _hue._tcp.local with the "unicast response" bit.
func mdnsQuery() []byte {
	b := make([]byte, 12, 64) // id 0, flags 0, 1 question
	binary.BigEndian.PutUint16(b[4:], 1)
	for _, label := range strings.Split(strings.TrimSuffix(hueService, "."), ".") {
		b = append(b, byte(len(label)))
		b = append(b, label...)
	}
	b = append(b, 0, 0, 12, 0x80, 1) // type PTR, class IN with the QU bit
	return b
}

// readName reads a (possibly compressed) DNS name at off; it returns the name and the offset after it.
func readName(msg []byte, off int) (string, int, error) {
	var labels []string
	next := -1
	for jumps := 0; ; {
		if off >= len(msg) {
			return "", 0, errors.New("short name")
		}
		n := int(msg[off])
		switch {
		case n == 0:
			off++
			if next < 0 {
				next = off
			}
			return strings.Join(labels, ".") + ".", next, nil
		case n&0xC0 == 0xC0:
			if off+1 >= len(msg) || jumps > 10 {
				return "", 0, errors.New("bad pointer")
			}
			if next < 0 {
				next = off + 2
			}
			off = int(binary.BigEndian.Uint16(msg[off:]) & 0x3FFF)
			jumps++
		default:
			if off+1+n > len(msg) {
				return "", 0, errors.New("short label")
			}
			labels = append(labels, string(msg[off+1:off+1+n]))
			off += 1 + n
		}
	}
}

// parseMDNS reads one mDNS answer: whether it is about Hue, the IPv4 addresses in it and the instance's id ("bridgeid"
// in its TXT record) and name.
func parseMDNS(msg []byte) (hue bool, ips []netip.Addr, id, name string) {
	if len(msg) < 12 {
		return false, nil, "", ""
	}
	qd, rr := int(binary.BigEndian.Uint16(msg[4:])), 0
	for _, i := range []int{6, 8, 10} {
		rr += int(binary.BigEndian.Uint16(msg[i:]))
	}
	off := 12
	for range qd {
		_, o, err := readName(msg, off)
		if err != nil {
			return false, nil, "", ""
		}
		off = o + 4
	}
	for range rr {
		nm, o, err := readName(msg, off)
		if err != nil || o+10 > len(msg) {
			return hue, ips, id, name
		}
		typ := binary.BigEndian.Uint16(msg[o:])
		dl := int(binary.BigEndian.Uint16(msg[o+8:]))
		data := o + 10
		if data+dl > len(msg) {
			return hue, ips, id, name
		}
		lower := strings.ToLower(nm)
		switch typ {
		case 12: // PTR
			if lower == hueService {
				hue = true
				if inst, _, err := readName(msg, data); err == nil && name == "" {
					name = strings.TrimSuffix(strings.TrimSuffix(inst, "."+hueService), ".")
				}
			}
		case 1: // A
			if dl == 4 {
				ips = append(ips, netip.AddrFrom4([4]byte(msg[data:data+4])))
			}
		case 16: // TXT
			if strings.HasSuffix(lower, "."+hueService) {
				hue = true
				for p := data; p < data+dl; {
					l := int(msg[p])
					if p+1+l > data+dl {
						break
					}
					if k, v, ok := strings.Cut(string(msg[p+1:p+1+l]), "="); ok && strings.EqualFold(k, "bridgeid") {
						id = strings.ToUpper(v)
					}
					p += 1 + l
				}
			}
		}
		off = data + dl
	}
	return hue, ips, id, name
}

// DiscoverMDNS asks the home network for Hue bridges (_hue._tcp) and collects answers until ctx ends.
func DiscoverMDNS(ctx context.Context) ([]Found, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	group := &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}
	q := mdnsQuery()
	if _, err := conn.WriteToUDP(q, group); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.SetReadDeadline(time.Now()) })
	defer stop()
	resent := false
	var out []Found
	seen := map[string]bool{}
	buf := make([]byte, 9000)
	for {
		if !resent {
			conn.SetReadDeadline(time.Now().Add(time.Second))
		}
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return out, nil
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() && !resent { // one more question, for slow bridges
				resent = true
				conn.WriteToUDP(q, group)
				conn.SetReadDeadline(time.Time{})
				continue
			}
			return out, nil
		}
		hue, ips, id, name := parseMDNS(buf[:n])
		if !hue {
			continue
		}
		if len(ips) == 0 && from != nil {
			if a, ok := netip.AddrFromSlice(from.IP.To4()); ok {
				ips = []netip.Addr{a}
			}
		}
		for _, ip := range ips {
			if seen[ip.String()] {
				continue
			}
			seen[ip.String()] = true
			out = append(out, Found{ID: id, Host: ip.String(), Name: name, Via: "mdns"})
		}
	}
}

// ---- Signify's discovery service (a cloud call: the bridge reports its LAN address there) ----

// CloudURL is Signify's discovery service.
var CloudURL = "https://discovery.meethue.com/"

// DiscoverCloud asks Signify's discovery service which bridges share this network's public address. It sends
// nothing but the request itself.
func DiscoverCloud(ctx context.Context, client *http.Client) ([]Found, error) {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CloudURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("the Hue discovery service answered " + resp.Status)
	}
	var list []struct {
		ID   string `json:"id"`
		IP   string `json:"internalipaddress"`
		Port int    `json:"port"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&list); err != nil {
		return nil, err
	}
	var out []Found
	for _, b := range list {
		a, err := netip.ParseAddr(b.IP)
		if err != nil {
			continue
		}
		host := a.String()
		if b.Port > 0 && b.Port != 443 && b.Port < 65536 {
			host = netip.AddrPortFrom(a, uint16(b.Port)).String()
		}
		id := strings.ToUpper(b.ID)
		if len(id) != 16 {
			id = ""
		}
		out = append(out, Found{ID: id, Host: host, Via: "cloud"})
		if len(out) == 16 {
			break
		}
	}
	return out, nil
}
