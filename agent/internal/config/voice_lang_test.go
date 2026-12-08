// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"testing"
)

// Questions are read in English unless Hindi and English is chosen, which takes effect with a model that can read
// Hindi and then restarts the listener; an unknown language is dropped; older configs have none and read English.
func TestVoiceLanguage(t *testing.T) {
	var c Config
	if err := json.Unmarshal([]byte(`{"voice":{"enabled":true,"mic":"m1","model":"whisper-turbo"}}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.Voice.Lang() != SpeechEnglish || c.Voice.Hindi() || c.Voice.fix() {
		t.Fatalf("older config: %+v", c.Voice)
	}
	key := c.Voice.Key()
	c.Voice.Language = SpeechHindiEnglish
	if c.Voice.Lang() != SpeechHindiEnglish || !c.Voice.Hindi() || c.Voice.fix() || c.Voice.Key() == key {
		t.Fatalf("hi-en with whisper-turbo: %+v", c.Voice)
	}
	for _, m := range []string{SpeechLight, SpeechHeavy, "whisper-distil"} {
		c.Voice.Model = m
		if c.Voice.Hindi() {
			t.Errorf("%s reads Hindi", m)
		}
	}
	c.Voice.Model = "whisper-large"
	if !c.Voice.Hindi() {
		t.Error("whisper-large doesn't read Hindi")
	}
	c.Voice.Language = "fr"
	if !c.Voice.fix() || c.Voice.Language != "" || c.Voice.Lang() != SpeechEnglish {
		t.Fatalf("fr: %+v", c.Voice)
	}
	if b, _ := json.Marshal(c.Voice); containsKey(b, "language") {
		t.Fatalf("English written: %s", b)
	}
}

func containsKey(b []byte, k string) bool {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	_, ok := m[k]
	return ok
}
