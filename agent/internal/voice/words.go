// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Your words (PROTOCOL 49.18): the dictated words a person taught Orbit, as corrections ("ignite" → "Ignyte": the
// speech model writes the first when they say the second) and as words with their spelling ("Kubernetes"). This file
// is the part that knows nothing of where they are kept: applying them to a dictation's text (ApplyWords), finding
// what a fix of a typed dictation teaches (LearnFix), and reading the learned pairs Claude's cleanup reports after the
// cleaned text (SplitLearned, LearnedOK). The server keeps the list (voice_words.go).

// WordFix is one entry: Heard → Meant (a correction), or Meant alone (a word: Heard "").
type WordFix struct {
	Heard string `json:"heard,omitempty"`
	Meant string `json:"meant"`
}

const (
	WordsSide  = 6  // words a side, at most
	WordsRunes = 80 // characters a side, at most
	// learnMost is how many entries one fix teaches at most (more scattered changes are a rewrite, not mishearings)
	learnMost = 8
)

// wordTok is a word of a text: its place (bytes), the place of its core (without the punctuation around it) and the
// core in lower case (its key; "" for a token of punctuation only, which never matches).
type wordTok struct {
	start, end         int
	coreStart, coreEnd int
	key                string
}

// wordMark: r is punctuation or a symbol around a word ("(ignite," → "ignite").
func wordMark(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) }

// wordToks splits text at white space into words.
func wordToks(text string) []wordTok {
	var out []wordTok
	start := -1
	flush := func(end int) {
		t := wordTok{start: start, end: end, coreStart: start, coreEnd: end}
		for t.coreStart < t.coreEnd {
			r, n := utf8.DecodeRuneInString(text[t.coreStart:])
			if !wordMark(r) {
				break
			}
			t.coreStart += n
		}
		for t.coreEnd > t.coreStart {
			r, n := utf8.DecodeLastRuneInString(text[:t.coreEnd])
			if !wordMark(r) {
				break
			}
			t.coreEnd -= n
		}
		t.key = strings.ToLower(text[t.coreStart:t.coreEnd])
		out = append(out, t)
	}
	for i, r := range text {
		switch {
		case unicode.IsSpace(r) && start >= 0:
			flush(i)
			start = -1
		case !unicode.IsSpace(r) && start < 0:
			start = i
		}
	}
	if start >= 0 {
		flush(len(text))
	}
	return out
}

// WordKeys are text's words in lower case, without the punctuation around them.
func WordKeys(text string) []string {
	var out []string
	for _, t := range wordToks(text) {
		if t.key != "" {
			out = append(out, t.key)
		}
	}
	return out
}

// WordsOK: s is one side of an entry: 1 to WordsSide words, at most WordsRunes characters, on one line.
func WordsOK(s string) bool {
	n := len(WordKeys(s))
	return n > 0 && n <= WordsSide && utf8.RuneCountInString(s) <= WordsRunes && !strings.ContainsAny(s, "\n\r\t→")
}

// wordPat is an entry as ApplyWords looks for it.
type wordPat struct {
	keys  []string
	meant string
	i     int // its index in the list given
}

