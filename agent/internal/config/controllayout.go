// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// ControlLayout is the control screen's layout (PROTOCOL 55.2): how it looks, what is on it and how it alerts. The
// dashboard makes and checks it (web/ui/src/lib/controllayout.ts, Layout, migrateLayout and checkLayout); the agent
// reads it the same way (UnmarshalJSON: fields left out take the default, an older version is brought up to date)
// and holds it to the same rules (Valid), so a file that the dashboard refuses can't be stored here either. Both
// sides run test/controllayout.fixture.json.
type ControlLayout struct {
	Version  int                   `json:"version"` // ControlLayoutVersion, always when written
	Name     string                `json:"name"`
	Theme    string                `json:"theme"`    // one of ControlThemes; "orbit" follows the Orbit window's colours
	Colors   map[string]string     `json:"colors"`   // single colours over the theme ("#rrggbb"), ControlColorKeys
	Glow     bool                  `json:"glow"`     // the page takes the colour of the art that plays
	Density  string                `json:"density"`  // one of ControlDensities: how large everything is drawn
	Columns  []ControlColumn       `json:"columns"`  // 1 to MaxControlColumns, left to right
	Portrait []string              `json:"portrait"` // a display taller than wide: the blocks top to bottom; empty: from the columns
	Idle     ControlLayoutIdle     `json:"idle"`
	Takeover ControlLayoutTakeover `json:"takeover"`
	Clock    ControlLayoutClock    `json:"clock"`
	Alerts   ControlAlerts         `json:"alerts"`
	Desk     ControlLayoutDesk     `json:"desk"`

	bad error // what was wrong when it was read (UnmarshalJSON); Valid reports it first
}

// ControlColumn is one column: its share of the display's width and its blocks, top to bottom.
type ControlColumn struct {
	Width  float64  `json:"width"`
	Blocks []string `json:"blocks"`
}

// ControlLayoutIdle: After is the seconds without a touch or the pointer until only the clock shows (0 never).
type ControlLayoutIdle struct {
	After int `json:"after"`
}

// ControlLayoutTakeover is what may take the whole screen; Seconds is how long a new notification stays.
type ControlLayoutTakeover struct {
	Calls         bool `json:"calls"`
	Agents        bool `json:"agents"`
	Notifications bool `json:"notifications"`
	Seconds       int  `json:"seconds"`
}

// ControlLayoutClock: Hour12 nil is as this PC's region has it; Style is one of ControlClockStyles ("theme": as the
// theme has it).
type ControlLayoutClock struct {
	Seconds bool   `json:"seconds"`
	Hour12  *bool  `json:"hour12"`
	Style   string `json:"style"`
}

// ControlLayoutDesk is the desk clock (controldesk.ts): On, the clock fills the screen with a few quiet lines
// around it (a display under 800 × 480 shows it either way). Night is the hours it dims, From (inclusive) to To
// (exclusive), whole hours 0 to 23; the same hour twice never dims.
type ControlLayoutDesk struct {
	On    bool             `json:"on"`
	Night ControlDeskNight `json:"night"`
}

// ControlDeskNight: the desk clock's night hours.
type ControlDeskNight struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// ControlAlerts is how the screen alerts, per level (done, turn, caution, urgent): the light around the display's
// edges and the sound. Film is film mode (only urgent makes a sound, the edges are dimmer), one of ControlFilmModes:
// "auto" while something is full screen on this PC.
type ControlAlerts struct {
	Edge  ControlAlertEdge  `json:"edge"`
	Sound ControlAlertSound `json:"sound"`
	Film  string            `json:"film"`
}

// ControlAlertEdge: the light around the edges per level; Size is one of ControlEdgeSizes.
type ControlAlertEdge struct {
	Done    bool   `json:"done"`
	Turn    bool   `json:"turn"`
	Caution bool   `json:"caution"`
	Urgent  bool   `json:"urgent"`
	Size    string `json:"size"`
}

// ControlAlertSound: the sound per level; Set is one of ControlSoundSets, Volume 0 to 100.
type ControlAlertSound struct {
	Done    bool   `json:"done"`
	Turn    bool   `json:"turn"`
	Caution bool   `json:"caution"`
	Urgent  bool   `json:"urgent"`
	Set     string `json:"set"`
	Volume  int    `json:"volume"`
}

// The layout's limits and lists, as in controllayout.ts (the lists' order is the one error texts name them in).
const (
	ControlLayoutVersion = 2
	MaxControlColumns    = 4
	MaxControlName       = 64 // UTF-16 units, as JavaScript counts
	MaxControlIdle       = 86400
	MinControlStay       = 3
	MaxControlStay       = 60
)

