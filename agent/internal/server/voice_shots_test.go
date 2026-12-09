// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// shotWins puts wins (front to back) and their programs in place of the real windows.
func shotWins(t *testing.T, wins []platform.WindowInfo, exes map[uint64]string) {
	oldWins, oldProc := recWindows, recWindowProc
	t.Cleanup(func() { recWindows, recWindowProc = oldWins, oldProc })
	recWindows = func() ([]platform.WindowInfo, error) { return wins, nil }
	recWindowProc = func(id uint64) (uint32, string) { return uint32(id), exes[id] }
}

// The meeting's window when nothing is titled like a call: a call's own app's window used last (not minimised); by
// hand, the window in front when it's a call app's or a browser's, else the two in front are asked about. Why there
// is none says which app, never a title.
func TestMeetWindowFallbacks(t *testing.T) {
	exes := map[uint64]string{1: "notepad.exe", 2: "chrome.exe", 3: "chrome.exe", 4: "Zoom.exe", 5: "explorer.exe"}
	// Meet is open in a tab that isn't showing: Chrome's window in front, not the minimised one
	shotWins(t, []platform.WindowInfo{{ID: 1, Title: "Notes"}, {ID: 3, Title: "Inbox - Google Chrome", Minimized: true},
		{ID: 2, Title: "Docs - Google Chrome"}}, exes)
	if id, cands, why := meetWindow("Chrome"); id != 2 || cands != nil || why != "" {
		t.Fatalf("Chrome call, no Meet title: %d %v %q", id, cands, why)
	}
	shotWins(t, []platform.WindowInfo{{ID: 1, Title: "Notes"}, {ID: 3, Title: "Secret plans - Google Chrome", Minimized: true}}, exes)
	if id, _, why := meetWindow("Chrome"); id != 0 || why != "only minimised Chrome windows" {
		t.Fatalf("minimised: %d %q", id, why)
	}
	if id, _, why := meetWindow("Zoom"); id != 0 || why != "no Zoom window open" {
		t.Fatalf("no window: %d %q", id, why)
	}
	// by hand, Chrome in front: that one
	shotWins(t, []platform.WindowInfo{{ID: 2, Title: "Docs - Google Chrome"}, {ID: 1, Title: "Notes"}}, exes)
	if id, _, _ := meetWindow(""); id != 2 {
		t.Fatalf("by hand over Chrome: %d", id)
	}
	// by hand, a titled call window wins over the one in front
	shotWins(t, []platform.WindowInfo{{ID: 2, Title: "Docs - Google Chrome"}, {ID: 4, Title: "Zoom Meeting"}}, exes)
	if id, _, _ := meetWindow(""); id != 4 {
		t.Fatalf("by hand with a call window: %d", id)
	}
	// by hand over something else: the two in front are asked about
	shotWins(t, []platform.WindowInfo{{ID: 1, Title: "Notes"}, {ID: 5, Title: "Downloads", Minimized: true},
		{ID: 5, Title: "Pictures"}, {ID: 1, Title: "More notes"}}, exes)
	if id, cands, _ := meetWindow(""); id != 0 || len(cands) != 2 || cands[0].Title != "Notes" || cands[1].Title != "Pictures" {
		t.Fatalf("by hand over Notepad: %d %+v", id, cands)
	}
	shotWins(t, nil, exes)
	if id, cands, why := meetWindow(""); id != 0 || cands != nil || why != "no window open" {
		t.Fatalf("nothing open: %d %v %q", id, cands, why)
	}
}

