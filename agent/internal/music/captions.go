// SPDX-License-Identifier: GPL-3.0-or-later

package music

import (
	"strings"
	"time"
	"unicode"
)

// Captions turns the text a caption source shows (Windows Live Captions, a browser's live caption, or Orbit's own
// speech model), read again and again as it scrolls and revises itself, into lines of words that keep their id:
// a word the source keeps is the same word on the screen, a new word gets a new id and a small delay so a burst of
// words appears one after another, on the beat when there is one. Each line is then marked featured (drawn big and
// animated) or plain (a subtitle) by Decide. Only the last few lines are kept, in memory, while the music plays.

// Word is one caption word.
type Word struct {
	ID    int    `json:"id"`
	Text  string `json:"t"`
	Delay int    `json:"d,omitempty"` // ms after the update that brought it, for the word-by-word reveal
}

// Line is one caption line.
type Line struct {
	ID       int      `json:"id"`
	Words    []Word   `json:"words"`
	Featured bool     `json:"featured"`      // big and animated; plain: a subtitle line
	Why      []string `json:"why,omitempty"` // the rules that decided it (Decide)
	Done     bool     `json:"done"`          // closed: no more words come to it
}

// Cue is the music at the moment, as the analyzer heard it.
type Cue struct {
	Level float64 // loudness 0..1
	Pulse float64 // the beat's envelope 0..1
	Rise  float64 // how much louder than the quietest moment of the last 3 s (a drop)
	Tempo float64 // BPM, 0 unknown
}

const (
	capKeep      = 48                      // source words tracked
	lineMax      = 10                      // words before a line is cut
	linesKept    = 4                       // lines Captions returns
	histKept     = 40                      // closed lines remembered for repeats
	linePause    = 1500 * time.Millisecond // no new word for this long closes the line
	revealMin    = 90                      // ms between revealed words, at least
	revealMax    = 260
	revealNoBeat = 170
	revealAll    = 450 // ms: every word of one update is showing by then
)

type token struct {
	text, norm string
	brk        bool // the source broke the line after it
}

type tracked struct {
	id   int
	text string
	norm string
	line int
	brk  bool
}

// Captions is not safe for concurrent use.
type Captions struct {
	Approx  bool // the source is Orbit's own speech model: lines are marked approximate
	next    int
	words   []tracked
	lines   []Line
	hist    [][]string
	recent  []bool // the last closed lines: featured without being a hook
	last    time.Time
	lastCue Cue
}

// Reset forgets everything (a new track, or the music stopped).
func (c *Captions) Reset() { *c = Captions{Approx: c.Approx} }

// Lines is the last few lines, oldest first; the last may be open.
func (c *Captions) Lines() []Line {
	out := make([]Line, len(c.lines))
	for i, l := range c.lines {
		l.Words = append([]Word(nil), l.Words...)
		l.Why = append([]string(nil), l.Why...)
		out[i] = l
	}
	return out
}

func tokenize(s string) []token {
	var out []token
	for _, ln := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		f := strings.Fields(ln)
		for i, w := range f {
			n := normWord(w)
			if n == "" && !strings.ContainsAny(w, "♪") {
				continue
			}
			out = append(out, token{text: w, norm: n, brk: i == len(f)-1})
		}
	}
	return out
}