var (
	ControlBlocks      = []string{"agents", "clock", "status", "media", "volume", "shortcuts", "home", "voice", "phones", "notifications"}
	ControlColorKeys   = []string{"bg", "surface", "text", "muted", "accent", "accentText"}
	ControlThemes      = []string{"orbit", "graphite", "midnight", "aurora", "ember", "violet", "forest", "glass", "terminal", "dots", "flip", "night", "paper"}
	ControlDensities   = []string{"compact", "comfortable", "roomy"}
	ControlClockStyles = []string{"theme", "digital", "thin", "mono", "dots", "flip"}
	ControlEdgeSizes   = []string{"thin", "medium", "wide"}
	ControlSoundSets   = []string{"mallet", "arcade", "glass"}
	ControlFilmModes   = []string{"auto", "on", "off"}
	controlHex         = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// DefaultControlLayout is controllayout.ts defaultLayout(): what a layout has where it says nothing.
func DefaultControlLayout() ControlLayout {
	return ControlLayout{
		Version: ControlLayoutVersion, Theme: "orbit", Colors: map[string]string{}, Glow: true, Density: "comfortable",
		Columns: []ControlColumn{
			{Width: 46, Blocks: []string{"agents", "media"}},
			{Width: 34, Blocks: []string{"shortcuts", "home"}},
			{Width: 20, Blocks: []string{"voice", "volume", "phones", "notifications"}},
		},
		Portrait: []string{},
		Idle:     ControlLayoutIdle{After: 60},
		Takeover: ControlLayoutTakeover{Calls: true, Agents: true, Notifications: true, Seconds: 8},
		Clock:    ControlLayoutClock{Style: "theme"},
		Alerts: ControlAlerts{
			Edge:  ControlAlertEdge{Done: true, Turn: true, Caution: true, Urgent: true, Size: "medium"},
			Sound: ControlAlertSound{Done: true, Turn: true, Caution: true, Urgent: true, Set: "mallet", Volume: 40},
			Film:  "auto",
		},
		Desk: ControlLayoutDesk{Night: ControlDeskNight{From: 22, To: 7}},
	}
}

// controlV1Columns are the columns of the first layout (version 1's default), controllayout.ts V1_COLUMNS: a stored
// layout that still has them moves to today's.
var controlV1Columns = []ControlColumn{
	{Width: 20, Blocks: []string{"clock", "status", "media", "volume"}},
	{Width: 36, Blocks: []string{"shortcuts", "home"}},
	{Width: 21, Blocks: []string{"voice", "phones", "notifications"}},
}

// Valid reports the first thing wrong with l, named as the dashboard names it ("columns[1].blocks[2]: …"), in the
// order checkLayout looks. A layout that couldn't be read (a field of the wrong kind) reports that first.
func (l *ControlLayout) Valid() error {
	if l.bad != nil {
		return l.bad
	}
	bad := func(f string, a ...any) error { return fmt.Errorf(f, a...) }
	oneOf := func(field string, list []string, v string) error {
		if slices.Contains(list, v) {
			return nil
		}
		return bad("%s: one of %s", field, strings.Join(list, ", "))
	}
	if !controlNameOK(l.Name) {
		return bad("name: text of at most %d characters", MaxControlName)
	}
	if err := oneOf("theme", ControlThemes, l.Theme); err != nil {
		return err
	}
	for _, k := range slices.Sorted(maps.Keys(l.Colors)) {
		if !slices.Contains(ControlColorKeys, k) {
			return bad("colors.%s: not a colour of the screen (%s)", k, strings.Join(ControlColorKeys, ", "))
		}
		if !controlHex.MatchString(l.Colors[k]) {
			return bad(`colors.%s: a colour like "#1a2b3c"`, k)
		}
	}
	if err := oneOf("density", ControlDensities, l.Density); err != nil {
		return err
	}
	if len(l.Columns) == 0 || len(l.Columns) > MaxControlColumns {
		return bad("columns: 1 to %d columns", MaxControlColumns)
	}
	seen := map[string]bool{}
	for i, c := range l.Columns {
		if math.IsNaN(c.Width) || c.Width < 1 || c.Width > 100 {
			return bad("columns[%d].width: a number from 1 to 100", i)
		}
		if len(c.Blocks) == 0 {
			return bad("columns[%d].blocks: at least one block", i)
		}
		for j, b := range c.Blocks {
			if !slices.Contains(ControlBlocks, b) {
				return bad("columns[%d].blocks[%d]: one of %s", i, j, strings.Join(ControlBlocks, ", "))
			}
			if seen[b] {
				return bad(`columns[%d].blocks[%d]: "%s" is on the screen twice`, i, j, b)
			}
			seen[b] = true
		}
	}
	seen = map[string]bool{}
	for j, b := range l.Portrait {
		if !slices.Contains(ControlBlocks, b) {
			return bad("portrait[%d]: one of %s", j, strings.Join(ControlBlocks, ", "))
		}
		if seen[b] {
			return bad(`portrait[%d]: "%s" is on the screen twice`, j, b)
		}
		seen[b] = true
	}
	if l.Idle.After < 0 || l.Idle.After > MaxControlIdle {
		return bad("idle.after: whole seconds from 0 (never) to %d", MaxControlIdle)
	}
	if l.Takeover.Seconds < MinControlStay || l.Takeover.Seconds > MaxControlStay {
		return bad("takeover.seconds: whole seconds from %d to %d", MinControlStay, MaxControlStay)
	}
	if err := oneOf("clock.style", ControlClockStyles, l.Clock.Style); err != nil {
		return err
	}
	if err := oneOf("alerts.edge.size", ControlEdgeSizes, l.Alerts.Edge.Size); err != nil {
		return err
	}
	if err := oneOf("alerts.sound.set", ControlSoundSets, l.Alerts.Sound.Set); err != nil {
		return err
	}
	if v := l.Alerts.Sound.Volume; v < 0 || v > 100 {
		return bad("alerts.sound.volume: a whole number from 0 to 100")
	}
	if err := oneOf("alerts.film", ControlFilmModes, l.Alerts.Film); err != nil {
		return err
	}
	for _, h := range []struct {
		k string
		v int
	}{{"from", l.Desk.Night.From}, {"to", l.Desk.Night.To}} {
		if h.v < 0 || h.v > 23 {
			return bad("desk.night.%s: a whole hour from 0 to 23", h.k)
		}
	}
	return nil
}

// errControlVersion is a "version" that isn't a whole number from 1.
var errControlVersion = errors.New("version: a whole number from 1")

// UnmarshalJSON reads a layout as checkLayout does: it starts from the default, brings an older version up to date
// (migrateControlLayout) and takes the fields that are there. It never fails: what is wrong (not an object, a field of
// the wrong kind) is kept for Valid, so a stored layout that can't be read is dropped when the config loads
// (ControlScreen.fix) instead of stopping the load, and ParseControlLayout refuses it with the field's name.
func (l *ControlLayout) UnmarshalJSON(b []byte) error {
	*l = DefaultControlLayout()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil || raw == nil {
		l.bad = errors.New("layout: one JSON object")
		return nil
	}
	if err := migrateControlLayout(raw); err != nil {
		l.bad = err
		return nil
	}
	type plain ControlLayout // without this method
	in := struct {
		*plain
		Columns  []controlColumnIn `json:"columns"` // a column's width may be left out
		Portrait []string          `json:"portrait"`
	}{plain: (*plain)(l)}
	data, _ := json.Marshal(raw)
	if err := json.Unmarshal(data, &in); err != nil {
		*l = DefaultControlLayout()
		if te, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && te.Field != "" {
			l.bad = fmt.Errorf("%s: not the right kind of value", controlField(te.Field))
		} else {
			l.bad = errors.New("layout: one JSON object")
		}
		return nil
	}
	l.Version = ControlLayoutVersion // a newer file is read as this version
	if _, ok := raw["columns"]; ok {
		l.Columns = nil // "columns": null is no columns, as the dashboard reads it
		for _, c := range in.Columns {
			w := 20.0
			if c.Width != nil {
				w = *c.Width
			}
			if w >= 1 && w <= 100 { // rounded as the dashboard does (Math.round), after its range is checked
				w = math.Floor(w*100+0.5) / 100
			}
			l.Columns = append(l.Columns, ControlColumn{Width: w, Blocks: c.Blocks})
		}
	}
	if _, ok := raw["portrait"]; ok {
		l.Portrait = in.Portrait
	}
	if l.Portrait == nil {
		l.Portrait = []string{}
	}
	if l.Colors == nil {
		l.Colors = map[string]string{}
	}
	for k, c := range l.Colors {
		l.Colors[k] = strings.ToLower(c)
	}
	if controlNameOK(l.Name) { // trimmed after it is checked, as the dashboard does
		l.Name = strings.TrimFunc(l.Name, func(r rune) bool { return unicode.IsSpace(r) || r == 0xfeff })
	}
	return nil
}

// controlNameOK: a name is at most MaxControlName UTF-16 units, without control characters.
func controlNameOK(name string) bool {
	return len(utf16.Encode([]rune(name))) <= MaxControlName && !strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// controlColumnIn is a column as a file may hold it: a width left out is 20, as the dashboard reads it.
type controlColumnIn struct {
	Width  *float64 `json:"width"`
	Blocks []string `json:"blocks"`
}

// controlField is a field's path as encoding/json gives it ("columns.0.blocks.2") as the dashboard names it
// ("columns[0].blocks[2]").
func controlField(path string) string {
	var b strings.Builder
	for i, part := range strings.Split(path, ".") {
		switch _, err := strconv.Atoi(part); {
		case err == nil && i > 0:
			b.WriteString("[" + part + "]")
		case i > 0:
			b.WriteString("." + part)
		default:
			b.WriteString(part)
		}
	}
	return b.String()
}

// migrateControlLayout is controllayout.ts migrateLayout on the raw object, after "version" is checked: a layout
// written by an older Orbit, as today's. Version 1 (no "version") had no agents: one that still has the first
// layout's columns gets today's (everything else stays as it is); one whose columns were changed by hand keeps
// them, with the agents on top of its first column unless a column has them already. Nothing else is touched, so
// whatever is wrong is still found by Valid.
func migrateControlLayout(raw map[string]json.RawMessage) error {
	if v, ok := raw["version"]; ok {
		var n float64
		if json.Unmarshal(v, &n) != nil || string(v) == "null" || n != math.Trunc(n) || n < 1 {
			return errControlVersion
		}
		delete(raw, "version")
		if n != 1 {
			return nil
		}
	}
	cv, ok := raw["columns"]
	if !ok {
		return nil
	}
	var cols []any
	if json.Unmarshal(cv, &cols) != nil || len(cols) == 0 {
		return nil // not a list, or empty: Valid says so
	}
	same := len(cols) == len(controlV1Columns)
	for i := 0; same && i < len(cols); i++ {
		c, _ := cols[i].(map[string]any)
		w, _ := c["width"].(float64)
		bs, isList := c["blocks"].([]any)
		same = c != nil && w == controlV1Columns[i].Width && isList && slices.EqualFunc(bs, controlV1Columns[i].Blocks, func(b any, want string) bool { return b == want })
	}
	if same {
		raw["columns"], _ = json.Marshal(DefaultControlLayout().Columns)
		return nil
	}
	hasAgents := slices.ContainsFunc(cols, func(c any) bool {
		m, _ := c.(map[string]any)
		bs, _ := m["blocks"].([]any)
		return slices.Contains(bs, any("agents"))
	})
	first, _ := cols[0].(map[string]any)
	if bs, isList := first["blocks"].([]any); !hasAgents && first != nil && isList {
		first["blocks"] = append([]any{"agents"}, bs...)
		raw["columns"], _ = json.Marshal(cols)
	}
	return nil
}

// MarshalJSON writes every field, as the dashboard expects: the version, no colours as {}, no portrait list as [].
func (l ControlLayout) MarshalJSON() ([]byte, error) {
	type plain ControlLayout // without this method
	p := plain(l)
	p.Version = ControlLayoutVersion
	if p.Colors == nil {
		p.Colors = map[string]string{}
	}
	if p.Portrait == nil {
		p.Portrait = []string{}
	}
	return json.Marshal(p)
}

// ParseControlLayout is a layout from JSON, read as the dashboard reads it (UnmarshalJSON) and checked. Keys it
// doesn't know are ignored; a field of the wrong kind (text for a number, 1.5 seconds) is an error.
func ParseControlLayout(b []byte) (*ControlLayout, error) {
	var l ControlLayout
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, errors.New("layout: one JSON object")
	}
	if err := l.Valid(); err != nil {
		return nil, err
	}
	return &l, nil
}

// clone is a copy that shares nothing with l (nil stays nil).
func (l *ControlLayout) clone() *ControlLayout {
	if l == nil {
		return nil
	}
	c := *l
	c.Colors = maps.Clone(l.Colors)
	c.Columns = make([]ControlColumn, len(l.Columns))
	for i, col := range l.Columns {
		c.Columns[i] = ControlColumn{Width: col.Width, Blocks: slices.Clone(col.Blocks)}
	}
	c.Portrait = slices.Clone(l.Portrait)
	c.Clock.Hour12 = cloneBool(l.Clock.Hour12)
	return &c
}
