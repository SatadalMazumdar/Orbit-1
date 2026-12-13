// SPDX-License-Identifier: GPL-3.0-or-later

package onvif

// WS-Discovery: a Probe for NetworkVideoTransmitter sent to 239.255.255.250:3702; cameras answer with ProbeMatches
// naming their device service addresses. Only addresses on private networks are kept.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Found is a camera that answered the probe.
type Found struct {
	Host   string `json:"host"`   // the IP address
	Device string `json:"device"` // its device service address
	Name   string `json:"name,omitempty"`
}

func uuid4() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

const probe = `<?xml version="1.0" encoding="UTF-8"?>` +
	`<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing" ` +
	`xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl">` +
	`<e:Header><w:MessageID>uuid:%s</w:MessageID><w:To e:mustUnderstand="true">urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>` +
	`<w:Action e:mustUnderstand="true">http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action></e:Header>` +
	`<e:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></e:Body></e:Envelope>`

// Discover probes the network and collects answers until ctx ends.
func Discover(ctx context.Context) ([]Found, error) {
	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, err
	}
	defer pc.Close()
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702}
	msg := []byte(strings.Replace(probe, "%s", uuid4(), 1))
	for range 2 {
		pc.WriteTo(msg, dst)
	}
	stop := context.AfterFunc(ctx, func() { pc.SetReadDeadline(time.Now()) })
	defer stop()
	seen := map[string]Found{}
	buf := make([]byte, 16<<10)
	for {
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			break
		}
		for _, f := range parseProbeMatches(buf[:n]) {
			ua, _ := from.(*net.UDPAddr)
			if ua != nil && f.Host != ua.IP.String() {
				continue // an answer naming another host than the one that sent it
			}
			seen[f.Host] = f
		}
	}
	out := make([]Found, 0, len(seen))
	for _, f := range seen {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })
	return out, nil
}

func parseProbeMatches(b []byte) []Found {
	var env struct {
		Body struct {
			Matches []struct {
				XAddrs string `xml:"XAddrs"`
				Scopes string `xml:"Scopes"`
			} `xml:"ProbeMatches>ProbeMatch"`
		} `xml:"Body"`
	}
	if xml.Unmarshal(b, &env) != nil {
		return nil
	}
	var out []Found
	for _, m := range env.Body.Matches {
		name := ""
		for _, sc := range strings.Fields(m.Scopes) {
			if v, ok := strings.CutPrefix(sc, "onvif://www.onvif.org/name/"); ok {
				name, _ = url.PathUnescape(v)
			}
		}
		for _, x := range strings.Fields(m.XAddrs) {
			u, err := url.Parse(x)
			if err != nil || u.Scheme != "http" {
				continue
			}
			ip, err := netip.ParseAddr(u.Hostname())
			if err != nil || !ip.Is4() || !ip.IsPrivate() {
				continue
			}
			out = append(out, Found{Host: ip.String(), Device: u.String(), Name: name})
			break
		}
	}
	return out
}
