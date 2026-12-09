// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"

	"orbit/internal/config"
	"orbit/internal/voice"
)

// The speech model that reads dictations (PROTOCOL 49.20, config voice.dictation.speech): Settings → Voice →
// Dictation → Speech model. "Same as for commands" (the default, and an older config) reads them with the model of
// Settings → Voice, as before. Another model on this PC reads dictations and nothing else: dictGo loads it at the
// first press (voice_speech_own.go: the commands' instance when it is theirs, one shared with a meeting's own when it
// is the same, else one of its own) and keeps it while dictations wait and for dictKeep after the last, the way it
// keeps the light model. The words shown while someone speaks are still the light model's. Dictation's Language
// follows this model: Hindi is offered only when it can read Hindi.

// dictSpeechModel is a speech model on this PC that can read dictations (GET /api/voice/dictation's speechModels).
type dictSpeechModel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Memory int64  `json:"memoryBytes"` // about what it holds while loaded
	Hindi  bool   `json:"hindi"`       // it can read Hindi
}

// dictSpeechModels are the models on this PC (only those downloaded: Settings → Voice downloads them) a dictation can
// be read with, in the catalogue's order.
func dictSpeechModels() []dictSpeechModel {
	out := []dictSpeechModel{}
	for _, m := range voice.Models {
		if m.Light() || heavyInstalled(m.ID) {
			out = append(out, dictSpeechModel{ID: m.ID, Name: m.Name, Memory: m.Memory, Hindi: m.Hindi})
		}
	}
	return out
}

// dictSpeechWhyNot is why Dictation can't be read with model id ("" when it can: "" for the commands' one, or a
// model on this PC).
func dictSpeechWhyNot(id string) string {
	switch m, ok := voice.ModelByID(id); {
	case id == "":
		return ""
	case !ok || !slices.Contains(config.SpeechModels, id):
		return "no such speech model"
	case !m.Light() && !heavyInstalled(id):
		return m.Name + " isn’t downloaded: download it under Speech model above"
	}
	return ""
}
