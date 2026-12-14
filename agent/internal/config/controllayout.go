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
	"strings"
	"unicode/utf16"
)

// ControlLayout is the control screen's layout (PROTOCOL 55.2): how it looks and what is on it. The dashboard makes
// and checks it (web/ui/src/lib/controllayout.ts, Layout and checkLayout); the agent keeps it as it came and holds it
// to the same rules (Valid), so a file that the dashboard refuses can't be stored here either.
type ControlLayout struct {
	Name     string                `json:"name"`
	Theme    string                `json:"theme"`            // one of ControlThemes; "orbit" follows the Orbit window's colours
	Colors   map[string]string     `json:"colors,omitempty"` // single colours over the theme ("#rrggbb"), ControlColorKeys
	Glow     bool                  `json:"glow"`             // the page takes the colour of the art that plays
	Columns  []ControlColumn       `json:"columns"`          // 1 to MaxControlColumns, left to right
	Idle     ControlLayoutIdle     `json:"idle"`
	Takeover ControlLayoutTakeover `json:"takeover"`
	Clock    ControlLayoutClock    `json:"clock"`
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

// ControlLayoutClock: Hour12 nil is as this PC's region has it.
type ControlLayoutClock struct {
	Seconds bool  `json:"seconds"`
	Hour12  *bool `json:"hour12"`
}

// The layout's limits and lists, as in controllayout.ts.
const (
	MaxControlColumns = 4
	MaxControlName    = 64 // UTF-16 units, as JavaScript counts
	MaxControlIdle    = 86400
	MinControlStay    = 3
	MaxControlStay    = 60
)

var (
	ControlBlocks    = []string{"clock", "status", "media", "volume", "shortcuts", "home", "voice", "phones", "notifications"}
	ControlColorKeys = []string{"bg", "surface", "text", "muted", "accent", "accentText"}
	ControlThemes    = []string{"orbit", "midnight", "ember", "aurora", "violet", "forest", "paper"}
	controlHex       = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Valid reports the first thing wrong with l, named as the dashboard names it ("columns[1].blocks[2]: …").
func (l *ControlLayout) Valid() error {
	bad := func(f string, a ...any) error { return fmt.Errorf(f, a...) }
	if len(utf16.Encode([]rune(l.Name))) > MaxControlName || strings.ContainsFunc(l.Name, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return bad("name: text of at most %d characters", MaxControlName)
	}
	if !slices.Contains(ControlThemes, l.Theme) {
		return bad("theme: one of %s", strings.Join(ControlThemes, ", "))
	}
	for _, k := range slices.Sorted(maps.Keys(l.Colors)) {
		if !slices.Contains(ControlColorKeys, k) {
			return bad("colors.%s: not a colour of the screen (%s)", k, strings.Join(ControlColorKeys, ", "))
		}
		if !controlHex.MatchString(l.Colors[k]) {
			return bad(`colors.%s: a colour like "#1a2b3c"`, k)
		}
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
	if l.Idle.After < 0 || l.Idle.After > MaxControlIdle {
		return bad("idle.after: whole seconds from 0 (never) to %d", MaxControlIdle)
	}
	if l.Takeover.Seconds < MinControlStay || l.Takeover.Seconds > MaxControlStay {
		return bad("takeover.seconds: whole seconds from %d to %d", MinControlStay, MaxControlStay)
	}
	return nil
}

// ParseControlLayout is a layout from JSON, checked. Keys it doesn't know are ignored, as the dashboard does; a
// field of the wrong kind (text for a number, 1.5 seconds) is an error.
func ParseControlLayout(b []byte) (*ControlLayout, error) {
	var l ControlLayout
	if err := json.Unmarshal(b, &l); err != nil {
		if te, ok := errors.AsType[*json.UnmarshalTypeError](err); ok && te.Field != "" {
			return nil, fmt.Errorf("%s: not the right kind of value", te.Field)
		}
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
	c.Clock.Hour12 = cloneBool(l.Clock.Hour12)
	return &c
}
