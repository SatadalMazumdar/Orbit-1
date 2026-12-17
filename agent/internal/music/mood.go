// SPDX-License-Identifier: GPL-3.0-or-later

package music

import (
	"strings"
)

// Moods. The music screen has one theme for each (colours, motion, caption style; PROTOCOL 58.4).
const (
	Calm      = "calm"      // soft, slow, no strong beat: piano, ambient, lo-fi
	Sad       = "sad"       // slow, dark and quiet: ballads
	Upbeat    = "upbeat"    // a steady mid-tempo beat: pop, funk, rock
	Energetic = "energetic" // fast, loud, bright, heavy bass: EDM, drum and bass, metal
)

// Moods lists them in the order the screens offer them.
var Moods = []string{Calm, Sad, Upbeat, Energetic}

// ValidMood: one of Moods.
func ValidMood(m string) bool {
	for _, x := range Moods {
		if x == m {
			return true
		}
	}
	return false
}

// Scores rates each mood for f (higher is likelier). Plain weighted rules over the features, no model: tempo and
// beat strength separate the beat moods from the others, loudness, brightness and bass separate within each pair.
// hint is the track's title, artist and app joined (lower case words that lean one way: "remix", "lofi", "sad").
func Scores(f Features, hint string) map[string]float64 {
	tempo := f.Tempo
	fast := clamp01((tempo - 100) / 40)   // 100 → 0, 140 → 1
	mid := 1 - clamp01(abs(tempo-112)/30) // peaks at 112 BPM
	slow := clamp01((105 - tempo) / 35)   // 105 → 0, 70 → 1
	if tempo == 0 {
		fast, mid, slow = 0, 0, 1
	}
	beat := clamp01(f.BeatStrength / 0.5)
	s := map[string]float64{
		Energetic: 1.4*fast*beat + 1.2*f.Energy + 0.8*f.Brightness + 1.2*f.Bass + 0.3*clamp01(f.Onsets/2.5) - 0.6,
		Upbeat:    1.4*mid*beat + 0.8*beat + 0.8*f.Energy + 0.5*f.Brightness - 0.5*f.Bass - 0.6,
		Calm:      0.9*(1-beat) + 0.7*slow + 0.8*(1-f.Energy) + 1.2*f.Brightness - 0.4*f.Dynamics - 0.6,
		Sad:       0.7*(1-beat) + 0.8*slow + 1.0*(1-f.Energy) + 2.0*(0.35-f.Brightness) - 0.3,
	}
	for m, w := range hintLean(hint) {
		s[m] += w
	}
	return s
}

// hintWords lean a mood when the title, artist or app has them.
var hintWords = map[string][]string{
	Energetic: {"remix", "edm", "bass", "dubstep", "techno", "trance", "house", "club", "rave", "festival", "drop", "hardstyle", "dnb", "metal", "workout", "phonk"},
	Upbeat:    {"dance", "party", "summer", "happy", "funk", "disco", "pop", "groove", "sunshine", "feat"},
	Calm:      {"lofi", "lo-fi", "chill", "sleep", "ambient", "piano", "relax", "study", "acoustic", "meditation", "rain", "jazz", "calm"},
	Sad:       {"sad", "cry", "tears", "lonely", "alone", "broken", "heartbreak", "goodbye", "miss you", "rain", "slowed", "ballad"},
}

func hintLean(hint string) map[string]float64 {
	out := map[string]float64{}
	h := " " + strings.ToLower(hint) + " "
	for m, words := range hintWords {
		for _, w := range words {
			if strings.Contains(h, w) {
				out[m] += 0.35
			}
		}
		out[m] = min(out[m], 0.7)
	}
	return out
}

// Classify is the likeliest mood for f.
func Classify(f Features, hint string) string {
	s := Scores(f, hint)
	best := Calm
	for _, m := range Moods {
		if s[m] > s[best] {
			best = m
		}
	}
	return best
}

// MoodTracker smooths Classify over time: a mood is taken after 6 s of music, and changes only when another has
// won three readings in a row (Update is called every 2 s), so one loud bar doesn't flip the theme.
type MoodTracker struct {
	cur    string
	cand   string
	streak int
}

// moodStreak readings in a row change the mood; moodFirst seconds of music give the first one.
const (
	moodStreak = 3
	moodFirst  = 6.0
)

// Update takes a reading and returns the mood now ("" until enough music was heard).
func (t *MoodTracker) Update(f Features, hint string) string {
	if f.Seconds < moodFirst && t.cur == "" {
		return ""
	}
	if f.Seconds < 1 { // silence: keep what we had
		return t.cur
	}
	m := Classify(f, hint)
	if t.cur == "" {
		t.cur = m
		return m
	}
	if m == t.cur {
		t.cand, t.streak = "", 0
		return t.cur
	}
	if m == t.cand {
		t.streak++
	} else {
		t.cand, t.streak = m, 1
	}
	if t.streak >= moodStreak {
		t.cur, t.cand, t.streak = m, "", 0
	}
	return t.cur
}

// Mood is the current mood ("" none yet).
func (t *MoodTracker) Mood() string { return t.cur }

// Reset forgets the mood (a new track).
func (t *MoodTracker) Reset() { *t = MoodTracker{} }

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