// Settings' Screenshots: Whole screen grabs the screen the meeting's window is on (the main one while it isn't
// known), none while the screen is locked; Off takes none. Why none are taken is logged once per reason and shown in
// GET /api/voice.
func TestRecordShotsModes(t *testing.T) {
	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error {
		c.Voice.Meeting.AskOff, c.Voice.Meeting.Shots = true, config.MeetShotsScreen
		return nil
	})
	shotWins(t, []platform.WindowInfo{{ID: 7, Title: "Notes"}}, map[uint64]string{7: "notepad.exe"})
	oldScreen, oldCap, oldLocked := recScreen, recCapture, recLocked
	t.Cleanup(func() { recScreen, recCapture, recLocked = oldScreen, oldCap, oldLocked })
	locked := false
	recLocked = func() bool { return locked }
	var screens []uint64
	recScreen = func(id uint64) (*image.RGBA, error) { screens = append(screens, id); return slide(len(screens)), nil }
	recCapture = func(id uint64) (*image.RGBA, error) { t.Fatal("a window captured"); return nil, nil }
	if err := re.v.meetBeginRec("Zoom", false); err != nil {
		t.Fatal(err)
	}
	r := re.v.meetNow()
	m := r.rec
	m.shot(r.ctx, re.v, r) // no Zoom window: the main screen
	m.shot(r.ctx, re.v, r)
	if len(screens) != 2 || screens[0] != 0 || len(m.shots.files()) != 2 {
		t.Fatalf("whole screen: %v %+v", screens, m.shots.files())
	}
	if mv := re.v.meetView(); mv.Shots != config.MeetShotsScreen || mv.ShotsKept != 2 || mv.ShotsDir == "" || mv.ShotsWhy != "" {
		t.Fatalf("view %+v", mv)
	}
	locked = true // the lock screen isn't taken
	m.shot(r.ctx, re.v, r)
	if mv := re.v.meetView(); len(screens) != 2 || mv.ShotsWhy != "the screen is locked" {
		t.Fatalf("locked: %v %q", screens, mv.ShotsWhy)
	}
	locked = false

	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Shots = config.MeetShotsOff; return nil })
	logs := captureLog(t)
	m.shot(r.ctx, re.v, r)
	m.shot(r.ctx, re.v, r)
	if len(screens) != 2 || strings.Count(logs(), "voice: screenshots: off in Settings") != 1 {
		t.Fatalf("off: %v, log %q", screens, logs())
	}
	if mv := re.v.meetView(); mv.ShotsWhy != "off in Settings" {
		t.Fatalf("why %q", mv.ShotsWhy)
	}

	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.Shots = ""; return nil }) // the meeting's window
	m.shot(r.ctx, re.v, r)
	if !strings.Contains(logs(), "voice: screenshots: no meeting window found (no Zoom window open)") {
		t.Fatalf("log %q", logs())
	}
}

// captureLog collects what logf writes from now on (until the test ends).
func captureLog(t *testing.T) func() string {
	var mu sync.Mutex
	var b strings.Builder
	old := logf
	t.Cleanup(func() { logf = old })
	logf = func(format string, a ...any) {
		mu.Lock()
		fmt.Fprintf(&b, format+"\n", a...)
		mu.Unlock()
		old(format, a...)
	}
	return func() string { mu.Lock(); defer mu.Unlock(); return b.String() }
}

// notes.md says how many screenshots were kept and where, or why there are none; PUT /api/voice sets what they are of.
func TestShotsNotesAndSetting(t *testing.T) {
	d := recDone{shots: []recShot{{"shots/0001.jpg", 0}, {"shots/0002.jpg", 160000}}}
	if f := notesFile(d, notesSplit("# Notes"), nil, ""); !strings.Contains(f, "- Screenshots (2, in shots/): [00:00](shots/0001.jpg) [00:10](shots/0002.jpg)") {
		t.Fatalf("notes:\n%s", f)
	}
	if f := notesFile(recDone{shotsWhy: "off in Settings"}, notesSplit("# Notes"), nil, ""); !strings.Contains(f, "- No screenshots: off in Settings") {
		t.Fatalf("notes:\n%s", f)
	}
	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil }) // no listener to restart
	for _, c := range []struct {
		body string
		code int
		want string
	}{{`{"meeting":{"shots":"screen"}}`, 200, "screen"}, {`{"meeting":{"shots":"desktop"}}`, 400, "screen"},
		{`{"meeting":{"shots":"off"}}`, 200, "off"}, {`{"meeting":{"shots":"window"}}`, 200, ""}} {
		if w := re.req("PUT", "/api/voice", local, testKey, c.body); w.Code != c.code || re.cfg.Get().Voice.Meeting.Shots != c.want {
			t.Fatalf("%s: %d %s, config %q", c.body, w.Code, w.Body, re.cfg.Get().Voice.Meeting.Shots)
		}
	}
	if !strings.Contains(re.req("GET", "/api/voice", local, testKey, "").Body.String(), `"shots":"window"`) {
		t.Fatal("GET: shots")
	}
}

