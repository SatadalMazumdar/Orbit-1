// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"orbit/internal/platform"
)

// Orbit Extensions (docs/EXTENSIONS.md): other programs on this PC that the user allowed to put notifications, island
// cards and commands into Orbit. Orbit runs none of them: each one runs by itself and connects (the "service" kind of
// 4.2–4.7; the "process" kind, which Orbit started, is gone). Tokens are never sent to the dashboard or other devices
// (publicConfig drops the whole list).

// ExtService is the one extension kind: the program runs by itself and got its token through the connect flow or
// "Add manually".
const ExtService = "service"

// Extension permissions (EXTENSIONS 3), in display order.
const (
	ExtPermNotify    = "notify"
	ExtPermBroadcast = "broadcast" // with notify: POST /api/x/v1/notify {"devices":"all"} reaches every paired device
	ExtPermIsland    = "island"
	ExtPermCommands  = "commands"
	ExtPermDevices   = "devices"
)

// ExtPerms are the permissions this Orbit knows; unknown names (and the 4.7 "panel", "notes", "notes_write") are
// ignored.
var ExtPerms = []string{ExtPermNotify, ExtPermBroadcast, ExtPermIsland, ExtPermCommands, ExtPermDevices}

// Extensions is config.json's "extensions" list. A list that isn't one, or an entry that can't be read, is dropped
// rather than failing the whole config (4.8–5.0 dropped the key and wrote nothing there).
type Extensions []Extension

func (l *Extensions) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	*l = nil
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	for _, r := range raw {
		var e Extension
		if json.Unmarshal(r, &e) == nil {
			*l = append(*l, e)
		}
	}
	return nil
}

// MaxExtensions caps the installed extensions.
const MaxExtensions = 32

// Extension is one installed extension. Token is the SHA-256 hex of its token.
type Extension struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Enabled     bool      `json:"enabled"`
	Manifest    Manifest  `json:"manifest"`
	Permissions []string  `json:"permissions"` // granted (a subset of Manifest.Permissions)
	Token       string    `json:"token"`
	AddedAt     time.Time `json:"addedAt"`
}

// Manifest is orbit-extension.json (EXTENSIONS 2).
type Manifest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version,omitempty"`
	Description string   `json:"description,omitempty"`
	Author      string   `json:"author,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	Permissions []string `json:"permissions"`
	Open        string   `json:"open,omitempty"`
	// Run is only read to refuse it: Orbit starts no extension programs (it did for 4.2–4.7's "process" kind).
	Run json.RawMessage `json:"run,omitempty"`
}

// Has reports whether the extension was granted perm.
func (e Extension) Has(perm string) bool { return slices.Contains(e.Permissions, perm) }

// Extension finds an installed extension by id.
func (c Config) Extension(id string) (Extension, bool) {
	for _, e := range c.Extensions {
		if e.ID == id {
			return e, true
		}
	}
	return Extension{}, false
}

var (
	extIDRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{2,63}$`)
	iconRe   = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	dataIcon = regexp.MustCompile(`^data:image/(png|svg\+xml);base64,[A-Za-z0-9+/]+=*$`)
)

// Manifest limits.
const (
	maxIconData = 64 << 10 // a data: icon's decoded size
	maxLink     = 2048
)

// ErrManifestRun refuses a manifest with "run".
var ErrManifestRun = errors.New("run is not supported: Orbit starts no extension programs; run yours yourself and connect (docs/EXTENSIONS.md)")

// ValidExtensionID: 3–64 characters [a-z0-9][a-z0-9.-]*, not reserved: "orbit.*" and "orbit-mcp" are Orbit's own, and
// an agent machine's id ("ra-…", PROTOCOL 46) would mix their notifications up.
func ValidExtensionID(id string) error {
	if !extIDRe.MatchString(id) {
		return errors.New(`id must be 3–64 characters of a–z, 0–9, "." and "-", starting with a letter or digit`)
	}
	if strings.HasPrefix(id, "orbit.") || id == "orbit-mcp" || ValidRemoteAgentID(id) {
		return fmt.Errorf("id %q is reserved", id)
	}
	return nil
}

// ValidIconName: a dashboard icon name.
func ValidIconName(s string) bool { return iconRe.MatchString(s) }

// IconData: a PNG or SVG data: URI of at most 64 KB.
func IconData(s string) bool {
	return len(s) <= maxIconData*4/3+64 && dataIcon.MatchString(s)
}

