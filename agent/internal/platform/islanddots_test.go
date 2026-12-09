// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"math"
	"testing"
	"time"
)

// The closed island's sign (islanddots.go): which one shows, what pointing at it says, and how its dots move.

func TestBarSignOrder(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	waiting := IslandStatus{ID: "voice", Icon: "mic", Words: "Listening for “Orbit”", Card: "voice-controls", Pop: true}
	held := IslandStatus{ID: "voice", Icon: "mic_off", Words: "Voice commands are paused", Sign: SignHeld, Pop: true}
	rec := IslandStatus{ID: "meeting", Icon: "record", Since: now.Add(-(12*time.Minute + 4*time.Second)), Words: "Recording the meeting", Sign: SignRec}
	listen := IslandStatus{ID: "meeting", Icon: "mic", Words: "Listening to the meeting", Sign: SignListen}
	mheld := IslandStatus{ID: "meeting", Icon: "pause", Words: "Meeting paused", Sign: SignHeld}
	hear := IslandStatus{ID: "dictate", Words: "Dictating", Sign: SignHear, Panel: true}
	write := IslandStatus{ID: "dictate", Words: "Writing what you said", Sign: SignWrite, Panel: true}
	done := IslandStatus{ID: "dictate", Words: "Typed: click to fix", Sign: SignDone, Panel: true}
	claude := IslandStatus{ID: "claude", Words: "Claude is thinking…", Sign: SignThink}
	cmd := statusWith([]IslandStatus{waiting}, &IslandCard{ID: "voice", Style: CardStyleVoice, Accent: "live"})

	for _, c := range []struct {
		name  string
		list  []IslandStatus
		top   string // the sign's status: ID + sign ("" = none)
		lead  bool
		words string
	}{
		{"waiting for “Orbit”: nothing", []IslandStatus{waiting}, "", false, ""},
		{"voice paused", []IslandStatus{held}, "voice held", false, "Voice commands are paused"},
		{"a command heard", cmd, "voice hear", false, "Hearing you"},
		{"recorded", []IslandStatus{rec}, "meeting rec", false, "Recording the meeting, 12:04"},
		{"listened to", []IslandStatus{listen}, "meeting listen", false, "Listening to the meeting"},
		{"meeting paused", []IslandStatus{mheld}, "meeting held", false, "Meeting paused"},
		{"Claude", []IslandStatus{waiting, claude}, "claude think", false, "Claude is thinking…"},
		{"dictating beats Claude", []IslandStatus{claude, hear}, "dictate hear", false, "Dictating"},
		{"writing beats Claude", []IslandStatus{claude, write}, "dictate write", false, "Writing what you said"},
		{"Fix on offer beats Claude", []IslandStatus{claude, done}, "dictate done", false, "Typed: click to fix"},
		{"Claude over a recording: its dot leads", []IslandStatus{rec, claude}, "claude think", true,
			"Claude is thinking… · Recording the meeting, 12:04"},
		{"dictating over a recording", []IslandStatus{rec, hear, claude}, "dictate hear", true, "Dictating · Recording the meeting, 12:04"},
		{"dictating over a paused meeting", []IslandStatus{mheld, write}, "dictate write", true, "Writing what you said · Meeting paused"},
	} {
		b := barSignOf(c.list)
		got := ""
		if b.on() {
			got = b.Top.ID + " " + b.Top.Sign
		}
		if got != c.top || b.HasLead != c.lead || signWords(b, now) != c.words {
			t.Errorf("%s: %q lead %v %q, want %q lead %v %q", c.name, got, b.HasLead, signWords(b, now), c.top, c.lead, c.words)
		}
		if b.HasLead && b.Lead.ID != "meeting" {
			t.Errorf("%s: led by %+v", c.name, b.Lead)
		}
	}
	// the command heard keeps voice commands' controls (their panel)
	if len(cmd) != 1 || cmd[0].Card != "voice-controls" || !cmd[0].Pop || !cmd[0].Live {
		t.Fatalf("heard: %+v", cmd)
	}
	// a command heard during a meeting: the meeting stays as it is, the hearing has its own
	both := statusWith([]IslandStatus{listen}, &IslandCard{ID: "voice", Style: CardStyleVoice, Accent: "live"})
	if len(both) != 2 || both[0] != listen || both[1].Sign != SignHear {
		t.Fatalf("during a meeting: %+v", both)
	}
}

