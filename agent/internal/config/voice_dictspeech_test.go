// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"testing"
)

// Dictation's own speech model (PROTOCOL 49.20): an older config has none and reads dictations with the commands'
// model (nothing is written for it); one of its own is read; a bad one is dropped; Hindi follows Dictation's model.
func TestDictSpeech(t *testing.T) {
	var old Config
	if err := json.Unmarshal([]byte(`{"voice":{"model":"whisper-turbo","language":"hi-en","dictation":{"on":true}}}`), &old); err != nil {
		t.Fatal(err)
	}
	v := old.Voice
	if v.fix() || v.DictSpeech() != "whisper-turbo" || !v.DictHindi() {
		t.Fatalf("older config: %q hindi %v", v.DictSpeech(), v.DictHindi())
	}
	v.Dictation.Speech = SpeechLight // dictations on the light model: no Hindi for them, questions keep theirs
	if v.DictSpeech() != SpeechLight || v.DictHindi() || !v.Hindi() {
		t.Fatalf("light: %q hindi %v/%v", v.DictSpeech(), v.DictHindi(), v.Hindi())
	}
	v.Model, v.Dictation.Speech, v.Dictation.Language = SpeechLight, "whisper-large", SpeechHindiEnglish
	if v.DictSpeech() != "whisper-large" || !v.DictHindi() || v.Hindi() {
		t.Fatalf("own: %q hindi %v/%v", v.DictSpeech(), v.DictHindi(), v.Hindi())
	}
	v.Dictation.Speech = "huge"
	if v.DictSpeech() != SpeechLight || !v.fix() || v.Dictation.Speech != "" {
		t.Fatalf("bad: %q", v.Dictation.Speech)
	}
}
