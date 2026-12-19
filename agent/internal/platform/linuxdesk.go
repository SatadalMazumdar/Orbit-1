// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// Pure helpers of the Linux desktop integration (dnd_linux.go, theme_linux.go, clipfiles_linux.go,
// launcher_linux.go), kept free of build tags so every build tests them.

import (
	"math"
	"net/url"
	"strings"
	"time"
)

// gsettingsBool parses `gsettings get` output ("true\n", "false"); ok false for anything else.
func gsettingsBool(out string) (v, ok bool) {
	switch strings.TrimSpace(out) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// kdeDNDUntil reads Plasma's Do Not Disturb end ("Until" in plasmanotifyrc's [DoNotDisturb] group, a
// Qt date-time such as "2026,12,17,18,30,0" or ISO "2026-12-17T18:30:00"); ok false when there is none.
func kdeDNDUntil(rc string) (time.Time, bool) {
	group := ""
	for _, line := range strings.Split(rc, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			group = line[1 : len(line)-1]
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || group != "DoNotDisturb" || strings.TrimSpace(k) != "Until" {
			continue
		}
		v = strings.TrimSpace(v)
		if t, err := time.ParseInLocation("2006-01-02T15:04:05", v, time.Local); err == nil {
			return t, true
		}
		var n [6]int
		parts := strings.Split(v, ",")
		if len(parts) < 3 {
			return time.Time{}, false
		}
		for i := 0; i < len(parts) && i < 6; i++ {
			x, ok := atoiOK(strings.TrimSpace(parts[i]))
			if !ok {
				return time.Time{}, false
			}
			n[i] = x
		}
		return time.Date(n[0], time.Month(n[1]), n[2], n[3], n[4], n[5], 0, time.Local), true
	}
	return time.Time{}, false
}

func atoiOK(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// portalAccent turns the portal's org.freedesktop.appearance accent-color, three doubles in [0, 1], into 0xRRGGBB.
// A value outside [0, 1] means "no accent set" (the portal spec), ok false.
func portalAccent(r, g, b float64) (uint32, bool) {
	var out uint32
	for _, c := range []float64{r, g, b} {
		if math.IsNaN(c) || c < 0 || c > 1 {
			return 0, false
		}
		out = out<<8 | uint32(math.Round(c*255))
	}
	return out, true
}

// parseURIList reads a text/uri-list (RFC 2483: CRLF lines, # comments) or GNOME's x-special/gnome-copied-files
// ("copy" / "cut" first, then one URI per line) into local paths. Anything that isn't a file:// URI of this host is
// skipped.
func parseURIList(data string) []string {
	var out []string
	for i, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || (i == 0 && (line == "copy" || line == "cut")) {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || u.Path == "" {
			continue
		}
		out = append(out, u.Path)
	}
	return out
}

// uriList writes paths as a text/uri-list (CRLF, RFC 2483).
func uriList(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		if !strings.HasPrefix(p, "/") {
			continue
		}
		u := url.URL{Scheme: "file", Path: p}
		b.WriteString(u.String())
		b.WriteString("\r\n")
	}
	return b.String()
}

// shortcutTrigger turns a launcher preset id ("ctrl+alt+space", "super+shift+k") into the XDG shortcuts
// specification's trigger ("CTRL+ALT+space", "LOGO+SHIFT+k") that the GlobalShortcuts portal takes as
// preferred_trigger.
func shortcutTrigger(id string) string {
	parts := strings.Split(id, "+")
	for i, p := range parts {
		switch p {
		case "ctrl":
			parts[i] = "CTRL"
		case "alt":
			parts[i] = "ALT"
		case "shift":
			parts[i] = "SHIFT"
		case "super", "win", "meta":
			parts[i] = "LOGO"
		}
	}
	return strings.Join(parts, "+")
}
