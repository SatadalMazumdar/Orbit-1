// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Dictation (PROTOCOL 49.18): while a Dictation shortcut is held (or between two presses), everything said is text
// for the app in front, never a command or a question. Dictation turns that audio into the text:
//
//   - the voice detector marks pieces of speech; a piece ends at a pause (the detector's 0.4 s of quiet and
//     dictPause more) or at dictPiece, and is read then, while the person goes on speaking, so a long dictation
//     doesn't leave all the reading for the end. A read piece's audio is let go: only its text is kept.
//   - the read is Final's (the speech model chosen in Settings, in the languages chosen there), else Engine's (the
//     light model). When Final fails or hears no words, Engine's reading of the piece stands.
//   - while a piece goes on, its newest dictWindow is read by Engine for the island (Live), at most every
//     (audio read) / dictCost, so the cost stays flat however long someone talks.
//
// Text reads the piece still going on and returns everything, tidied (Tidy). Nothing is a command here: Dictation
// never looks for "Orbit" or for a question, and it isn't a Session. Like Session it counts in samples, not wall
// time: the same audio always gives the same result.
type Dictation struct {
	Engine Transcriber // the light model: the words on the island, and a piece's reading when Final has none
	VAD    Detector
	Final  Transcriber // the chosen model (nil: Engine reads every piece)
	// Live gets the words so far as they're said (the pieces read, then the one going on as far as it's read).
	Live func(text string)

	pre      []float32 // the newest quiet, kept to go in front of the next piece (the detector notices speech late)
	piece    []float32 // the piece going on (nil: none)
	speaking bool
	quiet    int // samples since the detector went quiet in the piece (0: it hears speech)
	partAt   int // len(piece) when it was last read for the island
	partial  string
	parts    []string
	shown    string
}

const (
	dictPause = Rate / 5  // a piece ends after the detector's quiet and this much more (about 0.6 s of quiet in all)
	dictPiece = Rate * 20 // a piece longer than this is read and a new one starts (the Whispers read at most 28 s)
)

// Feed takes captured audio, any amount. A piece that ends is read before Feed returns.
func (d *Dictation) Feed(samples []float32) {
	for len(samples) > 0 {
		n := min(len(samples), feedStep)
		d.step(samples[:n], n == len(samples))
		samples = samples[n:]
	}
}

// step feeds one piece of audio. last: no more audio is waiting behind it, so there's time to read for the island.
func (d *Dictation) step(chunk []float32, last bool) {
	d.VAD.Accept(chunk)
	on := d.VAD.Speaking()
	if d.piece == nil {
		if !on {
			d.pre = append(d.pre, chunk...)
			if len(d.pre) > 2*preRoll {
				d.pre = append(d.pre[:0], d.pre[len(d.pre)-preRoll:]...)
			}
			return
		}
		d.piece = append(d.piece, d.pre[max(0, len(d.pre)-preRoll):]...)
		d.pre, d.quiet, d.partAt, d.partial = d.pre[:0], 0, 0, ""
	}
	d.piece = append(d.piece, chunk...)
	if on {
		d.quiet = 0
	} else {
		d.quiet += len(chunk)
	}
	switch {
	case d.quiet >= dictPause, len(d.piece) >= dictPiece:
		d.end()
	case last && on && len(d.piece)-d.partAt >= max(partialEvery, min(len(d.piece), dictWindow)/dictCost):
		d.partAt = len(d.piece)
		if t, err := d.Engine.Transcribe(d.piece[max(0, len(d.piece)-dictWindow):]); err == nil {
			d.partial = strings.TrimSpace(t)
			d.show()
		}
	}
}

// end reads the piece going on (if any) and keeps its text.
func (d *Dictation) end() {
	if d.piece == nil {
		return
	}
	if t := d.read(d.piece); t != "" {
		d.parts = append(d.parts, t)
	}
	d.piece, d.partial, d.quiet = nil, "", 0
	d.VAD.Reset()
	d.show()
}

