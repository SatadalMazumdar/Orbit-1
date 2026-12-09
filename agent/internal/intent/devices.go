// SPDX-License-Identifier: GPL-3.0-or-later

package intent

import (
	"slices"
	"strings"
)

// Which device a sentence means: by its name ("the desk", "Sam's laptop", "pixel") or by what it is ("my laptop",
// "the PC", "my phone", "this computer"). Names are matched whole or as a run of their words, never by a guess; two
// devices that fit equally are no answer.

// Device is a paired device a command may be for.
type Device struct {
	ID      string
	Name    string
	Kind    string   // pc | laptop | server | phone | tablet | …
	Self    bool     // this PC
	Actions []string // what it can do (nil: not checked)
}

// Scene is one of the user's shortcuts.
type Scene struct {
	ID   string
	Name string
}

// Ctx is what a sentence is read against.
type Ctx struct {
	Devices []Device
	Scenes  []Scene
}

// The words for kinds of device.
var (
	computerWords = []string{"pc", "computer", "desktop", "machine", "mac", "workstation", "rig", "imac"}
	laptopWords   = []string{"laptop", "notebook", "macbook"}
	phoneWords    = []string{"phone", "iphone", "android", "mobile", "cellphone", "smartphone", "cell"}
	tabletWords   = []string{"tablet", "ipad"}
	serverWords   = []string{"server"}
	// generic words in a device's name that say what it is, not which one
	genericWords = slices.Concat(computerWords, laptopWords, phoneWords, tabletWords, serverWords, []string{"pro", "air", "mini", "max", "plus"})
	// glue around a device's name: "on the desk", "of my laptop", "the desk up"
	glueLead = []string{"the", "my", "our", "on", "of", "at", "for", "to", "from"}
	glueTail = []string{"up"}
)

// selfRefs mean this PC.
var selfRefs = []string{"this pc", "this computer", "this machine", "this laptop", "this desktop", "this mac",
	"this device", "this 1", "here", "this"}

// unglue drops the glue words around a device's name.
func unglue(w []string) []string {
	for len(w) > 0 && slices.Contains(glueLead, w[0]) {
		w = w[1:]
	}
	for len(w) > 0 && slices.Contains(glueTail, w[len(w)-1]) {
		w = w[:len(w)-1]
	}
	return w
}

// norm is a name as the matchers read it.
func norm(name string) []string { return numbers(words(name)) }

func specific(w []string) []string {
	return slices.DeleteFunc(slices.Clone(w), func(x string) bool { return slices.Contains(genericWords, x) })
}

// contains reports whether sub is a run of words in w.
func contains(w, sub []string) bool {
	if len(sub) == 0 {
		return false
	}
	for i := 0; i+len(sub) <= len(w); i++ {
		if slices.Equal(w[i:i+len(sub)], sub) {
			return true
		}
	}
	return false
}

// pick is the devices a phrase means: one, several (only for "my phone" with more than one phone), or none.
// said: the phrase said a device at all ("" says none).
func (c Ctx) pick(phrase []string) (devs []Device, said bool) {
	p := unglue(phrase)
	if len(p) == 0 {
		return nil, false
	}
	ps := strings.Join(p, " ")
	self := slices.IndexFunc(c.Devices, func(d Device) bool { return d.Self })
	if slices.Contains(selfRefs, ps) {
		if self < 0 {
			return nil, true
		}
		return []Device{c.Devices[self]}, true
	}
	// by name: the whole name, or its specific words, beat a run of its words
	var exact, strong, weak []Device
	sp := specific(p)
	for _, d := range c.Devices {
		nw := norm(d.Name)
		if len(nw) == 0 {
			continue
		}
		ns := specific(nw)
		// the kind words said ("office pc") must fit: in its name, or what it is
		fits := !slices.ContainsFunc(p, func(x string) bool {
			return slices.Contains(genericWords, x) && !slices.Contains(nw, x) && !kindFits(d, x)
		})
		switch {
		case slices.Equal(p, nw):
			exact = append(exact, d)
		case len(sp) > 0 && fits && slices.Equal(sp, ns):
			strong = append(strong, d)
		case len(sp) > 0 && fits && contains(ns, sp) && slices.ContainsFunc(sp, func(x string) bool { return len(x) >= 3 }):
			weak = append(weak, d)
		}
	}
	for _, tier := range [][]Device{exact, strong, weak} {
		switch {
		case len(tier) == 1:
			return tier, true
		case len(tier) > 1:
			return nil, true
		}
	}
	// by what it is: "my laptop", "the PC", "my phone"
	if len(p) > 2 || len(p) == 2 && p[0] != "this" {
		return nil, true
	}
	k := p[len(p)-1]
	var fit []Device
	for _, d := range c.Devices {
		if kindFits(d, k) {
			fit = append(fit, d)
		}
	}
	if p[0] == "this" { // "this laptop": only this PC
		if self >= 0 && kindFits(c.Devices[self], k) {
			return []Device{c.Devices[self]}, true
		}
		return nil, true
	}
	if self >= 0 && kindFits(c.Devices[self], k) { // "the PC", "my laptop" on that laptop: this one
		return []Device{c.Devices[self]}, true
	}
	if slices.Contains(phoneWords, k) || slices.Contains(tabletWords, k) {
		return fit, true // several phones: the caller decides (ring all of them, or none)
	}
	if len(fit) == 1 {
		return fit, true
	}
	return nil, true
}

// kindFits reports whether a device is what a word for a kind says.
func kindFits(d Device, w string) bool {
	switch {
	case slices.Contains(computerWords, w):
		return d.Kind == "pc" || d.Kind == "laptop" || d.Kind == "server" || d.Kind == "" && d.Self
	case slices.Contains(laptopWords, w):
		return d.Kind == "laptop"
	case slices.Contains(phoneWords, w):
		return d.Kind == "phone"
	case slices.Contains(tabletWords, w):
		return d.Kind == "tablet"
	case slices.Contains(serverWords, w):
		return d.Kind == "server"
	}
	return false
}

// self is this PC (ok false: not in the list).
func (c Ctx) self() (Device, bool) {
	i := slices.IndexFunc(c.Devices, func(d Device) bool { return d.Self })
	if i < 0 {
		return Device{}, false
	}
	return c.Devices[i], true
}

// can reports whether d can do action (a device with no list of actions isn't checked).
func (d Device) can(action string) bool {
	if d.Actions == nil {
		return true
	}
	switch action {
	case "ring_stop":
		action = "ring"
	case "screenshot", "send_clip":
		return true // the dashboard decides (they aren't the device's own actions)
	}
	return slices.Contains(d.Actions, action)
}
