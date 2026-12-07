// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"sort"
	"strings"
)

// What was said after "Orbit" ("pause", "open Steam", "lock the desk PC", "movie night") is matched here against what
// this Orbit can do: the built-in commands, the quick launcher's things (devices' actions, custom commands,
// shortcuts) and the user's own voice commands. The model mishears ("log the computer", "next trck"), so words match
// when they're close, not only when equal.

// Target is something a voice command can run.
type Target struct {
	ID      string   `json:"id"`    // act:<device>:<action> | scene:<id> | intent:<intent>
	Label   string   `json:"label"` // "Lock Desk", "Open Steam on Desk", "Shortcut: Movie night"
	Phrases []string `json:"-"`     // ways of saying it, lowercase
}

// Scored is a target with how well it matched (0..1).
type Scored struct {
	Target
	Score float64 `json:"score"`
}

// Match thresholds: Sure runs at once, Maybe asks.
const (
	Sure   = 0.8
	Maybe  = 0.45
	Margin = 0.12 // a sure match must beat the next one by this much
)

// fillers are words that change nothing.
var fillers = map[string]bool{"the": true, "a": true, "an": true, "please": true, "can": true, "you": true,
	"could": true, "would": true, "just": true, "now": true, "for": true, "me": true, "my": true, "uh": true, "um": true}

// synonyms are words that mean the same here.
var synonyms = map[string]string{"launch": "open", "start": "open", "run": "open", "begin": "open",
	"find": "ring", "locate": "ring", "computer": "pc", "laptop": "pc", "desktop": "pc", "shortcut": "",
	"scene": ""}

// Norm is a phrase as matched: lowercase words, fillers dropped, synonyms folded.
func Norm(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '\'')
	}) {
		if fillers[w] {
			continue
		}
		if v, ok := synonyms[w]; ok {
			if v == "" {
				continue
			}
			w = v
		}
		out = append(out, w)
	}
	return out
}

// Key is a phrase's remembered form: its Norm words joined.
func Key(s string) string { return strings.Join(Norm(s), " ") }

// Rank scores every target for what was said (best first, those under Maybe dropped).
func Rank(said string, targets []Target) []Scored {
	t := Norm(said)
	if len(t) == 0 {
		return nil
	}
	var out []Scored
	for _, tg := range targets {
		best := 0.0
		for _, p := range tg.Phrases {
			best = max(best, phraseScore(t, Norm(p)))
		}
		if best >= Maybe {
			out = append(out, Scored{tg, best})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// Decide is what to do with a ranking: run (sure), ask (the candidates, at most 3), or nothing.
func Decide(r []Scored) (run *Scored, ask []Scored) {
	if len(r) == 0 {
		return nil, nil
	}
	if r[0].Score >= Sure && (len(r) == 1 || r[0].Score-r[1].Score >= Margin) {
		return &r[0], nil
	}
	return nil, r[:min(len(r), 3)]
}

// phraseScore is an F1 of fuzzy word matches between what was said and a phrase.
func phraseScore(said, phrase []string) float64 {
	if len(phrase) == 0 {
		return 0
	}
	used := make([]bool, len(said))
	matched := 0.0
	for _, p := range phrase {
		bi, bs := -1, 0.0
		for i, s := range said {
			if used[i] {
				continue
			}
			if v := wordSim(p, s); v > bs {
				bi, bs = i, v
			}
		}
		if bi >= 0 && bs >= 0.7 {
			used[bi] = true
			matched += bs
		}
	}
	if matched == 0 {
		return 0
	}
	prec, rec := matched/float64(len(said)), matched/float64(len(phrase))
	return 2 * prec * rec / (prec + rec)
}

// wordSim is 1 for equal words, less the more edits apart (Levenshtein over the longer length).
func wordSim(a, b string) float64 {
	if a == b {
		return 1
	}
	la, lb := len(a), len(b)
	if la == 0 || lb == 0 {
		return 0
	}
	prev := make([]int, lb+1)
	cur := make([]int, lb+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		for j := 1; j <= lb; j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev, cur = cur, prev
	}
	return 1 - float64(prev[lb])/float64(max(la, lb))
}

// joiners are words between commands said in one breath ("mute and lock the PC").
var joiners = map[string]bool{"and": true, "then": true, "also": true, "plus": true}

// maxSplit is the longest run of words Split looks at; splitSure is how well each part must match (closer than a
// lone command: a part with a stray word of its neighbour isn't one).
const (
	maxSplit  = 24
	splitSure = 0.9
)

// Split reads words that aren't one sure command as several said in one breath ("unmute, lock the PC, turn the
// screen off"): the fewest parts that are each a sure match. nil when there's no such reading.
func Split(said string, targets []Target) []string {
	w := Words(said)
	n := len(w)
	if n < 2 || n > maxSplit {
		return nil
	}
	sure := func(i, j int) bool {
		for i < j && joiners[w[i]] {
			i++
		}
		if i >= j {
			return false
		}
		run, _ := Decide(Rank(strings.Join(w[i:j], " "), targets))
		return run != nil && run.Score >= splitSure
	}
	// parts[i] is the fewest parts w[i:] splits into (0 = it doesn't), next[i] where the first one ends
	parts, next := make([]int, n+1), make([]int, n+1)
	for i := n - 1; i >= 0; i-- {
		for j := n; j > i; j-- {
			if (j == n || parts[j] > 0) && sure(i, j) && (parts[i] == 0 || parts[j]+1 < parts[i]) {
				parts[i], next[i] = parts[j]+1, j
			}
		}
	}
	if parts[0] < 2 {
		return nil
	}
	var out []string
	for i := 0; i < n; i = next[i] {
		k := i
		for joiners[w[k]] {
			k++
		}
		out = append(out, strings.Join(w[k:next[i]], " "))
	}
	return out
}
