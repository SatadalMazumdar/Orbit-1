// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"sort"
	"strings"
)

// One sentence said after the quick launcher's shortcut (PROTOCOL 49.20): no "Orbit" is needed. Dictation reads it
// (Said tells when a piece with words ended: the sentence is over), Sentence makes it commands the way the listener
// makes what follows "Orbit" commands, and Best is what Claude is offered when Orbit isn't sure of one.

// Said reports whether a piece with words was read: a sentence said after the launcher's shortcut ends there.
func (d *Dictation) Said() bool { return len(d.parts) > 0 }

// Speaking reports whether a piece of speech is going on (not yet read).
func (d *Dictation) Speaking() bool { return d.piece != nil }

// Sentence is a sentence said after the launcher's shortcut as commands: all of it is one, or several said in one
// breath ("volume down and mute") when that matches better; a leading "Orbit" changes nothing. Each Rest is its
// words as Words has them.
func Sentence(text string, aliases []string, targets []Target) []Spoken {
	cmds := []string{strings.Join(Words(text), " ")}
	if p := Parse(text, aliases); p.Wake {
		cmds = p.Commands
	}
	var out []Spoken
	for _, c := range cmds {
		if c == "" {
			continue
		}
		rank := Rank(c, targets)
		if run, _ := Decide(rank); run == nil {
			if parts := Split(c, targets); parts != nil {
				for _, part := range parts {
					out = append(out, Spoken{Rest: part, Rank: Rank(part, targets)})
				}
				continue
			}
		}
		out = append(out, Spoken{Rest: c, Rank: rank})
	}
	return out
}

// AskAfterKey finds "ask Claude …" at the start of a sentence said after the launcher's shortcut (the wake word may
// be missing): the question as the model wrote it; ok when the sentence starts with the ask prefix.
func AskAfterKey(text string, aliases []string) (question string, ok bool) {
	return askSplit(text, aliases, false)
}

// Best are the n targets that match what was said best, best first; those that share nothing with it are left out.
func Best(said string, targets []Target, n int) []Scored {
	t := Norm(said)
	var out []Scored
	for _, tg := range targets {
		best := 0.0
		for _, p := range tg.Phrases {
			best = max(best, phraseScore(t, Norm(p)))
		}
		if best > 0 {
			out = append(out, Scored{tg, best})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out[:min(len(out), n)]
}
