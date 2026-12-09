// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"orbit/internal/config"
)

// The speech model that reads meetings (PROTOCOL 49.20, config voice.meeting.speech): "Same as commands" (the default)
// shares the one model commands use (voice_heavy.go: one instance for the listener and the meeting); a model of its
// own is loaded when a meeting starts, beside the commands' one (shared with Dictation's when that is the same:
// voice_speech_own.go), and freed when it ends unless Dictation still reads with it. Its readings take turns with
// the commands' (heavyGate) all the same: the processor is shared.

// meetSpeechOpen loads model id for a meeting: the reader, whether it's the meeting's own, or why the light one reads.
func (v *voiceState) meetSpeechOpen(c config.Voice, id string) (heavyReader, bool, string) {
	if id == c.Speech() {
		eng, why := v.heavyAcquire(id)
		return eng, false, why
	}
	eng, why := v.ownAcquire(id) // shared with Dictation's own when it's the same (voice_speech_own.go)
	if eng == nil {
		return nil, false, why
	}
	return eng, true, ""
}

// meetSpeechClose lets go of r's model: the meeting's own is freed now (once a reading still going on is done).
func (v *voiceState) meetSpeechClose(r *meetRun) {
	if !r.own {
		v.heavyRelease()
		return
	}
	v.ownRelease(r.model)
}
