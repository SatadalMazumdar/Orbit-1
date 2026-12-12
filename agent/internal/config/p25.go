// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"slices"
	"strings"
)

// Settings of PROTOCOL 25 (meeting reminders) and of Do Not Disturb's exceptions. Kept here so config.go only
// carries the fields.

// Meeting reminder limits (minutes before the start).
const (
	DefaultMeetingLead = 5
	MaxMeetingLead     = 15
	MaxDNDApps         = 64
)

// TimerPillOn: island.timerPill (docs/SYNC.md 2d), on by default. Timers and focus are gone (5.1), so only the
// steady pills (a meeting listened to or recorded, voice paused) show, and they show whatever it says; the switch
// stays so the island's settings keep their meaning.
func (i Island) TimerPillOn() bool { return i.TimerPill == nil || *i.TimerPill }

// MeetingsOn: meeting reminders are on (the default).
func (i Island) MeetingsOn() bool { return i.Meetings == nil || *i.Meetings }

// Lead is how many minutes before a meeting its card shows.
func (i Island) Lead() int {
	if i.MeetingLead < 1 || i.MeetingLead > MaxMeetingLead {
		return DefaultMeetingLead
	}
	return i.MeetingLead
}

// Do Not Disturb's call exceptions (DNDExceptions.Calls).
const (
	CallsAll     = "all"
	CallsStarred = "starred"
	CallsNone    = "none"
)

// DNDExceptions is what still reaches this PC while Do Not Disturb is on (PROTOCOL 25.3): the apps whose mirrored
// notifications still pop up, and which calls still show. Until 5.1 they were focus's "Allowed during focus" (the
// "focus" key, read once by migrateFocus). Zero value = no apps, every call, repeat callers on: quiet hours never
// kept a call off the PC before they had exceptions, so nobody loses calls without choosing to.
type DNDExceptions struct {
	AllowApps     []string `json:"allowApps,omitempty"`
	Calls         string   `json:"calls,omitempty"`         // all | starred | none; "" = all
	RepeatCallers *bool    `json:"repeatCallers,omitempty"` // a second call within 3 min gets through; nil = on
}

// Repeat: "Repeat callers" is on (the default).
func (f DNDExceptions) Repeat() bool { return f.RepeatCallers == nil || *f.RepeatCallers }

// CallPolicy is Calls with its default.
func (f DNDExceptions) CallPolicy() string {
	switch f.Calls {
	case CallsStarred, CallsNone:
		return f.Calls
	}
	return CallsAll
}

// ValidDNDApp: an Android package name (or "sms", the phones' text messages).
func ValidDNDApp(pkg string) bool {
	return pkg != "" && len(pkg) <= 128 && !strings.ContainsFunc(pkg, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_')
	})
}

func (f DNDExceptions) clone() DNDExceptions {
	f.AllowApps, f.RepeatCallers = slices.Clone(f.AllowApps), cloneBool(f.RepeatCallers)
	return f
}

// migrateFocus carries focus's "Allowed during focus" (the "focus" key, until 5.1) over to Do Not Disturb's
// exceptions when the config has none of its own yet ("dnd"); true = something moved (the config is saved again).
func migrateFocus(raw map[string]json.RawMessage, c *Config) bool {
	v, ok := raw["focus"]
	if _, has := raw["dnd"]; !ok || has {
		return false
	}
	var f DNDExceptions
	if json.Unmarshal(v, &f) != nil {
		return false
	}
	f.AllowApps = slices.DeleteFunc(f.AllowApps, func(a string) bool { return !ValidDNDApp(a) })
	f.AllowApps = f.AllowApps[:min(len(f.AllowApps), MaxDNDApps)]
	c.DND = f
	return true
}

func cloneBool(b *bool) *bool {
	if b == nil {
		return nil
	}
	v := *b
	return &v
}
