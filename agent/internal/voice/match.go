// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"slices"
	"strings"
	"unicode"
)

// The speech model writes down each stretch of speech ("Hi orbit, play music", "orrbit next trck"). Speech is for
// Orbit when it starts with the wake word (after "hey"/"okay" at most): a stretch always follows a pause, so a
// sentence that merely has the word in it ("the satellite is in orbit now") is never a command. What follows the
// wake word is the command; saying "Orbit" again starts another ("Orbit volume down, Orbit mute").

// WakeSim is how close a heard word must be to "orbit" to be the wake word ("orbt", "orbits", "orrbit" are;
// "robot", "habit" aren't).
const WakeSim = 0.75

// Words is a transcript as matched: lowercase words, punctuation dropped.
func Words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '\'')
	})
}

// squeeze drops doubled letters: the model stutters on short clips ("orrbit", "startart" stays).
func squeeze(w string) string {
	b := []byte(w)
	out := b[:0:0]
	for i, c := range b {
		if i == 0 || c != b[i-1] {
			out = append(out, c)
		}
	}
	return string(out)
}

// IsWake reports whether a heard word is the wake word.
func IsWake(w string) bool { return wordSim(squeeze(w), Wake) >= WakeSim }

func isLead(w string) bool { return slices.Contains(Lead, w) }

// wakeAt is how many words at f[i:] say the wake word (0 = none): a learned way of saying it, a word close to
// "orbit", or two short words that make it together ("or bit").
func wakeAt(f []string, i int, aliases []string) int {
	if i >= len(f) {
		return 0
	}
	for _, a := range aliases {
		aw := strings.Fields(a)
		if len(aw) > 0 && i+len(aw) <= len(f) && slices.Equal(f[i:i+len(aw)], aw) {
			return len(aw)
		}
	}
	if IsWake(f[i]) {
		return 1
	}
	if i+1 < len(f) && len(f[i]) <= 3 && len(f[i+1]) <= 3 && !isLead(f[i]) && wordSim(squeeze(f[i]+f[i+1]), Wake) >= 0.8 {
		return 2
	}
	return 0
}

// Parsed is a stretch of speech as said to Orbit.
type Parsed struct {
	Wake     bool     // it starts with the wake word
	Commands []string // what was said after each "Orbit" (none: only the wake word)
}

// maxLead is how many "hey"/"okay" words may come before the wake word.
const maxLead = 2

// Parse finds the wake word and the commands in a transcript. aliases are the learned ways of saying "Orbit".
func Parse(text string, aliases []string) Parsed {
	f := Words(text)
	i := 0
	for i < len(f) && i < maxLead && isLead(f[i]) {
		i++
	}
	n := wakeAt(f, i, aliases)
	if n == 0 {
		return Parsed{}
	}
	p := Parsed{Wake: true}
	var cur []string
	flush := func() {
		for len(cur) > 0 && isLead(cur[len(cur)-1]) { // "… hey Orbit, mute"
			cur = cur[:len(cur)-1]
		}
		if len(cur) > 0 {
			p.Commands = append(p.Commands, strings.Join(cur, " "))
		}
		cur = nil
	}
	for j := i + n; j < len(f); {
		if IsWake(f[j]) { // inside a sentence only the word itself, not the looser forms
			flush()
			j++
			continue
		}
		cur = append(cur, f[j])
		j++
	}
	flush()
	return p
}

// nearWake reports whether a transcript starts with something that could be a badly heard "Orbit" ("arbt", "ort"):
// worth another reading.
func nearWake(text string) bool {
	f := Words(text)
	for i := 0; i < len(f) && i < maxLead+1; i++ {
		if wordSim(squeeze(f[i]), Wake) >= 0.55 {
			return true
		}
	}
	return false
}

// Show is a Parsed for people: "Orbit volume down, mute".
func (p Parsed) Show() string {
	if !p.Wake {
		return ""
	}
	if len(p.Commands) == 0 {
		return "Orbit"
	}
	return "Orbit " + strings.Join(p.Commands, ", ")
}

// Asking Claude (PROTOCOL 49.7): "Orbit, ask Claude …", "Hey Orbit, tell Claude …" or "Orbit, Claude, …" sends what
// follows, as said, to Claude Code on this PC. The model rarely writes the name right ("cloud", "clawed", "clod"), so
// close forms count.

