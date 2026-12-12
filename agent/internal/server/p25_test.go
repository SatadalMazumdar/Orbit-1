// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/platform"
	"orbit/internal/registry"
)

// docs/PROTOCOL.md 25: the calendar on the island (Do Not Disturb: dnd_test.go).

// p25Env is an agent with a paired phone, a settable clock and a fake island.
func p25Env(t *testing.T) (*env, *syncClock, *[]platform.IslandCard) {
	t.Helper()
	clk := &syncClock{t: time.Now().UTC().Truncate(time.Second)} // cards expire on the island's (real) clock
	e := newEnv(t, func(o *Options, _ *registry.Options) { o.Now = clk.now })
	e.phone(t, "android-1")
	var cards []platform.IslandCard
	old := islandCardsSet
	islandCardsSet = func(c []platform.IslandCard) { cards = c }
	t.Cleanup(func() { islandCardsSet = old })
	return e, clk, &cards
}

func cardIDs(cs []platform.IslandCard) (out []string) {
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

// asPhoneMsg posts a message as a paired phone and waits for its handling.
func (e *env) asPhoneMsg(t *testing.T, phone, id, typ string, body any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	m, _ := json.Marshal(model.Msg{ID: id, Type: typ, To: "*", Body: raw})
	if w := e.asPhone(t, phone, "POST", "/api/msg", string(m)); w.Code != 200 {
		t.Fatalf("msg %s: %d %s", typ, w.Code, w.Body)
	}
	e.srv.bg.Wait()
}

func TestCalendarCards(t *testing.T) {
	e, clk, cards := p25Env(t)
	islandRunning.Store(true)
	t.Cleanup(func() { islandRunning.Store(false) })
	e.cfg.Update(func(c *config.Config) error {
		c.Island.Media = true
		c.MeetingWake = &config.MeetingWake{Off: true, AwayAfter: 5}
		return nil
	})
	now := clk.now()
	sync := model.CalendarSyncBody{At: now, Events: []model.CalendarEvent{
		{ID: "1", Title: "Standup", Start: now.Add(10 * time.Minute), End: now.Add(25 * time.Minute), URL: "https://meet.google.com/abc-defg-hij"},
		{ID: "2", Title: "Lunch", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), URL: "http://example.com/x"},
		{ID: "3", Title: "Broken", Start: now.Add(time.Hour), End: now.Add(time.Hour)},
	}}
	e.asPhoneMsg(t, "android-1", "c1", model.MsgCalendarSync, sync)
	view := e.srv.calendarView()
	evs := view["events"].([]model.CalendarEvent)
	if len(evs) != 2 || evs[1].URL != "" || view["next"].(model.CalendarEvent).ID != "1" {
		t.Fatalf("events %+v", view)
	}
	if len(*cards) != 0 {
		t.Fatal("a card before its time")
	}
	if in := e.inbox(t, "android-1"); len(ofType(in, model.MsgCalendarSync)) != 0 {
		t.Fatal("calendar_sync went into a phone's inbox")
	}
	clk.add(5 * time.Minute)
	e.clock.fire()
	if len(*cards) != 1 || (*cards)[0].Title != "Standup in 5 min" || !strings.Contains((*cards)[0].Text, "Google Meet") ||
		(*cards)[0].Buttons[0].ID != "join" || !(*cards)[0].Ends.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("card %+v", *cards)
	}
	e.srv.cardClicked((*cards)[0].ID, "snooze")
	if len(*cards) != 0 {
		t.Fatal("snooze kept the card")
	}
	clk.add(2*time.Minute + time.Second)
	e.clock.fire()
	if len(*cards) != 1 || (*cards)[0].Title != "Standup in 3 min" {
		t.Fatalf("after snooze %+v", *cards)
	}
	e.srv.cardClicked((*cards)[0].ID, "join")
	if e.desk.openedURLs()[0] != "https://meet.google.com/abc-defg-hij" {
		t.Fatalf("join opened %v", e.desk.openedURLs())
	}
	if e.srv.inMeeting(clk.now()) {
		t.Fatal("in a meeting before it started")
	}
	clk.add(3 * time.Minute)
	e.clock.fire()
	if !e.srv.inMeeting(clk.now()) || len(*cards) != 0 {
		t.Fatalf("meeting on: %v cards %v", e.srv.inMeeting(clk.now()), cardIDs(*cards))
	}

	// an older list loses; an empty newer one clears
	e.asPhoneMsg(t, "android-1", "c0", model.MsgCalendarSync, model.CalendarSyncBody{At: now.Add(-time.Hour)})
	if len(e.srv.calEvents(clk.now())) != 2 {
		t.Fatal("an older list won")
	}
	e.asPhoneMsg(t, "android-1", "c2", model.MsgCalendarSync, model.CalendarSyncBody{At: clk.now()})
	if len(e.srv.calEvents(clk.now())) != 0 || e.srv.inMeeting(clk.now()) {
		t.Fatal("an empty list didn't clear")
	}

	// the island off: a notification instead of a card; reminders off: nothing
	e.cfg.Update(func(c *config.Config) error { c.Island.Media = false; return nil })
	soon := clk.now().Add(3 * time.Minute)
	e.asPhoneMsg(t, "android-1", "c3", model.MsgCalendarSync, model.CalendarSyncBody{At: clk.now().Add(time.Second),
		Events: []model.CalendarEvent{{ID: "9", Title: "Review", Start: soon, End: soon.Add(time.Hour)}}})
	if n := e.desk.titles(); n[len(n)-1] != "Review in 3 min" || len(*cards) != 0 {
		t.Fatalf("notes %v cards %v", n, cardIDs(*cards))
	}

	// settings
	if w := e.req("PUT", "/api/config", local, "session", `{"island":{"meetingLead":16}}`); w.Code != 400 {
		t.Fatalf("lead 16: %d", w.Code)
	}
	if w := e.req("PUT", "/api/config", local, "session", `{"island":{"meetings":false,"meetingLead":10}}`); w.Code != 200 {
		t.Fatalf("put %d %s", w.Code, w.Body)
	}
	if isl := e.cfg.Get().Island; isl.MeetingsOn() || isl.Lead() != 10 {
		t.Fatalf("island %+v", isl)
	}
	if !e.cfg.Get().Island.TimerPillOn() {
		t.Fatal("the timer pill is on by default")
	}
	if w := e.req("PUT", "/api/config", local, "session", `{"island":{"timerPill":false}}`); w.Code != 200 || e.cfg.Get().Island.TimerPillOn() {
		t.Fatalf("timerPill off: %d %s", w.Code, w.Body)
	}
	if meetingService("https://us02web.zoom.us/j/1") != "Zoom" || meetingService("https://evil.com/meet.google.com") != "" {
		t.Fatal("services")
	}
}

func (d *fakeDesktop) openedURLs() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.opened)
}
