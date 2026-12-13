// SPDX-License-Identifier: GPL-3.0-or-later

package onvif

import (
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// DigestAuth answers an HTTP / RTSP Digest challenge (RFC 2617, MD5, qop auth or none) with an Authorization value.
func DigestAuth(challenge, user, pass, method, uri string) string {
	p := ParseChallenge(challenge)
	realm, nonce, qop, opaque := p["realm"], p["nonce"], p["qop"], p["opaque"]
	h := func(s string) string { x := md5.Sum([]byte(s)); return hex.EncodeToString(x[:]) }
	ha1 := h(user + ":" + realm + ":" + pass)
	ha2 := h(method + ":" + uri)
	out := `Digest username="` + quote(user) + `", realm="` + quote(realm) + `", nonce="` + quote(nonce) + `", uri="` + quote(uri) + `"`
	if strings.Contains(qop, "auth") {
		cb := make([]byte, 8)
		rand.Read(cb)
		cnonce, nc := hex.EncodeToString(cb), "00000001"
		out += `, qop=auth, nc=` + nc + `, cnonce="` + cnonce + `", response="` + h(ha1+":"+nonce+":"+nc+":"+cnonce+":auth:"+ha2) + `"`
	} else {
		out += `, response="` + h(ha1+":"+nonce+":"+ha2) + `"`
	}
	if opaque != "" {
		out += `, opaque="` + quote(opaque) + `"`
	}
	if a := p["algorithm"]; a != "" {
		out += `, algorithm=` + a
	}
	return out
}

func quote(s string) string { return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) }

// ParseChallenge reads the key="value" pairs of a WWW-Authenticate header (the scheme first is skipped).
func ParseChallenge(h string) map[string]string {
	out := map[string]string{}
	if i := strings.IndexByte(h, ' '); i >= 0 {
		h = h[i+1:]
	}
	for len(h) > 0 {
		h = strings.TrimLeft(h, " ,")
		eq := strings.IndexByte(h, '=')
		if eq < 0 {
			break
		}
		k := strings.ToLower(strings.TrimSpace(h[:eq]))
		h = h[eq+1:]
		var v string
		if strings.HasPrefix(h, `"`) {
			h = h[1:]
			var b strings.Builder
			for len(h) > 0 && h[0] != '"' {
				if h[0] == '\\' && len(h) > 1 {
					h = h[1:]
				}
				b.WriteByte(h[0])
				h = h[1:]
			}
			if len(h) > 0 {
				h = h[1:]
			}
			v = b.String()
		} else {
			end := strings.IndexByte(h, ',')
			if end < 0 {
				end = len(h)
			}
			v, h = strings.TrimSpace(h[:end]), h[end:]
		}
		out[k] = v
	}
	return out
}
