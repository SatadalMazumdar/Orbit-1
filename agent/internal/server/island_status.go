// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"orbit/internal/platform"
)

// The status pill (island.floatStatus, docs/SYNC.md 2a; PROTOCOL 49.19): what is on — voice commands paused, a
// meeting listened to or recorded (with its time), Claude thinking or writing, a dictation — as icons beside this
// PC's island, on its right. Voice commands merely waiting for "Orbit" show nothing (true all day, it says nothing);
// the microphone comes while Orbit hears a command (the island's live voice card, platform.statusWith). A click on one opens the controls it had before (voice_pause.go's quiet cards). Where the
// island can't draw it (the Mac), or with the switch off or the island's bar off (the Hidden rest), the island shows
// them as before: the timer pill's steady sign and the quiet cards on top of the open island.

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
	if !s.statusBeside() || s.paused() {
		islandStatusSet(nil)
		return
	}
	islandStatusSet(s.voice().statusNow())
}

// statusNow is what is on: the meeting (paused, recorded or listened to, with its time) or voice commands paused,
// a dictation (spoken, or being written), and Claude while it thinks or writes.
func (v *voiceState) statusNow() []platform.IslandStatus {
	var list []platform.IslandStatus
	r := v.meetNow()
	switch {
	case r != nil && r.held():
		w := "Meeting paused"
		if r.rec.now() == recOn {
			w = "Recording paused"
		}
		list = append(list, platform.IslandStatus{ID: "meeting", Icon: "pause", Accent: "warn", Words: w, Card: meetCtlCardID})
	case r != nil && r.rec.recording():
		list = append(list, platform.IslandStatus{ID: "meeting", Icon: "record", Accent: "bad", Since: r.start,
			Words: "Recording the meeting", Card: meetCtlCardID})
	case r != nil:
		list = append(list, platform.IslandStatus{ID: "meeting", Icon: "mic", Accent: "live", Since: r.start,
			Words: "Listening to the meeting", Card: meetCtlCardID})
	case v.voiceListens() && v.voiceHeld():
		list = append(list, platform.IslandStatus{ID: "voice", Icon: "mic_off", Accent: "warn", Words: "Voice commands are paused",
			Card: voiceCtlCardID})
	}
	if d := v.dictStatus(); d != nil { // Dictation (voice_dictate.go): its panel opens beside the pill
		list = append(list, *d)
	}
	if doing := v.claudeDoing(); doing != "" {
		list = append(list, platform.IslandStatus{ID: "claude", Icon: "message", Accent: "live", Live: true, Words: doing,
			Card: claudeCardID})
	}
	return list
}