// NormalizeManifest validates m and returns it cleaned: display strings made safe and cut, unknown and repeated
// permissions dropped, an unusable icon replaced by "puzzle". An error names the field that can't be used; a
// manifest with run is refused (ErrManifestRun).
func NormalizeManifest(m Manifest) (Manifest, error) {
	if len(m.Run) > 0 && string(m.Run) != "null" {
		return m, ErrManifestRun
	}
	if err := ValidExtensionID(m.ID); err != nil {
		return m, err
	}
	out := Manifest{ID: m.ID}
	if out.Name = platform.CleanDisplay(m.Name, 40); out.Name == "" {
		return m, errors.New("name is required")
	}
	out.Version = platform.CleanDisplay(m.Version, 32)
	out.Description = platform.CleanDisplay(m.Description, 200)
	out.Author = platform.CleanDisplay(m.Author, 60)
	if h := strings.TrimSpace(m.Homepage); h != "" {
		if !httpsLink(h) {
			return m, errors.New("homepage must be an https:// link")
		}
		out.Homepage = h
	}
	if o := strings.TrimSpace(m.Open); o != "" {
		if !ExtOpenLink(o) {
			return m, errors.New("open must be http://127.0.0.1:<port>, http://localhost:<port> or an https:// link")
		}
		out.Open = o
	}
	switch ic := strings.TrimSpace(m.Icon); {
	case ValidIconName(ic), IconData(ic):
		out.Icon = ic
	default:
		out.Icon = "puzzle"
	}
	out.Permissions = []string{}
	for _, p := range ExtPerms { // known ones, in display order
		if slices.Contains(m.Permissions, p) {
			out.Permissions = append(out.Permissions, p)
		}
	}
	return out, nil
}

// ExtOpenLink: a link Orbit may open for an extension (its manifest's "open"): http://127.0.0.1:<port>,
// http://localhost:<port> or https://.
func ExtOpenLink(s string) bool { return httpsLink(s) || loopbackLink(s) }

func httpsLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && len(s) <= maxLink && u.Scheme == "https" && u.Host != "" && u.User == nil &&
		!strings.ContainsAny(s, " \t\r\n")
}

func loopbackLink(s string) bool {
	u, err := url.Parse(s)
	if err != nil || len(s) > maxLink || u.Scheme != "http" || u.User != nil || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	h := u.Hostname()
	p, err := strconv.Atoi(u.Port())
	return (h == "127.0.0.1" || strings.EqualFold(h, "localhost")) && err == nil && p > 0 && p < 65536
}

// fixExtensions drops unusable entries (bad manifest, a 4.2–4.7 "process" extension, duplicate id, more than
// MaxExtensions; Orbit MCP's 4.7 entry, which migrateAgentLink took over) and keeps granted permissions within the
// asked ones; reports whether anything changed.
func (c *Config) fixExtensions() (changed bool) {
	if len(c.Extensions) == 0 {
		changed = c.Extensions != nil
		c.Extensions = nil
		return changed
	}
	out := make([]Extension, 0, len(c.Extensions))
	for _, e := range c.Extensions {
		m, err := NormalizeManifest(e.Manifest)
		ok := err == nil && m.ID == e.ID && e.Kind == ExtService && len(e.Token) == 64 && len(out) < MaxExtensions &&
			!slices.ContainsFunc(out, func(o Extension) bool { return o.ID == e.ID })
		if !ok {
			changed = true
			continue
		}
		perms := []string{}
		for _, p := range m.Permissions {
			if slices.Contains(e.Permissions, p) {
				perms = append(perms, p)
			}
		}
		if !slices.Equal(perms, e.Permissions) || !slices.Equal(m.Permissions, e.Manifest.Permissions) {
			changed = true
		}
		e.Manifest, e.Permissions = m, perms
		out = append(out, e)
	}
	if len(out) == 0 {
		out = nil
	}
	c.Extensions = out
	return changed
}

// CloneExtensions deep-copies a list.
func CloneExtensions(in Extensions) Extensions {
	if in == nil {
		return nil
	}
	out := make(Extensions, len(in))
	for i, e := range in {
		e.Permissions = slices.Clone(e.Permissions)
		e.Manifest.Permissions = slices.Clone(e.Manifest.Permissions)
		e.Manifest.Run = nil
		out[i] = e
	}
	return out
}
