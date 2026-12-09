// SPDX-License-Identifier: GPL-3.0-or-later

package intent

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Turning a sentence into words the matchers read: lowercase, contractions spelled out, punctuation gone, numbers
// in words as digits ("twenty five" → "25") and every length of time as one token "#d<seconds>" ("an hour and a
// half" → "#d5400", "25 min" → "#d1500", "1h30" → "#d5400").

// contractions are spelled out before punctuation goes ("i'm leaving" → "i am leaving"), whole words only.
var (
	contractions = map[string]string{"i'm": "i am", "im": "i am", "i'll": "i will", "i'd": "i would",
		"don't": "do not", "dont": "do not", "can't": "can not", "won't": "will not", "what's": "what is",
		"where's": "where is", "wheres": "where is", "it's": "it is", "let's": "let us", "we're": "we are",
		"you're": "you are", "that's": "that is", "isn't": "is not"}
	contraction = regexp.MustCompile(`\b[a-z]+'?[a-z]*\b`)
)

// words is text as lowercase words: possessives dropped ("desk's" → "desk"), hyphens split ("twenty-five"), a
// decimal point kept between digits ("1.5").
func words(text string) []string {
	t := strings.ToLower(text)
	t = strings.NewReplacer("’", "'", "‘", "'", "`", "'").Replace(t)
	t = contraction.ReplaceAllStringFunc(t, func(w string) string {
		if c, ok := contractions[w]; ok {
			return c
		}
		return w
	})
	t = possessive.ReplaceAllString(t, "$1")
	var b strings.Builder
	rs := []rune(t)
	for i, r := range rs {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+':
			b.WriteRune(r)
		case r == '.' && i > 0 && i+1 < len(rs) && isDigit(rs[i-1]) && isDigit(rs[i+1]):
			b.WriteRune(r)
		case r == '\'':
			// "o'clock" and leftovers: the apostrophe goes, the letters stay together
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}

var possessive = regexp.MustCompile(`([a-z0-9])'s\b`)

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// Numbers in words.
var (
	ones = map[string]int{"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
		"eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
		"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19}
	tens = map[string]int{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70,
		"eighty": 80, "ninety": 90}
)

// numberAt reads a number in words at w[i:] ("twenty five", "a hundred and twenty", "ninety"): its value and how
// many words it took (0: none).
func numberAt(w []string, i int) (int, int) {
	j, v := i, 0
	small := func() bool { // 1..99 at j
		if j >= len(w) {
			return false
		}
		if t, ok := tens[w[j]]; ok {
			v += t
			j++
			if j < len(w) {
				if o, ok := ones[w[j]]; ok && o > 0 && o < 10 {
					v += o
					j++
				}
			}
			return true
		}
		if o, ok := ones[w[j]]; ok {
			v += o
			j++
			return true
		}
		return false
	}
	switch {
	case (w[j] == "a" || w[j] == "an") && j+1 < len(w) && w[j+1] == "hundred":
		v, j = 100, j+2
	case small():
		if j < len(w) && w[j] == "hundred" {
			v *= 100
			j++
		} else {
			return v, j - i
		}
	default:
		return 0, 0
	}
	// "… hundred [and] twenty five"
	k := j
	if k < len(w) && w[k] == "and" {
		k++
	}
	save, sv := j, v
	j = k
	if !small() {
		return sv, save - i
	}
	return v, j - i
}

// compact is a length of time written as one word: "25min", "1h30", "1h30m", "90s", "1.5h".
var compact = regexp.MustCompile(`^(\d+(?:\.\d+)?)(h|hr|hrs|hours?|m|min|mins|minutes?|s|sec|secs|seconds?)(?:(\d+)(m|min|mins|minutes?|s|sec|secs|seconds?)?)?$`)

// unitSec is how many seconds a unit word is; the one-letter units only right after a number.
func unitSec(w string, afterNum bool) int {
	switch w {
	case "hour", "hours", "hr", "hrs":
		return 3600
	case "minute", "minutes", "min", "mins":
		return 60
	case "second", "seconds", "sec", "secs":
		return 1
	case "h":
		if afterNum {
			return 3600
		}
	case "m":
		if afterNum {
			return 60
		}
	case "s":
		if afterNum {
			return 1
		}
	}
	return 0
}

// numbers turns numbers in words into digits and splits compact lengths of time ("1h30" → "1 h 30 m").
func numbers(w []string) []string {
	var out []string
	for i := 0; i < len(w); {
		if m := compact.FindStringSubmatch(w[i]); m != nil {
			out = append(out, m[1], m[2])
			if m[3] != "" {
				u := m[4]
				if u == "" { // "1h30": minutes after hours, seconds after minutes
					u = "m"
					if unitSec(m[2], true) == 60 {
						u = "s"
					}
				}
				out = append(out, m[3], u)
			}
			i++
			continue
		}
		if v, k := numberAt(w, i); k > 0 {
			out = append(out, strconv.Itoa(v))
			i += k
			continue
		}
		out = append(out, w[i])
		i++
	}
	return out
}

// fixed are lengths of time said as a phrase.
var fixed = []struct {
	words []string
	sec   int
}{
	{[]string{"half", "of", "an", "hour"}, 1800}, {[]string{"half", "an", "hour"}, 1800}, {[]string{"half", "a", "hour"}, 1800},
	{[]string{"a", "half", "hour"}, 1800}, {[]string{"half", "hour"}, 1800},
	{[]string{"half", "a", "minute"}, 30}, {[]string{"a", "half", "minute"}, 30}, {[]string{"half", "minute"}, 30},
	{[]string{"a", "quarter", "of", "an", "hour"}, 900}, {[]string{"a", "quarter", "of", "a", "hour"}, 900},
	{[]string{"quarter", "of", "an", "hour"}, 900}, {[]string{"quarter", "of", "a", "hour"}, 900},
	{[]string{"a", "quarter", "hour"}, 900}, {[]string{"quarter", "hour"}, 900},
	{[]string{"3", "quarters", "of", "an", "hour"}, 2700}, {[]string{"3", "quarter", "of", "an", "hour"}, 2700},
	{[]string{"3", "quarters", "of", "a", "hour"}, 2700},
}

func hasAt(w []string, i int, seq ...string) bool {
	if i+len(seq) > len(w) {
		return false
	}
	for k, s := range seq {
		if w[i+k] != s {
			return false
		}
	}
	return true
}

// amountAt reads how many of a unit at w[i:]: a number, "a" / "an" (1), "a couple of" (2); "a few" isn't one.
func amountAt(w []string, i int) (float64, int, bool) {
	switch {
	case hasAt(w, i, "a", "couple", "of"):
		return 2, 3, true
	case hasAt(w, i, "couple", "of"), hasAt(w, i, "a", "couple"):
		return 2, 2, true
	case i < len(w) && (w[i] == "a" || w[i] == "an"):
		return 1, 1, true
	case i < len(w):
		if f, err := strconv.ParseFloat(w[i], 64); err == nil && f >= 0 && !strings.HasPrefix(w[i], "+") {
			return f, 1, true
		}
	}
	return 0, 0, false
}

// durationAt reads a length of time at w[i:]: seconds and how many words it took (0: none). "1 hour and 30
// minutes", "an hour and a half", "2 and a half hours", "half an hour", "90 seconds".
func durationAt(w []string, i int) (int, int) {
	for _, f := range fixed {
		if hasAt(w, i, f.words...) {
			return f.sec, len(f.words)
		}
	}
	n, k, ok := amountAt(w, i)
	if !ok {
		return 0, 0
	}
	j := i + k
	half := false
	if hasAt(w, j, "and", "a", "half") {
		half, j = true, j+3
	}
	if j >= len(w) {
		return 0, 0
	}
	u := unitSec(w[j], true)
	if u == 0 {
		return 0, 0
	}
	j++
	if !half && hasAt(w, j, "and", "a", "half") {
		half, j = true, j+3
	}
	if half {
		n += 0.5
	}
	sec := n * float64(u)
	// "1 hour [and] 30 minutes", "2 minutes 30 seconds"
	k2 := j
	if k2 < len(w) && w[k2] == "and" {
		k2++
	}
	if m, mk, ok := amountAt(w, k2); ok && !half && k2+mk < len(w) {
		if u2 := unitSec(w[k2+mk], true); u2 > 0 && u2 < u {
			sec += m * float64(u2)
			j = k2 + mk + 1
		}
	}
	if sec <= 0 || sec > 1e7 {
		return 0, 0
	}
	return int(math.Round(sec)), j - i
}

// durations replaces every length of time with "#d<seconds>".
func durations(w []string) []string {
	var out []string
	for i := 0; i < len(w); {
		if sec, k := durationAt(w, i); k > 0 {
			out = append(out, "#d"+strconv.Itoa(sec))
			i += k
			continue
		}
		out = append(out, w[i])
		i++
	}
	return out
}

// Words around a request that change nothing: "hey Orbit, could you please …", "… for me, thanks".
var (
	politeLead = [][]string{
		{"would", "you", "mind"}, {"i", "want", "you", "to"}, {"i", "need", "you", "to"}, {"i", "would", "like", "you", "to"},
		{"i", "would", "like", "to"}, {"i", "want", "to"}, {"go", "ahead", "and"}, {"can", "you"}, {"could", "you"},
		{"would", "you"}, {"will", "you"}, {"can", "u"}, {"let", "us"}, {"hey"}, {"hi"}, {"hello"}, {"ok"}, {"okay"},
		{"orbit"}, {"please"}, {"pls"}, {"kindly"}, {"just"}, {"quickly"}, {"so"}, {"um"}, {"uh"}, {"and"}, {"now"},
	}
	politeTail = [][]string{
		{"thank", "you"}, {"thanks"}, {"please"}, {"pls"}, {"for", "me"}, {"right", "now"}, {"now"}, {"asap"},
		{"would", "you"}, {"will", "you"}, {"ok"}, {"okay"},
	}
)

// polite strips the words of politeness at both ends.
func polite(w []string) []string {
	for again := true; again && len(w) > 0; {
		again = false
		for _, p := range politeLead {
			if len(p) < len(w) && hasAt(w, 0, p...) {
				w, again = w[len(p):], true
				break
			}
		}
		for _, p := range politeTail {
			if len(p) < len(w) && hasAt(w, len(w)-len(p), p...) && !(p[0] == "now" && w[len(w)-2] == "from") {
				w, again = w[:len(w)-len(p)], true
				break
			}
		}
	}
	return w
}

// HumanDelay is a delay for people, as the dashboard writes it: 45 → "45 s", 1800 → "30 min", 5400 → "1 h 30 min".
func HumanDelay(sec int) string {
	if sec < 60 {
		return strconv.Itoa(max(sec, 0)) + " s"
	}
	m := int(math.Round(float64(sec) / 60))
	h := m / 60
	switch {
	case h > 0 && m%60 > 0:
		return strconv.Itoa(h) + " h " + strconv.Itoa(m%60) + " min"
	case h > 0:
		return strconv.Itoa(h) + " h"
	}
	return strconv.Itoa(m) + " min"
}
