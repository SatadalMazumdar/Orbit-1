// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// An older config's one Claude model goes on serving Ask Claude and meetings; changing Ask Claude's keeps meetings'.
// The quick calls default to the fastest. Bad values are dropped. Nothing is written for a config that sets none.
func TestVoiceUses(t *testing.T) {
	var old Config
	if err := json.Unmarshal([]byte(`{"voice":{"claude":{"model":"sonnet"},"model":"heavy"}}`), &old); err != nil {
		t.Fatal(err)
	}
	v := old.Voice
	if v.fix() {
		t.Fatalf("an older config changed: %+v", v)
	}
	if v.AskModel() != "sonnet" || v.MeetModel() != "sonnet" || v.FallbackModel() != ClaudeModelFast || v.CleanModel() != ClaudeModelFast {
		t.Fatalf("models: ask %q meet %q fallback %q clean %q", v.AskModel(), v.MeetModel(), v.FallbackModel(), v.CleanModel())
	}
	if v.MeetSpeech() != SpeechHeavy || v.LauncherListens() || v.Fallback.On || v.Dictation.Clean {
		t.Fatalf("defaults: %+v", v)
	}
	v.KeepMeetModel()
	v.Claude.Model = "haiku"
	if v.AskModel() != "haiku" || v.MeetModel() != "sonnet" {
		t.Fatalf("after Ask Claude's change: ask %q meet %q", v.AskModel(), v.MeetModel())
	}
	v.KeepMeetModel() // again: meetings' own stays
	if v.Meeting.ClaudeModel != "sonnet" {
		t.Fatalf("meet %q", v.Meeting.ClaudeModel)
	}

	var none Voice // nothing chosen: Opus for both
	if none.AskModel() != ClaudeModelDefault || none.MeetModel() != ClaudeModelDefault {
		t.Fatalf("none: %q %q", none.AskModel(), none.MeetModel())
	}
	none.KeepMeetModel()
	if none.Meeting.ClaudeModel != ClaudeModelDefault {
		t.Fatalf("kept %q", none.Meeting.ClaudeModel)
	}
	if b, _ := json.Marshal(Voice{}); strings.Contains(string(b), "launcher") || strings.Contains(string(b), "claudeModel") ||
		strings.Contains(string(b), `"clean"`) || strings.Contains(string(b), "fallback") {
		t.Fatalf("written %s", b)
	}

	bad := Voice{Launcher: "both", Fallback: VoiceFallback{On: true, Model: strings.Repeat("x", MaxClaudeModel+1)},
		Meeting:   VoiceMeeting{Speech: "huge", ClaudeModel: strings.Repeat("y", MaxClaudeModel+1)},
		Dictation: VoiceDictation{CleanModel: strings.Repeat("z", MaxClaudeModel+1)}}
	if !bad.fixUses() || bad.Launcher != LauncherSearch || bad.Fallback.Model != "" || bad.Meeting.Speech != "" ||
		bad.Meeting.ClaudeModel != "" || bad.Dictation.CleanModel != "" || !bad.Fallback.On {
		t.Fatalf("fixed: %+v", bad)
	}
	good := Voice{Launcher: LauncherVoice, Fallback: VoiceFallback{Model: "sonnet"}, Meeting: VoiceMeeting{Speech: SpeechHeavy},
		Dictation: VoiceDictation{CleanModel: "opus"}}
	if good.fixUses() || !good.LauncherListens() || good.FallbackModel() != "sonnet" || good.CleanModel() != "opus" ||
		good.MeetSpeech() != SpeechHeavy || good.Speech() != SpeechLight {
		t.Fatalf("good: %+v", good)
	}
}