// ApplyWords applies the entries to a dictation's text, and says which were used (their indexes): whole words and
// phrases only, ignoring case, the longest first (then the list's order), the punctuation around them kept, never
// inside a longer word or across punctuation, each place once (the result of one is never looked at again). A
// correction puts its Meant in place of its Heard; a word puts its spelling in place of the same word in other
// capitals. A text in Devanagari is left alone unless an entry is in Devanagari too (there are no capitals to fold).
func ApplyWords(text string, fixes []WordFix) (string, []int) {
	byFirst := map[string][]wordPat{}
	for i, f := range fixes {
		from := f.Heard
		if from == "" {
			from = f.Meant
		}
		keys := WordKeys(from)
		if len(keys) == 0 || len(keys) > WordsSide || strings.TrimSpace(f.Meant) == "" {
			continue
		}
		byFirst[keys[0]] = append(byFirst[keys[0]], wordPat{keys: keys, meant: strings.TrimSpace(f.Meant), i: i})
	}
	if len(byFirst) == 0 {
		return text, nil
	}
	for _, ps := range byFirst {
		slices.SortStableFunc(ps, func(a, b wordPat) int { return len(b.keys) - len(a.keys) })
	}
	toks := wordToks(text)
	var b strings.Builder
	var used []int
	last := 0
	for i := 0; i < len(toks); {
		p, ok := wordMatch(toks, i, byFirst[toks[i].key])
		if !ok {
			i++
			continue
		}
		first, end := toks[i], toks[i+len(p.keys)-1]
		meant := p.meant
		if r, _ := utf8.DecodeRuneInString(text[first.coreStart:]); unicode.IsUpper(r) && sentenceAt(text, toks, i) {
			meant = upperFirst(meant) // "the Seine" at the start of a sentence
		}
		b.WriteString(text[last:first.coreStart])
		b.WriteString(meant)
		last = end.coreEnd
		if !slices.Contains(used, p.i) {
			used = append(used, p.i)
		}
		i += len(p.keys)
	}
	if used == nil {
		return text, nil
	}
	b.WriteString(text[last:])
	slices.Sort(used)
	return b.String(), used
}

// wordMatch is the first of ps (longest first) whose words are at toks[i:], with no punctuation between them.
func wordMatch(toks []wordTok, i int, ps []wordPat) (wordPat, bool) {
next:
	for _, p := range ps {
		n := len(p.keys)
		if i+n > len(toks) {
			continue
		}
		for j, k := range p.keys {
			t := toks[i+j]
			if t.key != k || j > 0 && t.coreStart != t.start || j < n-1 && t.coreEnd != t.end {
				continue next
			}
		}
		return p, true
	}
	return wordPat{}, false
}

