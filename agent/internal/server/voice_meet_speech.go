// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"time"

	"orbit/internal/config"
)

// The speech model that reads meetings (PROTOCOL 49.20, config voice.meeting.speech): "Same as commands" (the default)
// shares the one model commands use (voice_heavy.go: one instance for the listener and the meeting); a model of its
// own is loaded when a meeting starts, beside the commands' one, and freed when it ends. Its readings take turns with
// the commands' (heavyGate) all the same: the processor is shared.

// meetSpeechOpen loads model id for a meeting: the reader, whether it's the meeting's own, or why the light one reads.
func (v *voiceState) meetSpeechOpen(c config.Voice, id string) (heavyReader, bool, string) {
	if id == c.Speech() {
		eng, why := v.heavyAcquire(id)
		return eng, false, why
	}
	if !heavyInstalled(id) {
		return nil, false, modelMissing(id)
	}
	t0 := time.Now()
	eng, err := heavyLoad(id)
	if err != nil {
		logf("voice: the meeting's speech model %s: %v", id, err)
		return nil, false, modelFailed(id)
	}
	logf("voice: the meeting's own speech model %s loaded in %s", id, time.Since(t0).Round(100*time.Millisecond))
	return eng, true, ""
}

// meetSpeechClose lets go of r's model: the meeting's own is freed now (once a reading still going on is done).
func (v *voiceState) meetSpeechClose(r *meetRun) {
	if !r.own {
		v.heavyRelease()
		return
	}
	r.heavy.Close()
	logf("voice: the meeting's own speech model freed")
}