// ClaudeSim is how close a heard word must be to "claude" to be the name (besides the forms in claudeHeard).
const ClaudeSim = 0.75

// claudeHeard are ways the model writes "Claude" that aren't close enough by spelling.
var claudeHeard = []string{"claude", "claud", "cloud", "clawed", "clod", "clawd", "klaud", "clyde"}

// askVerbs may come before the name ("ask Claude", "tell Claude").
var askVerbs = []string{"ask", "asked", "tell"}

// IsClaude reports whether a heard word is the name "Claude".
func IsClaude(w string) bool {
	w = squeeze(strings.ToLower(w))
	return slices.Contains(claudeHeard, w) || wordSim(w, "claude") >= ClaudeSim
}

// askWords is how many words at f[i:] ask Claude: "ask claude", "tell claude", "claude" (0 = none).
func askWords(f []string, i int) int {
	switch {
	case i < len(f) && IsClaude(f[i]):
		return 1
	case i+1 < len(f) && slices.Contains(askVerbs, f[i]) && IsClaude(f[i+1]):
		return 2
	}
	return 0
}

// wordSpans is where each word of text is (byte offsets), the words as Words has them.
func wordSpans(text string) (spans [][2]int, words []string) {
	start := -1
	for i, r := range text {
		l := unicode.ToLower(r)
		in := l >= 'a' && l <= 'z' || l >= '0' && l <= '9' || l == '\''
		switch {
		case in && start < 0:
			start = i
		case !in && start >= 0:
			spans = append(spans, [2]int{start, i})
			start = -1
		}
	}
	if start >= 0 {
		spans = append(spans, [2]int{start, len(text)})
	}
	for _, s := range spans {
		words = append(words, strings.ToLower(text[s[0]:s[1]]))
	}
	return spans, words
}

// Ask finds a question for Claude in a transcript: "Orbit, ask Claude what's the weather?" → "what's the weather?",
// as the model wrote it (its casing and punctuation). ok: the transcript starts with the wake word and the ask
// prefix; question is "" when nothing followed them yet. aliases are the learned ways of saying "Orbit".
func Ask(text string, aliases []string) (question string, ok bool) {
	return askSplit(text, aliases, true)
}

// askSplit is Ask; !wake: the wake word may be missing ("ask Claude …" after "Orbit" alone).
func askSplit(text string, aliases []string, wake bool) (string, bool) {
	sp, f := wordSpans(text)
	i, ok := askIndex(f, aliases, wake)
	switch {
	case !ok:
		return "", false
	case i >= len(f):
		return "", true
	}
	return strings.TrimSpace(text[sp[i][0]:]), true
}

// askIndex is where the question starts in the words f (len(f): nothing followed the prefix yet); ok: f starts with
// the ask prefix (askSplit).
func askIndex(f []string, aliases []string, wake bool) (int, bool) {
	i := 0
	for i < len(f) && i < maxLead && isLead(f[i]) {
		i++
	}
	n := wakeAt(f, i, aliases)
	switch {
	case n == 0 && wake:
		return 0, false
	case n == 0:
		i = 0
	}
	for i += n; n > 0 && i < len(f) && IsWake(f[i]); i++ { // "Orbit, Orbit, ask Claude"
	}
	k := askWords(f, i)
	if k == 0 {
		return 0, false
	}
	return min(i+k, len(f)), true
}

// askRest is the question in a reading of a stretch whose earlier readings had the ask prefix but this one lost
// it (the model wobbles): what follows a word like "Claude" among the first few, else what follows the wake word,
// else all of it.
func askRest(text string, aliases []string) string {
	sp, f := wordSpans(text)
	if i := askRestIndex(f, aliases); i < len(f) {
		return strings.TrimSpace(text[sp[i][0]:])
	}
	return ""
}

// askRestIndex is where askRest's question starts in the words f (len(f): none).
func askRestIndex(f []string, aliases []string) int {
	if i, ok := askIndex(f, aliases, false); ok {
		return i
	}
	i := 0
	for i < len(f) && i < maxLead && isLead(f[i]) {
		i++
	}
	n := wakeAt(f, i, aliases)
	if n == 0 {
		i = 0
	}
	i += n
	for j := i; j < len(f) && j < i+3; j++ {
		if IsClaude(f[j]) {
			i = j + 1
			break
		}
	}
	return min(i, len(f))
}
