// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Spoken spells out what a voice reads wrong as written. The natural voice reads raw text and garbles a few forms
// that Windows' voice expands itself ("4.9.2", "$12.50"); spelled out, both read them the same. A short table, each
// rule found by reading the voice's output back through the speech model, not a general text normaliser.
func Spoken(s string) string {
	for _, r := range spokenRules {
		s = r.re.ReplaceAllStringFunc(s, r.to)
	}
	return s
}

type spokenRule struct {
	re *regexp.Regexp
	to func(string) string
}

var currencies = map[string][2]string{"$": {"dollar", "cent"}, "€": {"euro", "cent"}, "£": {"pound", "penny"}}

var spokenRules = []spokenRule{
	// money: "$12.50" → "12 dollars 50 cents", "€1" → "1 euro", "$1,200" → "1200 dollars"
	{regexp.MustCompile(`[$€£](\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d{2}))?\b`), func(m string) string {
		_, n := utf8.DecodeRuneInString(m)
		names, rest := currencies[m[:n]], m[n:]
		whole, cents, _ := strings.Cut(strings.ReplaceAll(rest, ",", ""), ".")
		out := whole + " " + plural(names[0], whole)
		if c := strings.TrimLeft(cents, "0"); c != "" {
			sub := names[1]
			if sub == "penny" {
				sub = map[bool]string{true: "penny", false: "pence"}[c == "1"]
			} else {
				sub = plural(sub, c)
			}
			out += " " + c + " " + sub
		}
		return out
	}},
	// a version: "4.9.2" → "4 point 9 point 2", "v2.0.3" → "version 2 point 0 point 3" (two parts are a number)
	{regexp.MustCompile(`\b[vV]?\d+(?:\.\d+){2,}\b`), func(m string) string {
		v := strings.TrimLeft(m, "vV")
		out := strings.ReplaceAll(v, ".", " point ")
		if v != m {
			out = "version " + out
		}
		return out
	}},
	// a decimal: "3.14" → "3 point 1 4" (read "three five" and "three, fourteen" as written)
	{regexp.MustCompile(`\b\d+\.\d+\b`), func(m string) string {
		whole, frac, _ := strings.Cut(m, ".")
		return whole + " point " + strings.Join(strings.Split(frac, ""), " ")
	}},
	// "2x faster" → "2 times faster" (the x is dropped)
	{regexp.MustCompile(`\b(\d+)x\b`), func(m string) string { return strings.TrimSuffix(m, "x") + " times" }},
	// "21°C" → "21 degrees Celsius" (read "twenty one C")
	{regexp.MustCompile(`\s?°\s?([CF]\b)?`), func(m string) string {
		switch strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(m), "°")) {
		case "C":
			return " degrees Celsius"
		case "F":
			return " degrees Fahrenheit"
		}
		return " degrees"
	}},
	// abbreviations read letter by letter or misread ("E G", "Vest", "Cus busus")
	{regexp.MustCompile(`(?i)\be\.g\.|\bi\.e\.|\bvs\.?(?:\s|$)|\bC\+\+`), func(m string) string {
		switch k := strings.ToLower(strings.TrimSpace(m)); {
		case k == "e.g.":
			return "for example"
		case k == "i.e.":
			return "that is"
		case k == "c++":
			return "C plus plus"
		default: // vs, vs.
			return "versus" + m[len(strings.TrimRight(m, " \t\n")):]
		}
	}},
}

func plural(word, n string) string {
	if n == "1" {
		return word
	}
	return word + "s"
}