// read is a piece's text: Final's reading, else Engine's.
func (d *Dictation) read(piece []float32) string {
	if d.Final != nil {
		if t, err := d.Final.Transcribe(piece); err == nil && HasWords(t) {
			return strings.TrimSpace(t)
		}
	}
	if t, err := d.Engine.Transcribe(piece); err == nil {
		return strings.TrimSpace(t)
	}
	return ""
}

// So is the text so far, as Live shows it (not tidied).
func (d *Dictation) So() string {
	all := d.parts
	if d.partial != "" {
		all = append(all[:len(all):len(all)], d.partial)
	}
	return strings.Join(all, " ")
}

func (d *Dictation) show() {
	if t := d.So(); t != d.shown && d.Live != nil {
		d.shown = t
		d.Live(t)
	}
}

// Text reads what is still going on and returns the whole dictation, tidied ("" when nothing was said).
func (d *Dictation) Text() string {
	d.end()
	return Tidy(strings.Join(d.parts, " "))
}

// ---- tidying ---------------------------------------------------------------------------------------------------

// dictFillers are filler sounds dropped when they stand alone ("um, so" → "so").
var dictFillers = map[string]bool{"um": true, "umm": true, "uh": true, "uhh": true, "uhm": true, "erm": true,
	"hmm": true, "hm": true, "hmmm": true}

// dictNoise is what a speech model writes for sounds that aren't words: "[BLANK_AUDIO]", "[Music]", "(music)",
// "(upbeat music)", "*laughs*", "♪". Brackets in parentheses only of one or two words: a longer one may be
// something said.
var dictNoise = regexp.MustCompile(`\[[^\]]*\]|\(\s*[\p{L}'-]+(?:\s+[\p{L}'-]+)?\s*\)|\*[^*\s][^*]*\*|[♪♫]+`)

// Tidy is dictated text as it's typed, small and predictable: the model's noises ("[BLANK_AUDIO]", "(music)") and
// filler sounds standing alone ("um", "uh", "erm", "hmm") go, one space between words, the first letter a capital,
// and a space after the last word so the next dictation doesn't run into it. Punctuation is the model's (a filler's
// full stop or question mark goes to the word before it); no word is rewritten. Line breaks the model wrote stay.
// "" when nothing is left.
func Tidy(text string) string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if l := tidyLine(line); l != "" {
			lines = append(lines, l)
		}
	}
	out := strings.Join(lines, "\n")
	if out == "" {
		return ""
	}
	for i, r := range out { // the first letter a capital (scripts without capitals, like Devanagari, stay as they are)
		if unicode.IsLetter(r) {
			if u := unicode.ToUpper(r); u != r && utf8.RuneLen(u) == utf8.RuneLen(r) {
				out = out[:i] + string(u) + out[i+utf8.RuneLen(r):]
			}
			break
		}
		if !unicode.IsPunct(r) && !unicode.IsSpace(r) { // a digit or a symbol first: leave it
			break
		}
	}
	return out + " "
}

// tidyLine is one line of Tidy, without the capital and the closing space.
func tidyLine(line string) string {
	var keep []string
	for _, w := range strings.Fields(dictNoise.ReplaceAllString(line, " ")) {
		core := strings.TrimRight(w, dictMarks)
		if core != "" && !dictFillers[strings.ToLower(core)] {
			keep = append(keep, w)
			continue
		}
		// a filler, or marks a noise left behind: a full stop, question or exclamation mark goes to the word before
		// (unless it has one), a comma goes with it
		end := strings.Trim(w[len(core):], ",;:")
		if n := len(keep); n > 0 && end != "" {
			if prev := strings.TrimRight(keep[n-1], ",;:"); !sentenceEnd(prev) {
				keep[n-1] = prev + end
			}
		}
	}
	return strings.Join(keep, " ")
}

// dictMarks are the marks that may follow a word.
const dictMarks = ",.?!;:…"

// sentenceEnd: s ends with a full stop, a question or exclamation mark, or an ellipsis.
func sentenceEnd(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return strings.ContainsRune(".?!…", r)
}