func normWord(w string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(w) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Update takes what the source shows now; it reports whether the lines changed.
func (c *Captions) Update(text string, now time.Time, cue Cue) bool {
	c.lastCue = cue
	toks := tokenize(text)
	if len(toks) > capKeep {
		toks = toks[len(toks)-capKeep:]
	}
	if len(toks) == 0 {
		return c.Tick(now)
	}
	match := align(c.words, toks)
	open := c.openLine()
	// a new word before the last word kept from a closed line revises that line: closed lines don't change
	// (as is one before the open line's first kept word)
	lastClosed, firstOpen := -1, len(toks)
	for j, i := range match {
		if i < 0 {
			continue
		}
		if open == nil || c.words[i].line != open.ID {
			lastClosed = j
		} else if j < firstOpen {
			firstOpen = j
		}
	}
	if firstOpen < len(toks) {
		lastClosed = max(lastClosed, firstOpen)
	}
	var out []tracked
	fresh := 0
	for j, t := range toks {
		if i := match[j]; i >= 0 {
			w := c.words[i]
			w.text, w.brk = t.text, t.brk
			out = append(out, w)
			continue
		}
		if j < lastClosed {
			continue
		}
		if open == nil {
			open = c.newLine()
		}
		c.next++
		out = append(out, tracked{id: c.next, text: t.text, norm: t.norm, line: open.ID, brk: t.brk})
		fresh++
	}
	changed := fresh > 0 || len(out) != len(c.words)
	c.words = out
	// the new words are revealed one by one, but all of them within revealAll: a big chunk never lags the song
	step := revealStep(cue.Tempo)
	if fresh > 0 {
		step = min(step, revealAll/fresh)
	}
	if open == nil {
		return changed
	}
	// the open line's words are the tracked ones still on it, in order; delays for the new ones
	before := map[int]Word{}
	for _, w := range open.Words {
		before[w.ID] = w
	}
	open.Words = open.Words[:0]
	n := 0
	for _, w := range c.words {
		if w.line != open.ID {
			continue
		}
		if old, ok := before[w.id]; ok {
			if old.Text != w.text {
				changed = true
			}
			open.Words = append(open.Words, Word{ID: w.id, Text: w.text})
			continue
		}
		open.Words = append(open.Words, Word{ID: w.id, Text: w.text, Delay: n * step})
		n++
	}
	if len(open.Words) == 0 { // its words were all revised away
		c.lines = c.lines[:len(c.lines)-1]
		return true
	}
	if fresh > 0 {
		c.last = now
	}
	c.split(now)
	if o := c.openLine(); o != nil {
		c.provisional(o)
	}
	return changed
}

// Tick closes the open line after a pause; it reports whether anything changed.
func (c *Captions) Tick(now time.Time) bool {
	if o := c.openLine(); o != nil && !c.last.IsZero() && now.Sub(c.last) >= linePause {
		c.close(o)
		return true
	}
	return false
}

func (c *Captions) openLine() *Line {
	if n := len(c.lines); n > 0 && !c.lines[n-1].Done {
		return &c.lines[n-1]
	}
	return nil
}

func (c *Captions) newLine() *Line {
	c.next++
	c.lines = append(c.lines, Line{ID: c.next})
	if len(c.lines) > linesKept {
		c.lines = append(c.lines[:0], c.lines[len(c.lines)-linesKept:]...)
	}
	return &c.lines[len(c.lines)-1]
}

// split closes the open line at the end of a sentence, a break in the source, or lineMax words; what follows
// starts the next line.
func (c *Captions) split(now time.Time) {
	for {
		o := c.openLine()
		if o == nil {
			return
		}
		cut := -1
		for k, w := range o.Words {
			if k == lineMax-1 || endsSentence(w.Text) || c.brkAfter(w.ID) {
				cut = k
				break
			}
		}
		if cut < 0 {
			return
		}
		rest := append([]Word(nil), o.Words[cut+1:]...)
		o.Words = o.Words[:cut+1]
		c.close(o)
		if len(rest) == 0 {
			return
		}
		nl := c.newLine()
		nl.Words = rest
		for i := range c.words {
			for _, w := range rest {
				if c.words[i].id == w.ID {
					c.words[i].line = nl.ID
				}
			}
		}
	}
}

func (c *Captions) brkAfter(id int) bool {
	for i, w := range c.words {
		if w.id == id {
			return w.brk && i < len(c.words)-1 // the source's last line isn't finished
		}
	}
	return false
}

func endsSentence(w string) bool {
	w = strings.TrimRight(w, `"')]”’`)
	return strings.HasSuffix(w, ".") || strings.HasSuffix(w, "!") || strings.HasSuffix(w, "?") || strings.HasSuffix(w, "…")
}

// close decides the line and remembers it for repeats.
func (c *Captions) close(l *Line) {
	l.Done = true
	norm := lineNorm(l.Words)
	seen := c.seen(norm)
	recent := 0
	for _, r := range c.recent {
		if r {
			recent++
		}
	}
	l.Featured, l.Why = Decide(lineText(l.Words), seen, c.lastCue, recent)
	if c.Approx {
		l.Why = append(l.Why, "approximate")
	}
	hook := seen >= 1
	c.recent = append(c.recent, l.Featured && !hook)
	if len(c.recent) > 2 {
		c.recent = c.recent[len(c.recent)-2:]
	}
	if len(norm) > 0 {
		c.hist = append(c.hist, norm)
		if len(c.hist) > histKept {
			c.hist = c.hist[len(c.hist)-histKept:]
		}
	}
}

// provisional marks the open line featured early when it starts like a line heard before (the hook coming back).
func (c *Captions) provisional(l *Line) {
	norm := lineNorm(l.Words)
	l.Featured, l.Why = false, nil
	if len(norm) < 3 {
		return
	}
	for _, h := range c.hist {
		if len(h) >= len(norm) && equalWords(h[:len(norm)], norm) {
			l.Featured, l.Why = true, []string{"hook"}
			return
		}
	}
}

// seen counts the remembered lines like norm.
func (c *Captions) seen(norm []string) int {
	n := 0
	for _, h := range c.hist {
		if similar(h, norm) {
			n++
		}
	}
	return n
}

func lineNorm(ws []Word) []string {
	var out []string
	for _, w := range ws {
		if n := normWord(w.Text); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func lineText(ws []Word) string {
	parts := make([]string, len(ws))
	for i, w := range ws {
		parts[i] = w.Text
	}
	return strings.Join(parts, " ")
}

func equalWords(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// similar: two lines of at least two words share 75% of their words (the longer line's count).
func similar(a, b []string) bool {
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	set := map[string]int{}
	for _, w := range a {
		set[w]++
	}
	common := 0
	for _, w := range b {
		if set[w] > 0 {
			set[w]--
			common++
		}
	}
	return float64(common) >= 0.75*float64(max(len(a), len(b)))
}

func revealStep(tempo float64) int {
	if tempo <= 0 {
		return revealNoBeat
	}
	half := int(30000 / tempo) // half a beat in ms
	return max(revealMin, min(revealMax, half))
}

// align maps each new token to the tracked word it is (-1: a new word) by the longest common subsequence of their
// normalised forms.
func align(old []tracked, toks []token) []int {
	n, m := len(old), len(toks)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i].norm == toks[j].norm {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	match := make([]int, m)
	for j := range match {
		match[j] = -1
	}
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case old[i].norm == toks[j].norm:
			match[j] = i
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			i++
		default:
			j++
		}
	}
	return match
}

// ---- featured or plain --------------------------------------------------------------------------------------

// The rules Decide weighs (PROTOCOL 58.3 lists them). A line heard before is the hook and always featured; any
// other line is featured at 2 points, or 3 while one of the last two lines was featured without being a hook (so
// the screen doesn't animate everything).
const (
	WhyHook    = "hook"    // the line was heard before in this track (its second time and after)
	WhyChant   = "chant"   // mostly vocables: oh, la, na, yeah, hey… (+2)
	WhyDrop    = "drop"    // the music jumped up as the line came: Cue.Rise ≥ 0.25 (+2)
	WhyPunchy  = "punchy"  // 4 words or fewer over loud music or a beat (+1)
	WhyExclaim = "exclaim" // an exclamation mark (+1)
	WhyEmotion = "emotion" // a strong feeling word over music that isn't quiet (+1)
	WhyLoud    = "loud"    // very loud music and 8 words or fewer (+1)
	WhyLong    = "long"    // more than 12 words reads as a subtitle (-2)
)

var vocables = map[string]bool{"oh": true, "ooh": true, "oooh": true, "ah": true, "aah": true, "la": true, "na": true,
	"yeah": true, "hey": true, "whoa": true, "woah": true, "da": true, "ay": true, "ayy": true, "eh": true, "uh": true,
	"mm": true, "mmm": true, "ho": true, "oh-oh": true, "yo": true, "hoo": true}

var emotionWords = map[string]bool{"love": true, "heart": true, "cry": true, "crying": true, "tears": true,
	"forever": true, "never": true, "alive": true, "free": true, "fire": true, "dance": true, "tonight": true,
	"baby": true, "soul": true, "dream": true, "dreams": true, "pain": true, "lonely": true, "goodbye": true,
	"hold": true, "fly": true, "burn": true, "scream": true, "feel": true, "high": true, "together": true}

// Decide marks a closed caption line featured or plain. seen is how many earlier lines of the track were like it;
// recent how many of the last two lines were featured without being a hook. why names the rules that counted.
func Decide(text string, seen int, cue Cue, recent int) (featured bool, why []string) {
	var words []string
	for _, w := range strings.Fields(text) {
		if n := normWord(w); n != "" {
			words = append(words, n)
		}
	}
	if len(words) == 0 {
		return false, nil
	}
	if seen >= 1 {
		return true, []string{WhyHook}
	}
	score := 0
	add := func(pts int, rule string) {
		score += pts
		why = append(why, rule)
	}
	voc := 0
	emo := false
	for _, w := range words {
		if vocables[w] {
			voc++
		}
		if emotionWords[w] {
			emo = true
		}
	}
	if len(words) >= 2 && float64(voc) >= 0.6*float64(len(words)) {
		add(2, WhyChant)
	}
	if cue.Rise >= 0.25 {
		add(2, WhyDrop)
	}
	if len(words) <= 4 && (cue.Level >= 0.5 || cue.Pulse >= 0.5) {
		add(1, WhyPunchy)
	}
	if strings.Contains(text, "!") {
		add(1, WhyExclaim)
	}
	if emo && cue.Level >= 0.35 {
		add(1, WhyEmotion)
	}
	if cue.Level >= 0.75 && len(words) <= 8 {
		add(1, WhyLoud)
	}
	if len(words) > 12 {
		add(-2, WhyLong)
	}
	need := 2
	if recent > 0 {
		need = 3
	}
	if score >= need {
		return true, why
	}
	return false, nil
}
