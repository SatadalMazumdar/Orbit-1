// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// dictModel reads audio as the texts of the utterances in it (audio as in voice_test.go: an utterance's samples are
// its number / 100), in order; with err set it fails. It counts readings and the longest one.
type dictModel struct {
	texts   map[int]string
	err     error
	reads   int
	longest int
}

func (m *dictModel) Transcribe(samples []float32) (string, error) {
	m.reads++
	m.longest = max(m.longest, len(samples))
	if m.err != nil {
		return "", m.err
	}
	var ids []int
	for _, v := range samples {
		if id := int(v*100 + 0.5); v != 0 && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	var out []string
	for _, id := range ids {
		if t := m.texts[id]; t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, " "), nil
}

// say feeds an utterance (0: quiet) for secs in 10 ms packets, like a microphone.
func say(d *Dictation, id int, secs float64) {
	pkt := make([]float32, Rate/100)
	for i := range pkt {
		pkt[i] = float32(id) / 100
	}
	for range int(secs * 100) {
		d.Feed(pkt)
	}
}

// Each piece is read at its pause, while the person goes on speaking, by the chosen model; the light model only
// shows the words as they're said. At the end the rest is read and it all comes back tidied.
func TestDictationPieces(t *testing.T) {
	light := &dictModel{texts: map[int]string{1: "hello there", 2: "how are", 3: "you"}}
	final := &dictModel{texts: map[int]string{1: "um, hello there.", 2: "How are you doing?", 3: "Fine [BLANK_AUDIO]"}}
	var live []string
	d := &Dictation{Engine: light, VAD: &fakeVAD{}, Final: final, Live: func(s string) { live = append(live, s) }}
	say(d, 1, 2)
	say(d, 0, 1) // a pause: the first piece is read now
	if final.reads != 1 {
		t.Fatalf("the first piece wasn't read at its pause: %d readings", final.reads)
	}
	say(d, 2, 1.5)
	if !slices.Contains(live, "um, hello there. how are") {
		t.Errorf("live words: %q", live)
	}
	say(d, 0, 1)
	say(d, 3, 1) // still speaking when it stops
	if got := d.Text(); got != "Hello there. How are you doing? Fine " {
		t.Errorf("text: %q", got)
	}
	if final.reads != 3 {
		t.Errorf("final readings: %d", final.reads)
	}
}

// Without the chosen model (or when it fails, or hears nothing), the light model's reading of the piece stands.
func TestDictationFallback(t *testing.T) {
	light := &dictModel{texts: map[int]string{1: "send it on friday"}}
	for _, final := range []Transcriber{nil, &dictModel{err: errors.New("slow")}, &dictModel{texts: map[int]string{}}} {
		d := &Dictation{Engine: light, VAD: &fakeVAD{}, Final: final}
		say(d, 1, 2)
		say(d, 0, 1)
		if got := d.Text(); got != "Send it on friday " {
			t.Errorf("%T: %q", final, got)
		}
	}
	d := &Dictation{Engine: light, VAD: &fakeVAD{}}
	say(d, 0, 3)
	if got := d.Text(); got != "" {
		t.Errorf("quiet: %q", got)
	}
}

// Talking for a long time without a pause: the pieces are cut at dictPiece and read as they go, so the audio held
// stays bounded, and what the island reads is the newest dictWindow at most.
func TestDictationLong(t *testing.T) {
	light := &dictModel{texts: map[int]string{1: "word"}}
	final := &dictModel{texts: map[int]string{1: "word"}}
	d := &Dictation{Engine: light, VAD: &fakeVAD{}, Final: final}
	most := 0
	pkt := make([]float32, Rate/100)
	for i := range pkt {
		pkt[i] = 0.01
	}
	for range 65 * 100 {
		d.Feed(pkt)
		most = max(most, cap(d.piece))
	}
	if final.reads != 3 {
		t.Errorf("pieces read while speaking: %d", final.reads)
	}
	if final.longest > dictPiece+feedStep || light.longest > dictWindow {
		t.Errorf("readings too long: final %d, light %d", final.longest, light.longest)
	}
	if most > 2*dictPiece {
		t.Errorf("audio held: %d samples", most)
	}
	if got := d.Text(); got != "Word word word word " {
		t.Errorf("text: %q", got)
	}
}

// Tidy: noises and filler sounds go, a capital first, one space between words and one after; words and the model's
// punctuation stay; Hindi as it is.
func TestTidy(t *testing.T) {
	for in, want := range map[string]string{
		"":                                  "",
		"   ":                               "",
		"[BLANK_AUDIO]":                     "",
		"um":                                "",
		"Um. Uh, hmm.":                      "",
		"um, so I went to the shop":         "So I went to the shop ",
		"I went, um, to the shop":           "I went, to the shop ",
		"I went to the shop um.":            "I went to the shop. ",
		"Is it ready, uh?":                  "Is it ready? ",
		"hello   (music)  world [Music].":   "Hello world. ",
		"Ship it (upbeat music) on Friday.": "Ship it on Friday. ",
		"Thanks (and see you soon)":         "Thanks (and see you soon) ",
		"♪ la la ♪":                         "La la ",
		"*laughs* that's great":             "That's great ",
		"umbrella and hummus":               "Umbrella and hummus ",
		"Orbit, pause":                      "Orbit, pause ",
		"कल मौसम कैसा रहेगा?":               "कल मौसम कैसा रहेगा? ",
		"um, mail icon पर click कैसे करें?": "Mail icon पर click कैसे करें? ",
		"first line\nsecond line":           "First line\nsecond line ",
		"3 apples":                          "3 apples ",
		"\"quoted\" words":                  "\"Quoted\" words ",
		"hello.\n[BLANK_AUDIO]\n":           "Hello. ",
		"Wait... um... okay":                "Wait... okay ",
	} {
		if got := Tidy(in); got != want {
			t.Errorf("Tidy(%q) = %q, want %q", in, got, want)
		}
	}
}