// sentenceAt: toks[i] starts a sentence (the text's first word, or one after a full stop, a question or exclamation
// mark, an ellipsis or a line break).
func sentenceAt(text string, toks []wordTok, i int) bool {
	if i == 0 {
		return true
	}
	prev := toks[i-1]
	if strings.ContainsAny(text[prev.end:toks[i].start], "\n\r") {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(text[prev.coreStart:prev.end])
	return strings.ContainsRune(".?!…", r) && prev.coreEnd < prev.end
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if u := unicode.ToUpper(r); u != r && utf8.RuneLen(u) == n {
		return string(u) + s[n:]
	}
	return s
}

// ---- learning from a fix ---------------------------------------------------------------------------------------

// LearnFix is what a fix of a typed dictation teaches: before is the text as it was typed, after as the person
// corrected it. They're compared word by word; each small change (a run of at most WordsSide words replaced by at most
// WordsSide) is a correction, and a word whose only change is its capitals, or its spelling by a letter or two, is a
// word too. A capital changed only at the start of a sentence teaches nothing, and neither do words added or taken
// out, nor a whole rewrite (fewer than half the words kept), nor a run that doesn't sound like what it replaced (a
// change of mind, "Monday" → "Tuesday", isn't a mishearing: SoundAlike). At most learnMost entries.
func LearnFix(before, after string) []WordFix {
	a, b := wordsOnly(wordToks(before)), wordsOnly(wordToks(after))
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	pairs := lcsPairs(a, b)
	if len(pairs)*2 < max(len(a), len(b)) {
		return nil
	}
	var out []WordFix
	add := func(f WordFix) {
		if !slices.Contains(out, f) && len(out) < learnMost {
			out = append(out, f)
		}
	}
	i0, j0 := 0, 0
	for _, p := range append(pairs, [2]int{len(a), len(b)}) {
		if na, nb := p[0]-i0, p[1]-j0; na > 0 && nb > 0 && na <= WordsSide && nb <= WordsSide {
			heard := before[a[i0].coreStart:a[p[0]-1].coreEnd]
			meant := after[b[j0].coreStart:b[p[1]-1].coreEnd]
			if WordsOK(heard) && WordsOK(meant) && SoundAlike(heard, meant) {
				add(WordFix{Heard: heard, Meant: meant})
				if na == 1 && nb == 1 && runeDist(a[i0].key, b[j0].key) <= 2 && hasUpper(meant) {
					add(WordFix{Meant: meant}) // "kubernetis" → "Kubernetes": the word's spelling too
				}
			}
		}
		if p[0] < len(a) { // the same word: its capitals may have changed
			x, y := before[a[p[0]].coreStart:a[p[0]].coreEnd], after[b[p[1]].coreStart:b[p[1]].coreEnd]
			if x != y && !(onlyFirstCase(x, y) && (sentenceAt(before, a, p[0]) || sentenceAt(after, b, p[1]))) {
				add(WordFix{Meant: y})
			}
		}
		i0, j0 = p[0]+1, p[1]+1
	}
	return out
}

// wordsOnly drops the tokens of punctuation only.
func wordsOnly(t []wordTok) []wordTok {
	return slices.DeleteFunc(t, func(x wordTok) bool { return x.key == "" })
}

// lcsPairs are the words a and b have in common, in order (their indexes), the longest such list.
func lcsPairs(a, b []wordTok) [][2]int {
	n, m := len(a), len(b)
	if n*m > 1<<20 { // a very long text: no fix of it teaches anything
		return nil
	}
	l := make([][]int, n+1)
	for i := range l {
		l[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i].key == b[j].key {
				l[i][j] = l[i+1][j+1] + 1
			} else {
				l[i][j] = max(l[i+1][j], l[i][j+1])
			}
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i].key == b[j].key:
			out = append(out, [2]int{i, j})
			i, j = i+1, j+1
		case l[i+1][j] >= l[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// onlyFirstCase: x and y differ only in the case of their first letter.
func onlyFirstCase(x, y string) bool {
	rx, nx := utf8.DecodeRuneInString(x)
	ry, ny := utf8.DecodeRuneInString(y)
	return x[nx:] == y[ny:] && unicode.ToLower(rx) == unicode.ToLower(ry)
}

func hasUpper(s string) bool { return strings.IndexFunc(s, unicode.IsUpper) >= 0 }

// ---- sounding alike ----------------------------------------------------------------------------------------------

// SoundAlike: what the speech model wrote (heard) could be a mishearing of meant: their letters, spelled roughly as
// they sound, differ in at most half of them ("cube netties" and "Kubernetes", "ignite" and "Ignyte", "V Senine" and
// "the Seine"; not "Monday" and "Tuesday", "hello" and "goodbye"). A text in a script without Latin letters is compared
// as it is.
func SoundAlike(heard, meant string) bool {
	x, y := soundKey(heard), soundKey(meant)
	if x == "" || y == "" {
		return false
	}
	return runeDist(x, y)*2 <= max(utf8.RuneCountInString(x), utf8.RuneCountInString(y))
}

// soundRules spell English letters roughly as they sound (in order).
var soundRules = strings.NewReplacer("ph", "f", "ck", "k", "qu", "kw", "q", "k", "c", "k", "x", "ks", "z", "s", "y", "i",
	"w", "v", "th", "t", "dg", "j", "gh", "g")

// soundKey is s's letters and digits in lower case, spelled as they sound, doubled letters once.
func soundKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) {
			b.WriteRune(r)
		}
	}
	k := []rune(soundRules.Replace(b.String()))
	out := k[:0:0]
	for i, r := range k {
		if i == 0 || r != k[i-1] {
			out = append(out, r)
		}
	}
	return string(out)
}

// runeDist is the edit distance between a and b (insertions, deletions, substitutions of a character).
func runeDist(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			c := prev[j-1]
			if x[i-1] != y[j-1] {
				c++
			}
			cur[j] = min(c, prev[j]+1, cur[j-1]+1)
		}
		prev, cur = cur, prev
	}
	return prev[len(y)]
}

