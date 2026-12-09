// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"slices"
	"testing"
	"time"
)

// A quiet card (IslandCard.Quiet: a meeting's or voice commands' controls) never opens the island, waits on it or
// makes the Mac's wings show; it is there when the island is opened (the pill hovered), after the other cards, and a
// card that isn't quiet still peeks over it.
func TestQuietCards(t *testing.T) {
	t0 := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	ctl := IslandCard{ID: "voice-meeting-controls", Kind: "info", Title: "Listening to this meeting", Quiet: true,
		Buttons: []IslandButton{{ID: "pause", Label: "Pause"}, {ID: "stop", Label: "Stop"}}}
	for _, mac := range []bool{false, true} {
		m := mediaMachine{mac: mac}
		want := func(d time.Duration, p islandPhase) {
			t.Helper()
			if got := m.phase(at(d)); got != p {
				t.Fatalf("mac %v, at %v: phase %d, want %d", mac, d, got, p)
			}
		}
		m.setPrefs(DefaultIslandPrefs)
		m.feedMini(true) // the meeting's pill
		m.feedSteady(true)
		m.feedCards(at(0), []IslandCard{ctl})
		want(0, phaseMini) // no peek
		if m.card || m.next(at(0)) != 0 {
			t.Fatalf("mac %v: the quiet card counts: card %v, next %v", mac, m.card, m.next(at(0)))
		}
		m.pointer(at(time.Second), true) // the pill hovered: open, the controls in it
		want(time.Second, phaseExpanded)
		m.pointer(at(2*time.Second), false)
		want(time.Minute, phaseMini)

		// another card peeks over it, then the pill again
		code := IslandCard{ID: "otp:1", Kind: "otp", Title: "Code", Text: "123456"}
		m.feedCards(at(time.Minute), []IslandCard{ctl, code})
		want(time.Minute, phaseExpanded)
		m.feedCards(at(2*time.Minute), []IslandCard{ctl})
		want(2*time.Minute, phaseMini)

		// without the pill: nothing on a Mac (no wings for it), the bar on Windows
		m.feedMini(false)
		m.feedSteady(false)
		if mac {
			want(3*time.Minute, phaseHidden)
		} else {
			want(3*time.Minute, phaseBar)
		}
	}

	// the island gets them after the others, so its first card is never the controls while another is there
	SetIslandCards([]IslandCard{ctl, {ID: "a"}, {ID: "b", Quiet: true}, {ID: "c"}})
	t.Cleanup(func() { SetIslandCards(nil) })
	var ids []string
	for _, c := range currentIslandCards(time.Now()) {
		ids = append(ids, c.ID)
	}
	if !slices.Equal(ids, []string{"a", "c", ctl.ID, "b"}) {
		t.Fatalf("order %q", ids)
	}
	if cardsWaiting([]IslandCard{ctl}) || !cardsWaiting([]IslandCard{ctl, {ID: "a"}}) || len(cardsLoud([]IslandCard{ctl, {ID: "a"}})) != 1 {
		t.Fatal("cardsWaiting / cardsLoud")
	}
	if cardsEqual([]IslandCard{ctl}, []IslandCard{{ID: ctl.ID, Kind: ctl.Kind, Title: ctl.Title, Buttons: ctl.Buttons}}) {
		t.Fatal("Quiet isn't compared")
	}
}
