// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"math"
	"sync"
	"testing"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// Status with the island's switch on (PROTOCOL 49.19): voice commands waiting for "Orbit" are an icon in the open
// island's pill with no closed sign; a click opens their controls in a panel (Pop), and the panel's Pause, Resume and
// Turn off do what the island's row did. Paused they have a sign (hollow dots); a meeting, Claude and a dictation
// have theirs.
func TestVoiceStatusPanel(t *testing.T) {
	pauseSupported(t) // before the listener's manager starts, restored after it stops
	ge := newGameVoiceEnv(t, nil)
	sm := &statusRec{}
	oldSup, oldSet := islandStatusSupported, islandStatusSet
	t.Cleanup(func() { islandStatusSupported, islandStatusSet = oldSup, oldSet })
	islandStatusSupported, islandStatusSet = func() bool { return true }, sm.set
	ge.wait(t, "voice on", 1, 1, 1)
	ge.srv.pushTimerPill()

	s := sm.get("voice")
	if s.Icon != "mic" || s.Sign != "" || !s.Pop || s.Card != voiceCtlCardID || s.Words != "Listening for “Orbit”" {
		t.Fatalf("waiting: %+v (want the mic, no closed sign, its controls in a panel)", s)
	}
	if c, ok := ge.card(voiceCtlCardID); !ok || !c.Quiet || c.Text != "Listening for “Orbit”" {
		t.Fatalf("the controls the panel shows: %+v", c) // the island drops it from its list (platform statusCards)
	}

	ge.srv.cardClicked(voiceCtlCardID, "pause") // the panel's Pause: as the row's
	ge.wait(t, "paused", 0, 0, 0)
	if s := sm.get("voice"); !ge.v.status().Paused || s.Icon != "mic_off" || s.Sign != platform.SignHeld || !s.Pop {
		t.Fatalf("paused: %+v, status %+v", s, ge.v.status())
	}
	if c, _ := ge.card(voiceCtlCardID); len(c.Buttons) == 0 || c.Buttons[0].ID != "resume" {
		t.Fatalf("paused: the panel's buttons %+v", c.Buttons)
	}
	ge.srv.cardClicked(voiceCtlCardID, "resume")
	ge.wait(t, "resumed", 1, 1, 1)
	if s := sm.get("voice"); ge.v.status().Paused || s.Icon != "mic" || s.Sign != "" {
		t.Fatalf("resumed: %+v", s)
	}

	// a meeting: its sign (no voice icon beside it, as before); paused: hollow
	if err := ge.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	if s := sm.get("meeting"); s.Sign != platform.SignListen || sm.get("voice").ID != "" {
		t.Fatalf("a meeting: %+v, voice %+v", s, sm.get("voice"))
	}
	ge.v.meetHold(true)
	if s := sm.get("meeting"); s.Sign != platform.SignHeld {
		t.Fatalf("a paused meeting: %+v", s)
	}
	ge.v.meetHold(false)
	ge.v.meetStop("")
	ge.srv.pushTimerPill()

	ge.srv.cardClicked(voiceCtlCardID, "off") // the panel's Turn off: the setting, and the icon goes
	meetWait(t, "turned off", func() bool {
		_, ok := ge.card(voiceCtlCardID)
		return !ge.cfg.Get().Voice.Enabled && !ok && sm.get("voice").ID == ""
	})

	// the switch off: nothing for the pill or the bar
	ge.cfg.Update(func(c *config.Config) error {
		c.Voice.Enabled = true
		off := false
		c.Island.FloatStatus = &off
		return nil
	})
	ge.srv.pushTimerPill()
	if !sm.empty() {
		t.Fatal("switch off: status sent")
	}
}

// Dictation's signs: hearing while spoken, writing while read or waiting, the check while Fix is on offer; Claude's
// is the thinking wave.
func TestDictateSigns(t *testing.T) {
	v := &voiceState{}
	if v.dictStatus() != nil {
		t.Fatal("nothing on: a sign")
	}
	r := &dictRun{}
	v.dict.run, v.dict.q = r, []*dictRun{r}
	if s := v.dictStatus(); s == nil || s.Sign != platform.SignHear || !s.Panel {
		t.Fatalf("spoken: %+v", s)
	}
	r.ended.Store(true)
	if s := v.dictStatus(); s == nil || s.Sign != platform.SignWrite {
		t.Fatalf("being written: %+v", s)
	}
}

// The loudness of what a dictation hears goes to the island (its dots bounce with it); what was captured while Orbit
// spoke aloud doesn't.
func TestDictateLevel(t *testing.T) {
	var mu sync.Mutex
	var got []float64
	old := islandLevel
	t.Cleanup(func() { islandLevel = old })
	islandLevel = func(rms float64) { mu.Lock(); got = append(got, rms); mu.Unlock() }
	r := &dictRun{end: make(chan bool, 1), wake: make(chan struct{}, 1)}
	s := make([]float32, 1600)
	for i := range s {
		s[i] = 0.1 * float32(1-2*(i%2))
	}
	r.push(s, false)
	r.push(s, true)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || math.Abs(got[0]-0.1) > 1e-6 {
		t.Fatalf("levels %v, want one of 0.1", got)
	}
}
