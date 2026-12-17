// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"orbit/internal/platform"
)

// Status on the island's right (island.floatStatus, docs/SYNC.md 2a; PROTOCOL 49.19): what is on — voice commands
// listening or paused, a meeting listened to or recorded (with its time), Claude thinking or writing, a dictation.
// Closed, the island shows one sign inside its bar, four small dots (IslandStatus.Sign, platform islanddots.go);
// open, the icons float in a pill beside it. Voice commands merely waiting for "Orbit" have no sign (true all day, it
// says nothing): their microphone is only in the pill, and a click on it opens their controls (Pause / Resume,
// Turn off) in a small panel under it (Pop), not as a row in the island. The other icons open the controls they had
// before (voice_pause.go's quiet cards) at the top of the island. Where the island can't draw it (the Mac), or with
// the switch off or the island's bar off (the Hidden rest), the island shows them as before: the timer pill's steady
// sign and the quiet cards in the open island's list.

// The status pill's backend (variables for tests).
var (
	islandStatusSet       = platform.SetIslandStatus
	islandStatusSupported = func() bool { return platform.IslandStatusSupported }
)

// statusBeside: this PC's island shows what is on in the status pill.
func (s *Server) statusBeside() bool {
	isl := s.cfg.Get().Island
	return islandStatusSupported() && isl.FloatStatusOn() && isl.Bar && !s.opt.Demo
}

// pushIslandStatus gives the island what is on now (nothing while the pill is off or Orbit is paused).
func (s *Server) pushIslandStatus() {
	islandListenSet(s.voice().listenNow()) // the island's Listen and Record group follows too (meeting_keys.go)
	if !s.statusBeside() || s.paused() {
		islandStatusSet(nil)
		return
	}
	islandStatusSet(s.voice().statusNow())
}

// statusNow is what is on: the meeting (paused, recorded or listened to, with its time) or voice commands (paused,
// or waiting for "Orbit": no sign, only the open island's pill), a dictation (spoken, or being written), and Claude
// while it thinks or writes.
func (v *voiceState) statusNow() []platform.IslandStatus {
	var list []platform.IslandStatus
	r := v.meetNow()
	switch {
	case r != nil && r.held():
		w := "Meeting paused"
		if r.rec.now() == recOn {
			w = "Recording paused"
		}
		list = append(list, platform.IslandStatus{ID: "meeting", Icon: "pause", Accent: "warn", Words: w, Card: meetCtlCardID,
			Sign: platform.SignHeld})
	case r != nil && r.rec.recording():
		list = append(list, platform.IslandStatus{ID: "meeting", Icon: "record", Accent: "bad", Since: r.start,
			Words: "Recording the meeting", Card: meetCtlCardID, Sign: platform.SignRec})
	case r != nil:
		list = append(list, platform.IslandStatus{ID: "meeting", Icon: "mic", Accent: "live", Since: r.start,
			Words: "Listening to the meeting", Card: meetCtlCardID, Sign: platform.SignListen})
	case v.voiceListens() && v.voiceHeld():
		list = append(list, platform.IslandStatus{ID: "voice", Icon: "mic_off", Accent: "warn", Words: "Voice commands are paused",
			Card: voiceCtlCardID, Pop: true, Sign: platform.SignHeld})
	case v.voiceListens():
		list = append(list, platform.IslandStatus{ID: "voice", Icon: "mic", Accent: "live", Words: voiceWaiting,
			Card: voiceCtlCardID, Pop: true})
	}
	if d := v.dictStatus(); d != nil && !v.dictAtPointer() { // Dictation (voice_dictate.go): its panel opens beside the pill
		list = append(list, *d)
	}
	if doing := v.claudeDoing(); doing != "" {
		list = append(list, platform.IslandStatus{ID: "claude", Icon: "message", Accent: "live", Live: true, Words: doing,
			Card: claudeCardID, Sign: platform.SignThink})
	}
	if c := v.catchStatus(); c != nil { // reading what a meeting's reader skipped, after it (voice_catchup.go)
		list = append(list, *c)
	}
	if sv := v.s.saverStatus(); sv != nil { // Orbit power saver's sprout (orbitsaver.go): last
		list = append(list, *sv)
	}
	return list
}
