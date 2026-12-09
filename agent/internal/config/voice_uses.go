// SPDX-License-Identifier: GPL-3.0-or-later

package config

import "slices"

// A model for each use (PROTOCOL 49.20). Claude: meetings (Meeting.ClaudeModel), Ask Claude (Claude.Model),
// what Orbit doesn't know (Fallback.Model) and Dictation's cleanup (Dictation.CleanModel), each "" for its default.
// Speech: commands (Model), Dictation (Dictation.Speech, "" the same), meetings (Meeting.Speech, "" the same). And
// what the quick launcher's shortcut opens (Launcher).

// What the quick launcher's shortcut opens (Voice.Launcher).
const (
	LauncherSearch = ""      // the search box (the default)
	LauncherVoice  = "voice" // listening for one sentence
)

// ClaudeModelFast is the model of the two quick calls (what Orbit doesn't know, Dictation's cleanup) when none is
// chosen: the fastest the dashboard's picker offers.
const ClaudeModelFast = "haiku"

// VoiceFallback is Claude taking what Orbit doesn't know (PROTOCOL 49.20): a sentence said after the launcher's
// shortcut, or "Orbit, …" with the wake word at its start, that Orbit's own reading isn't sure of goes to Claude
// Code as text, which picks one of the commands Orbit offers or answers it. Off by default.
type VoiceFallback struct {
	On    bool   `json:"on,omitempty"`
	Model string `json:"model,omitempty"` // "" = ClaudeModelFast
}

// LauncherListens: the quick launcher's shortcut starts listening (else it opens the search box).
func (v Voice) LauncherListens() bool { return v.Launcher == LauncherVoice }

// AskModel is the model Ask Claude answers with (questions outside meetings, the chat).
func (v Voice) AskModel() string { return v.Claude.ModelName() }

// MeetModel is the model of meetings (answers during one, the notes after): their own choice, else (an older
// config) the one choice it had, Ask Claude's.
func (v Voice) MeetModel() string {
	if v.Meeting.ClaudeModel != "" {
		return v.Meeting.ClaudeModel
	}
	return v.Claude.ModelName()
}

// KeepMeetModel is called before Ask Claude's model changes: meetings keep the model they had (an older config's
// one choice served both).
func (v *Voice) KeepMeetModel() {
	if v.Meeting.ClaudeModel == "" {
		v.Meeting.ClaudeModel = v.Claude.ModelName()
	}
}

// FallbackModel is the model of what Orbit doesn't know.
func (v Voice) FallbackModel() string {
	if v.Fallback.Model == "" {
		return ClaudeModelFast
	}
	return v.Fallback.Model
}

// CleanModel is the model of Dictation's cleanup.
func (v Voice) CleanModel() string {
	if v.Dictation.CleanModel == "" {
		return ClaudeModelFast
	}
	return v.Dictation.CleanModel
}

// MeetSpeech is the speech model that reads meetings: their own choice, else the one commands use (Speech).
func (v Voice) MeetSpeech() string {
	if m := v.Meeting.Speech; m != "" && slices.Contains(SpeechModels, m) {
		return m
	}
	return v.Speech()
}

// DictSpeech is the speech model that reads dictations: their own choice, else the one commands use (Speech).
func (v Voice) DictSpeech() string {
	if m := v.Dictation.Speech; m != "" && slices.Contains(SpeechModels, m) {
		return m
	}
	return v.Speech()
}

// fixUses drops bad values of the settings above.
func (v *Voice) fixUses() (changed bool) {
	for _, m := range []*string{&v.Meeting.ClaudeModel, &v.Fallback.Model, &v.Dictation.CleanModel} {
		if len(*m) > MaxClaudeModel {
			*m, changed = "", true
		}
	}
	if v.Launcher != LauncherSearch && v.Launcher != LauncherVoice {
		v.Launcher, changed = LauncherSearch, true
	}
	if m := v.Meeting.Speech; m != "" && !slices.Contains(SpeechModels, m) {
		v.Meeting.Speech, changed = "", true
	}
	if m := v.Dictation.Speech; m != "" && !slices.Contains(SpeechModels, m) {
		v.Dictation.Speech, changed = "", true
	}
	return changed
}