// Voice commands' controls live in their panel: never in the island's list while their icon is on, even when the
// icon was clicked (the switch off: no status at all, so the row stays, TestIslandStatusList's platform half).
func TestStatusCardsPop(t *testing.T) {
	row := IslandCard{ID: "voice-controls", Quiet: true, Title: "Voice commands"}
	other := IslandCard{ID: "x", Title: "A timer"}
	list := []IslandStatus{{ID: "voice", Icon: "mic", Card: "voice-controls", Pop: true}}
	for _, open := range []string{"", "voice-controls"} {
		if got := statusCards([]IslandCard{other, row}, list, open); len(got) != 1 || got[0].ID != "x" {
			t.Fatalf("open %q: %+v", open, got)
		}
	}
	if got := statusCards([]IslandCard{other, row}, nil, ""); len(got) != 2 {
		t.Fatalf("no status: %+v", got)
	}
}

// The dots: silence is nearly still and speech moves them; the wave runs left to right; without animations they are
// still whatever the time or the level; the check settles in; the meeting's dot breathes.
func TestSignDots(t *testing.T) {
	spread := func(sign string, level float64) float64 { // how far the dots travel over 2 s
		lo, hi := math.Inf(1), math.Inf(-1)
		for f := 0; f < 120; f++ {
			for _, d := range signDots(sign, float64(f)/60, level, true) {
				lo, hi = min(lo, d.Y), max(hi, d.Y)
			}
		}
		return hi - lo
	}
	if q, loud := spread(SignHear, 0), spread(SignHear, 0.8); q > 0.06 || loud < 0.5 {
		t.Fatalf("hearing: silence moves %.2f, speech %.2f dot heights", q, loud)
	}
	if w := spread(SignWrite, 0); w < 0.4 || w > 0.6 {
		t.Fatalf("the wave moves %.2f dot heights", w)
	}
	// left to right: each dot's crest comes after its left neighbour's
	crest := func(i int) float64 {
		best, at := -1.0, 0.0
		for f := 0; f < 75; f++ {
			if y := signDots(SignThink, float64(f)/60, 0, true)[i].Y; y > best {
				best, at = y, float64(f)/60
			}
		}
		return at
	}
	for i := 1; i < 4; i++ {
		if crest(i) <= crest(i-1) {
			t.Fatalf("the wave: dot %d crests at %.2f s, dot %d at %.2f s", i-1, crest(i-1), i, crest(i))
		}
	}
	for _, sign := range []string{SignHear, SignWrite, SignThink, SignHeld} {
		a, b := signDots(sign, 0.1, 0, false), signDots(sign, 0.73, 1, false)
		if a != b || a[0] != (dotPose{Scale: 1, Alpha: 1}) {
			t.Fatalf("%s without animations: %v then %v", sign, a, b)
		}
	}
	if m, s := signSettle(0, true); m != 0 || s != 0 {
		t.Fatalf("the check at the start: %v %v", m, s)
	}
	if m, s := signSettle(signCheckIn, true); m != 1 || s != 1 {
		t.Fatalf("the check settled: %v %v", m, s)
	}
	if m, s := signSettle(0, false); m != 1 || s != 1 {
		t.Fatal("without animations: a check at once")
	}
	if s0, a0 := signBreath(0, true); s0 <= 1 || a0 != 1 {
		t.Fatalf("breath at 0: %v %v", s0, a0)
	}
	if _, a := signBreath(signBreathPer/2, true); a > 0.6 {
		t.Fatalf("breath out: %v", a)
	}
	if signIn(0, true) != 0 || signIn(signFade, true) != 1 || signIn(0, false) != 1 {
		t.Fatal("the fade")
	}
}

func TestIslandLevel(t *testing.T) {
	if levelOf(0) != 0 || levelOf(0.001) != 0 || levelOf(0.5) != 1 {
		t.Fatalf("level %v %v %v", levelOf(0), levelOf(0.001), levelOf(0.5))
	}
	if l := levelOf(0.03); l < 0.4 || l > 0.8 {
		t.Fatalf("speech at -30 dB: %v", l)
	}
	SetIslandLevel(0.05)
	if l := islandLevelAt(time.Now()); l <= 0 {
		t.Fatal("no level")
	}
	if l := islandLevelAt(time.Now().Add(time.Second)); l != 0 {
		t.Fatalf("a stale level: %v", l)
	}
	if r := RMS([]float32{0.5, -0.5}); r != 0.5 || RMS(nil) != 0 {
		t.Fatalf("RMS %v", r)
	}
}