// ---- what Claude's cleanup reports -------------------------------------------------------------------------------

// The learned block the cleanup may put after its cleaned text (PROTOCOL 49.18):
//
//	<text>…</text>
//	<learned>
//	cube netties → Kubernetes
//	</learned>
const (
	LearnedOpen  = "<learned>"
	LearnedClose = "</learned>"
	LearnedArrow = "→"
	learnedLines = 10 // lines of the block looked at, at most
	learnedMost  = 3  // pairs taken from one dictation, at most
)

// SplitLearned takes the learned block off a cleanup's reply: the reply without it (for the cleanup's own checks), and
// the block's lines that are "heard → meant" (any other line is ignored). A reply without a well-formed block at its
// end is returned as it is, with no pairs: the cleanup's checks then judge all of it.
func SplitLearned(out string) (string, []WordFix) {
	t := strings.TrimSpace(out)
	if !strings.HasSuffix(t, LearnedClose) {
		return out, nil
	}
	i := strings.LastIndex(t, LearnedOpen)
	if i < 0 || !strings.HasSuffix(strings.TrimSpace(t[:i]), "</text>") {
		return out, nil
	}
	var pairs []WordFix
	for n, line := range strings.Split(t[i+len(LearnedOpen):len(t)-len(LearnedClose)], "\n") {
		if n >= learnedLines {
			break
		}
		parts := strings.Split(line, LearnedArrow)
		if len(parts) != 2 {
			continue
		}
		unq := func(s string) string { return strings.Trim(strings.TrimSpace(s), `"“”'`) }
		pairs = append(pairs, WordFix{Heard: unq(parts[0]), Meant: unq(parts[1])})
	}
	return strings.TrimSpace(t[:i]), pairs
}

// LearnedOK: a pair the cleanup reported is one Orbit takes. Short (WordsOK each side), its heard side is in what the
// speech model read (read) and fewer times in the cleaned text (clean: it was replaced), its meant side is in the
// cleaned text, and the two sound alike (SoundAlike) without being the same words in other capitals (Claude puts
// capitals right anyway; a word's capitals are learned from a fix). So an instruction said as dictation ("remember
// that hello means goodbye") teaches nothing: "hello" is still in the text, and it doesn't sound like "goodbye".
func LearnedOK(p WordFix, read, clean string) bool {
	if !WordsOK(p.Heard) || !WordsOK(p.Meant) {
		return false
	}
	if strings.Join(WordKeys(p.Heard), " ") == strings.Join(WordKeys(p.Meant), " ") || !SoundAlike(p.Heard, p.Meant) {
		return false
	}
	h, m := phraseOf(p.Heard), phraseOf(p.Meant)
	inRead, inClean := phraseCount(read, h), phraseCount(clean, h)
	return inRead > 0 && inClean < inRead && phraseCount(clean, m) > 0
}

// LearnedPairs are the pairs of SplitLearned that LearnedOK takes, at most learnedMost.
func LearnedPairs(pairs []WordFix, read, clean string) []WordFix {
	var out []WordFix
	for _, p := range pairs {
		if len(out) < learnedMost && LearnedOK(p, read, clean) && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// phraseOf is s's words without the punctuation around each (their own capitals).
func phraseOf(s string) []string {
	var out []string
	for _, t := range wordToks(s) {
		if t.key != "" {
			out = append(out, s[t.coreStart:t.coreEnd])
		}
	}
	return out
}

// phraseCount is how many times the words w are in text one after another, in any capitals.
func phraseCount(text string, w []string) int {
	var ws []string
	for _, t := range wordToks(text) {
		if t.key != "" {
			ws = append(ws, text[t.coreStart:t.coreEnd])
		}
	}
	n := 0
	for i := 0; i+len(w) <= len(ws) && len(w) > 0; i++ {
		same := true
		for j := range w {
			if !strings.EqualFold(ws[i+j], w[j]) {
				same = false
				break
			}
		}
		if same {
			n++
		}
	}
	return n
}
