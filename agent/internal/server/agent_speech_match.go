// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// speechOption is the answer of a question that spoken words name, or "" when they don't clearly name one (the user
// then picks by hand). Forgiving like a person listening: case, punctuation and filler don't count ("Yes, please." →
// "Yes"); "option two", "number 2", "the second one" and "the last one" pick by place; "yeah" or "haan" pick Yes, "nope"
// or "nahi" No; the first words of an answer pick it when no other answer starts with them ("deploy" → "Deploy now").
// Two answers named, or an answer inside a longer sentence, are no match. The phone's AgentSpeech.matchOption follows
// the same rules (docs/PROTOCOL.md 40).
func speechOption(heard string, options []string) string {
	if len(options) == 0 {
		return ""
	}
	norm := make([]string, len(options))
	for i, o := range options {
		norm[i] = strings.Join(speechWords(o), " ")
	}
	exact := func(s string) string {
		if i := slices.Index(norm, s); i >= 0 && s != "" {
			return options[i]
		}
		return ""
	}
	all := speechWords(heard)
	if len(all) == 0 {
		return ""
	}
	if o := exact(strings.Join(all, " ")); o != "" {
		return o
	}
	var core []string
	for _, w := range all {
		if !speechFillers[w] {
			core = append(core, w)
		}
	}
	// "the second one": the "one" after a place is a filler too
	if len(core) == 2 && core[1] == "one" {
		if _, place := speechPlaces[core[0]]; place || core[0] == "last" {
			core = core[:1]
		}
	}
	if len(core) == 0 {
		return ""
	}
	joined := strings.Join(core, " ")
	if o := exact(joined); o != "" {
		return o
	}
	if len(core) == 1 {
		w := core[0]
		switch {
		case speechYes[w]:
			if o := exact("yes"); o != "" {
				return o
			}
		case speechNo[w]:
			if o := exact("no"); o != "" {
				return o
			}
		}
		n, isNum := speechNumbers[w]
		if !isNum {
			if d, err := strconv.Atoi(w); err == nil && d >= 1 && d <= 9 {
				n, isNum = d-1, true
			}
		}
		if isNum {
			if o := exact(strconv.Itoa(n + 1)); o != "" { // an answer that is that number
				return o
			}
		}
		if w == "last" {
			return options[len(options)-1]
		}
		i, place := speechPlaces[w]
		if !place && isNum {
			i, place = n, true
		}
		if place {
			if i < len(options) {
				return options[i]
			}
			return ""
		}
	}
	// the first words of exactly one answer ("deploy" for "Deploy now")
	found := ""
	for i, o := range norm {
		if strings.HasPrefix(o+" ", joined+" ") {
			if found != "" {
				return ""
			}
			found = options[i]
		}
	}
	return found
}

// speechWords: lower-case words of letters and digits (apostrophes dropped: "let's" → "lets").
func speechWords(s string) []string {
	s = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(s))
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r)
	})
}

var (
	// words that don't change which answer was meant ("yes please", "option two", "I'd go with the second one")
	speechFillers = setOf("um", "umm", "uh", "uhh", "uhm", "er", "erm", "hmm", "hm", "ah", "oh", "ok", "okay", "so", "well",
		"please", "the", "a", "an", "option", "choice", "number", "answer", "i", "choose", "pick", "select", "go", "with",
		"lets", "let", "us", "take", "say", "its", "it", "is", "thanks", "thank", "you", "just", "id", "like", "want", "would",
		"wala", "waala", "wali", "waali", "karo", "kar", "do", "bhai", "toh", "to")
	speechPlaces = map[string]int{"first": 0, "second": 1, "third": 2, "fourth": 3, "fifth": 4, "sixth": 5, "1st": 0, "2nd": 1,
		"3rd": 2, "4th": 3, "5th": 4, "6th": 5, "pehla": 0, "pahla": 0, "pehli": 0, "pahli": 0, "doosra": 1, "dusra": 1,
		"doosri": 1, "dusri": 1, "teesra": 2, "tisra": 2, "teesri": 2, "tisri": 2, "chautha": 3, "chauthi": 3}
	// ("do", two in Hindi, is left out: "kar do" means "do it")
	speechNumbers = map[string]int{"one": 0, "two": 1, "three": 2, "four": 3, "five": 4, "six": 5, "ek": 0, "teen": 2,
		"char": 3, "chaar": 3, "paanch": 4, "panch": 4, "chhe": 5}
	speechYes = setOf("yes", "yeah", "yep", "yup", "sure", "haan", "haa", "han", "ha", "ji", "haanji", "hanji", "jee", "हाँ", "हां", "जी")
	speechNo  = setOf("no", "nope", "nah", "nahi", "nahin", "nai", "na", "mat", "नहीं", "ना")
)

func setOf(ws ...string) map[string]bool {
	m := make(map[string]bool, len(ws))
	for _, w := range ws {
		m[w] = true
	}
	return m
}