// Microsoft Teams: the new one (ms-teams, its meeting window a top-level window of its own), the classic one (Teams)
// and Teams on the web. The meeting's window, never the main or chat window or the sharing toolbar; while it is
// minimised, Teams' other window stands in (logged), a browser's other pages never do.
func TestMeetWindowTeams(t *testing.T) {
	if callApp("ms-teams.exe") != "Teams" || callApp("Teams.exe") != "Teams" || callApp("msedgewebview2.exe") != "Teams" {
		t.Fatal("Teams' programs")
	}
	exes := map[uint64]string{1: "ms-teams.exe", 2: "ms-teams.exe", 3: "ms-teams.exe", 4: "Teams.exe", 5: "Teams.exe",
		6: "msedge.exe", 7: "msedge.exe", 8: "chrome.exe", 9: "chrome.exe", 10: "ms-teams.exe"}
	for _, c := range []struct {
		name string
		call string
		wins []platform.WindowInfo
		want uint64
	}{
		{"new Teams: the meeting window, not the toolbar or chat", "Teams", []platform.WindowInfo{
			{ID: 3, Title: "Sharing control bar | Microsoft Teams"}, {ID: 1, Title: "Chat | Microsoft Teams"},
			{ID: 2, Title: "Meeting with Alex Morgan | Microsoft Teams"}}, 2},
		{"new Teams: a channel meeting", "Teams", []platform.WindowInfo{{ID: 1, Title: "Calendar | Microsoft Teams"},
			{ID: 2, Title: "Meeting in General | Microsoft Teams"}}, 2},
		{"new Teams: a call", "Teams", []platform.WindowInfo{{ID: 1, Title: "Calls | Microsoft Teams"},
			{ID: 2, Title: "Call with Sam | Microsoft Teams"}}, 2},
		{"classic Teams", "Teams", []platform.WindowInfo{{ID: 4, Title: "Microsoft Teams"},
			{ID: 5, Title: "Meeting with Alex | Microsoft Teams"}}, 5},
		{"Teams in Edge", "Edge", []platform.WindowInfo{{ID: 6, Title: "Chat | Microsoft Teams - Microsoft Edge"},
			{ID: 7, Title: "Meeting with Alex | Microsoft Teams - Microsoft Edge"}}, 7},
		{"Teams (free) in Chrome: its page over another", "Chrome", []platform.WindowInfo{{ID: 8, Title: "Inbox - Google Chrome"},
			{ID: 9, Title: "Chat | Microsoft Teams - Google Chrome"}}, 9},
		{"by hand: the Teams meeting window", "", []platform.WindowInfo{{ID: 8, Title: "Inbox - Google Chrome"},
			{ID: 3, Title: "Sharing control bar | Microsoft Teams"}, {ID: 2, Title: "Meeting with Alex | Microsoft Teams"}}, 2},
		{"only the toolbar and the main window: the main window", "Teams", []platform.WindowInfo{
			{ID: 3, Title: "Sharing control bar | Microsoft Teams"}, {ID: 1, Title: "Chat | Microsoft Teams"}}, 1},
		{"the meeting window minimised: still the one", "Teams", []platform.WindowInfo{{ID: 1, Title: "Chat | Microsoft Teams"},
			{ID: 2, Title: "Meeting with Alex | Microsoft Teams", Minimized: true}}, 2},
		{"a shown meeting window over a minimised one", "Teams", []platform.WindowInfo{
			{ID: 2, Title: "Meeting with Alex | Microsoft Teams", Minimized: true}, {ID: 10, Title: "Meeting with Sam | Microsoft Teams"}}, 10},
	} {
		shotWins(t, c.wins, exes)
		if id, cands, why := meetWindow(c.call); id != c.want {
			t.Errorf("%s: %d %v %q, want %d", c.name, id, cands, why, c.want)
		}
	}

	// recording: the meeting window minimised, Teams' main window stands in, logged once; back again, the meeting's
	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.AskOff = true; return nil })
	wins := []platform.WindowInfo{{ID: 3, Title: "Sharing control bar | Microsoft Teams"}, {ID: 1, Title: "Chat | Microsoft Teams"},
		{ID: 2, Title: "Meeting with Alex | Microsoft Teams"}}
	shotWins(t, wins, exes)
	min2 := false
	var captured []uint64
	oldCap := recCapture
	t.Cleanup(func() { recCapture = oldCap })
	recCapture = func(id uint64) (*image.RGBA, error) {
		if id == 2 && min2 {
			return nil, platform.ErrWindowMinimized
		}
		captured = append(captured, id)
		return slide(len(captured)), nil
	}
	logs := captureLog(t)
	if err := re.v.meetBeginRec("Teams", false); err != nil {
		t.Fatal(err)
	}
	r := re.v.meetNow()
	r.rec.shot(r.ctx, re.v, r)
	min2 = true
	r.rec.shot(r.ctx, re.v, r)
	r.rec.shot(r.ctx, re.v, r)
	if mv := re.v.meetView(); mv.ShotsWhy != "the meeting window is minimised: another Teams window instead" {
		t.Fatalf("note %q", mv.ShotsWhy)
	}
	min2 = false
	r.rec.shot(r.ctx, re.v, r)
	if !slices.Equal(captured, []uint64{2, 1, 1, 2}) || len(r.rec.shots.files()) != 4 ||
		strings.Count(logs(), "screenshots: the meeting window is minimised: another Teams window instead") != 1 {
		t.Fatalf("captured %v, kept %d, log %q", captured, len(r.rec.shots.files()), logs())
	}
}
