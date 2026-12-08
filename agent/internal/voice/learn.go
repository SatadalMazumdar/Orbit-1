// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"sort"
	"strings"
)

// Learning how this user says "Orbit": the settings page asks for a few short sentences ("Orbit, pause", "Hey
// Orbit, next track") and the model writes down what it heard (a few readings of each). When it keeps hearing the
// same other words where "Orbit" was said ("albert", "or wait"), those words become extra ways of saying the wake
// word. Words close to "orbit" ("orbt", "orbits") already count (IsWake) and aren't kept.

// Prompts are the sentences training asks for, as shown.
var Prompts = []string{
	"Orbit, pause",
	"Hey Orbit, next track",
	"Orbit, volume up",
	"Orbit, play",
	"Orbit, lock the computer",
	"Okay Orbit, mute",
}

// Sample is one training sentence: what was asked and what the model heard (best first).
type Sample struct {
	Prompt string   `json:"prompt"`
	Heard  []string `json:"heard"`
}

// MaxAliases is the most learned ways of saying "Orbit" kept.
const MaxAliases = 3

// stop are words too common to wake Orbit on their own.
var stop = map[string]bool{"a": true, "an": true, "the": true, "i": true, "it": true, "to": true, "of": true,
	"and": true, "or": true, "in": true, "on": true, "is": true, "so": true, "but": true, "at": true, "uh": true,
	"um": true, "oh": true, "be": true, "by": true, "for": true, "you": true, "that": true, "this": true,
	"what": true, "we": true, "he": true, "she": true, "my": true, "me": true, "do": true, "are": true,
	"was": true, "with": true, "as": true, "if": true, "no": true, "yes": true, "not": true, "all": true}

// commandWords are the words of every command and the leads: never a way of saying "Orbit".
func commandWords() map[string]bool {
	m := map[string]bool{}
	for _, c := range Commands {
		for _, p := range c.Phrases {
			for _, w := range strings.Fields(p) {
				m[w] = true
			}
		}
	}
	for _, l := range Lead {
		m[l] = true
	}
	return m
}

// promptWords is a prompt as the model writes it: lowercase words, no punctuation.
func promptWords(p string) []string {
	return strings.FieldsFunc(strings.ToLower(p), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r == '\'')
	})
}

// WakePart is what was heard where the prompt has "Orbit": the words between the leads and the command, by the
// prompt's word counts ("hey a bit next track" for "Hey Orbit, next track" → "a bit"). "" when it can't tell.
func WakePart(prompt, heard string) string {
	p := promptWords(prompt)
	h := Words(heard)
	wi := -1
	for i, w := range p {
		if w == Wake {
			wi = i
			break
		}
	}
	if wi < 0 {
		return ""
	}
	before, after := wi, len(p)-wi-1
	// leads may be dropped or misheard: strip the ones heard, not the prompt's count
	lead := 0
	for lead < len(h) && lead < before && isLead(h[lead]) {
		lead++
	}
	end := len(h) - after
	if end <= lead || end-lead > 2 {
		return ""
	}
	return strings.Join(h[lead:end], " ")
}

// Learn is the ways of saying "Orbit" found in samples, most common first: a wake part counts when it was heard in
// at least two samples (each sample counts once, across its alternatives) and isn't "orbit", a command word or a
// too-common word.
func Learn(samples []Sample) []string {
	cmd := commandWords()
	count := map[string]int{}
	for _, s := range samples {
		seen := map[string]bool{}
		for _, h := range s.Heard {
			w := WakePart(s.Prompt, h)
			if w == "" || wakeAt(strings.Fields(w), 0, nil) > 0 || seen[w] || !usable(w, cmd) {
				continue
			}
			seen[w] = true
			count[w]++
		}
	}
	var out []string
	for w, n := range count {
		if n >= 2 {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if count[out[i]] != count[out[j]] {
			return count[out[i]] > count[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > MaxAliases {
		out = out[:MaxAliases]
	}
	return out
}

func usable(alias string, cmd map[string]bool) bool {
	f := strings.Fields(alias)
	allStop := true
	for _, w := range f {
		if cmd[w] {
			return false
		}
		if !stop[w] {
			allStop = false
		}
	}
	return !allStop
}
