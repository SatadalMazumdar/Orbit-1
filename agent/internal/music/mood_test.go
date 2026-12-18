// SPDX-License-Identifier: GPL-3.0-or-later

package music

import "testing"

func TestClassifyFeatures(t *testing.T) {
	cases := []struct {
		name string
		f    Features
		hint string
		want string
	}{
		{"edm drop", Features{Seconds: 8, Tempo: 128, BeatStrength: 0.6, Energy: 0.85, Brightness: 0.55, Bass: 0.5, Onsets: 2.2}, "", Energetic},
		{"dnb", Features{Seconds: 8, Tempo: 172, BeatStrength: 0.4, Energy: 0.8, Brightness: 0.6, Bass: 0.4, Onsets: 3}, "", Energetic},
		{"pop", Features{Seconds: 8, Tempo: 112, BeatStrength: 0.5, Energy: 0.65, Brightness: 0.45, Bass: 0.15, Onsets: 1.8}, "", Upbeat},
		{"funk", Features{Seconds: 8, Tempo: 104, BeatStrength: 0.45, Energy: 0.6, Brightness: 0.5, Bass: 0.2, Onsets: 1.7}, "", Upbeat},
		{"piano", Features{Seconds: 8, Tempo: 0, BeatStrength: 0.05, Energy: 0.35, Brightness: 0.4, Bass: 0.05, Onsets: 0.6}, "", Calm},
		{"ballad", Features{Seconds: 8, Tempo: 72, BeatStrength: 0.15, Energy: 0.3, Brightness: 0.15, Bass: 0.2, Onsets: 0.5}, "", Sad},
		{"lofi hint", Features{Seconds: 8, Tempo: 85, BeatStrength: 0.3, Energy: 0.45, Brightness: 0.3, Bass: 0.2, Onsets: 1}, "lofi beats to study to", Calm},
		{"sad hint", Features{Seconds: 8, Tempo: 85, BeatStrength: 0.2, Energy: 0.4, Brightness: 0.3, Bass: 0.15, Onsets: 0.8}, "Someone Like You (Sad Piano)", Sad},
	}
	for _, c := range cases {
		if got := Classify(c.f, c.hint); got != c.want {
			t.Errorf("%s: %s, want %s (%v)", c.name, got, c.want, Scores(c.f, c.hint))
		}
	}
}

func TestMoodTrackerSmooths(t *testing.T) {
	edm := Features{Seconds: 8, Tempo: 128, BeatStrength: 0.6, Energy: 0.85, Brightness: 0.55, Bass: 0.5, Onsets: 2.2}
	ballad := Features{Seconds: 8, Tempo: 72, BeatStrength: 0.15, Energy: 0.3, Brightness: 0.15, Bass: 0.2, Onsets: 0.5}
	var m MoodTracker
	early := edm
	early.Seconds = 3
	if got := m.Update(early, ""); got != "" {
		t.Fatalf("a mood after 3 s: %s", got)
	}
	if got := m.Update(edm, ""); got != Energetic {
		t.Fatalf("first mood %s", got)
	}
	// one or two quiet readings don't flip it, the third does
	for i := 0; i < 2; i++ {
		if got := m.Update(ballad, ""); got != Energetic {
			t.Fatalf("flipped after %d readings: %s", i+1, got)
		}
	}
	if got := m.Update(ballad, ""); got != Sad {
		t.Fatalf("after 3 readings: %s", got)
	}
	// an interrupted streak starts over
	m.Update(edm, "")
	m.Update(ballad, "")
	m.Update(edm, "")
	if got := m.Mood(); got != Sad {
		t.Fatalf("interrupted streak changed it: %s", got)
	}
	// silence keeps it
	if got := m.Update(Features{}, ""); got != Sad {
		t.Fatalf("silence: %s", got)
	}
}

func TestValidMood(t *testing.T) {
	for _, m := range Moods {
		if !ValidMood(m) {
			t.Fatal(m)
		}
	}
	if ValidMood("happy") || ValidMood("") {
		t.Fatal("bad mood valid")
	}
}

func TestRoles(t *testing.T) {
	if r := Roles(1); len(r) != 1 || len(r[0]) != 2 {
		t.Fatalf("one screen: %v", r)
	}
	if r := Roles(2); r[0][0] != RoleNowPlaying || r[1][0] != RoleVisualizer {
		t.Fatalf("two: %v", r)
	}
	r := Roles(4)
	if r[0][0] != RoleNowPlaying || r[1][0] != RoleVisualizer || r[2][0] != RoleVisualizer || r[3][0] != RoleVisualizer {
		t.Fatalf("four: %v", r)
	}
	if Roles(0) != nil {
		t.Fatal("zero screens")
	}
}
