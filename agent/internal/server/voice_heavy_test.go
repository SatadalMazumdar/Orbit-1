// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/voice"
)

// One speech model for everything: light by default; heavy chosen before it's installed says the light one reads;
// installed, one instance serves the listener and a meeting (loaded once, freed after both); not loadable, the light
// one reads and the API says why. Deleting it while a meeting reads with it is refused; deleting it puts the choice
// back to light. The choice made in voice.meeting.model before is still read.
func TestVoiceHeavyModel(t *testing.T) {
	me := newMeetEnv(t, map[int]string{1: "Shall we start?"})
	v := me.v
	if w := me.req("GET", "/api/voice", local, testKey, ""); !strings.Contains(w.Body.String(), `"model":"light","heavy":{"installed":false,"installing":false,`) {
		t.Fatalf("GET %s", w.Body)
	}
	if hv := v.heavyView(); hv.Note != "" || hv.Loaded || hv.Download <= 0 {
		t.Fatalf("view %+v", hv)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil }) // PUT turns voice on only on Windows
	if w := me.req("PUT", "/api/voice", local, testKey, `{"model":"huge"}`); w.Code != 400 {
		t.Fatalf("bad model: %d", w.Code)
	}
	w := me.req("PUT", "/api/voice", local, testKey, `{"model":"heavy"}`)
	if w.Code != 200 || !me.cfg.Get().Voice.Heavy() || !strings.Contains(w.Body.String(), `"model":"heavy","heavy":{`) ||
		!strings.Contains(w.Body.String(), `"note":"`+heavyMissing+`"`) {
		t.Fatalf("heavy, not installed: %d %s", w.Code, w.Body)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = true; return nil })
	if h, why := v.heavyAcquire(); h != nil || why != heavyMissing {
		t.Fatalf("acquired %v (%s) before it's installed", h, why)
	}
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechLight || mv.Note != heavyMissing {
		t.Fatalf("view %+v", mv)
	}
	me.v.meetStop("")

	me.set(func() { me.heavyThere = true; me.sound = playPaced(pcm48(1, 1.2)) })
	if h, _ := v.heavyAcquire(); h == nil || !v.heavyView().Loaded || v.heavyFinal() == nil { // the listener
		t.Fatal("not loaded for the listener")
	}
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechHeavy || mv.Note != "" {
		t.Fatalf("view %+v", mv)
	}
	meetWait(t, "the PC's sound read", func() bool { return len(me.lines()) > 0 })
	if got := me.lines(); !slices.Equal(got, []string{"Them: heavy: Shall we start?"}) {
		t.Fatalf("lines %q", got)
	}
	if w := me.req("DELETE", "/api/voice/heavy/install", local, testKey, ""); w.Code != 409 {
		t.Fatalf("delete while it reads a meeting: %d", w.Code)
	}
	me.v.meetStop("")
	if loads, closed := me.heavy.counts(); loads != 1 || closed != 0 {
		t.Fatalf("heavy model loaded %d, freed %d while the listener has it", loads, closed)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Model = config.SpeechLight; return nil })
	if v.heavyFinal() != nil {
		t.Fatal("commands read by the heavy model with light chosen")
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Model = config.SpeechHeavy; return nil })
	v.heavyRelease()
	if loads, closed := me.heavy.counts(); loads != 1 || closed != 1 || v.heavyView().Loaded || v.heavyFinal() != nil {
		t.Fatalf("heavy model loaded %d, freed %d", loads, closed)
	}

	heavyLoad = func() (heavyReader, error) { return nil, errors.New("not enough memory") }
	if h, why := v.heavyAcquire(); h != nil || why != heavyFailed || v.heavyView().Note != heavyFailed {
		t.Fatalf("not loadable: %v %q %+v", h, why, v.heavyView())
	}
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechLight || mv.Note != heavyFailed {
		t.Fatalf("view %+v", mv)
	}
	me.v.meetStop("")
	if w := me.req("DELETE", "/api/voice/heavy/install", local, testKey, ""); w.Code != 200 || me.cfg.Get().Voice.Heavy() ||
		!strings.Contains(w.Body.String(), `"model":"light"`) {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	// tonight's choice, made where meetings kept it
	me.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Meeting.Model = "", config.SpeechHeavy
		return nil
	})
	if w := me.req("GET", "/api/voice", local, testKey, ""); !strings.Contains(w.Body.String(), `"model":"heavy","heavy":{`) {
		t.Fatalf("older choice: %s", w.Body)
	}
}

// With the heavy model loaded, the reading that runs a command and the question for Claude are the heavy model's
// (the light one shows the words while they're said); a heavy reading that takes longer than heavyWait leaves the light
// one's, and the listener goes on.
func TestVoiceHeavyCommands(t *testing.T) {
	me := newMeetEnv(t, map[int]string{1: "Orbit, volume up", 2: "Orbit, ask Claude what's two plus to"})
	me.heavy.own = &fakeVoiceEngine{texts: map[int]string{1: "Orbit, volume down.", 2: "Orbit, ask Claude: what's two plus two?"}}
	me.set(func() { me.heavyThere = true })
	me.cfg.Update(func(c *config.Config) error { c.Voice.Model = config.SpeechHeavy; return nil })
	if h, _ := me.v.heavyAcquire(); h == nil {
		t.Fatal("not loaded")
	}
	defer me.v.heavyRelease()
	var pcm []byte
	for _, u := range []struct {
		id   int
		secs float64
	}{{0, 1}, {1, 1}, {0, 1}, {2, 2.5}, {0, 2}} {
		pcm = append(pcm, fakePCM(u.id, u.secs)...)
	}
	me.micFeed(t, pcm, func() bool { return len(me.v.status().Recent) >= 2 && !me.v.claudeBusy() })
	r := me.v.status().Recent
	if r[1].Intent != voice.VolumeDown || r[0].Intent != "claude" || r[0].Heard != "what's two plus two?" {
		t.Fatalf("recent %+v", r)
	}
	if q := me.conv(0).questions(); !slices.Equal(q, []string{"what's two plus two?"}) {
		t.Fatalf("asked %q", q)
	}
	n := me.heavy.readings()
	if n != 2 {
		t.Fatalf("the heavy model read %d times, want the command and the question", n)
	}
	heavyWait = 30 * time.Millisecond
	me.set(func() { me.heavy.delay = 400 * time.Millisecond })
	me.micFeed(t, append(fakePCM(1, 1), fakePCM(0, 1)...), func() bool { return len(me.v.status().Recent) >= 3 })
	if r := me.v.status().Recent; r[0].Intent != voice.VolumeUp {
		t.Fatalf("too slow: %+v", r[0])
	}
}

// One heavy reading at a time; a command's goes ahead of a meeting's waiting; a command that gives up waiting lets the
// meeting's go.
func TestVoiceHeavyGate(t *testing.T) {
	var g heavyGate
	ctx := context.Background()
	if err := g.enter(ctx, false); err != nil { // a meeting's stretch is read
		t.Fatal(err)
	}
	order := make(chan string, 2)
	go func() { g.enter(ctx, false); order <- "meeting"; g.leave() }()
	time.Sleep(20 * time.Millisecond)
	go func() { g.enter(ctx, true); order <- "command"; time.Sleep(10 * time.Millisecond); g.leave() }()
	time.Sleep(20 * time.Millisecond)
	select {
	case o := <-order:
		t.Fatalf("%s read while another reading ran", o)
	default:
	}
	g.leave()
	if a, b := <-order, <-order; a != "command" || b != "meeting" {
		t.Fatalf("read %s, then %s", a, b)
	}
	g.enter(ctx, false)
	short, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := g.enter(short, true); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a command that waited too long: %v", err)
	}
	g.leave()
	done := make(chan error, 1)
	go func() { done <- g.enter(ctx, false) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the meeting's reading waits for a command that gave up")
	}
}

// Installing the heavy model downloads in the background, with its progress and errors in GET's heavy.
func TestVoiceHeavyInstall(t *testing.T) {
	me := newMeetEnv(t, nil)
	release := make(chan error)
	heavyInstall = func(ctx context.Context, dir string, _ *http.Client, progress func(done, total int64)) error {
		if dir != voiceDir() {
			t.Errorf("installing in %s", dir)
		}
		progress(1, 4)
		return <-release
	}
	if w := me.req("POST", "/api/voice/heavy/install", local, testKey, ""); w.Code != 202 {
		t.Fatalf("install: %d", w.Code)
	}
	meetWait(t, "progress", func() bool { return me.v.heavyView().Progress == 0.25 })
	if w := me.req("POST", "/api/voice/heavy/install", local, testKey, ""); w.Code != 202 ||
		!strings.Contains(w.Body.String(), `"heavy":{"installed":false,"installing":true,"progress":0.25,`) {
		t.Fatalf("install again: %d %s", w.Code, w.Body)
	}
	if w := me.req("DELETE", "/api/voice/heavy/install", local, testKey, ""); w.Code != 409 {
		t.Fatalf("delete while downloading: %d", w.Code)
	}
	release <- errors.New("the server answered 503")
	meetWait(t, "the error", func() bool { return me.v.heavyView().Error != "" })
	if h := me.v.heavyView(); h.Installing || h.Installed || h.Error != "Couldn't download the heavy speech model: the server answered 503" {
		t.Fatalf("heavy %+v", h)
	}
	me.req("POST", "/api/voice/heavy/install", local, testKey, "")
	me.set(func() { me.heavyThere = true })
	release <- nil
	meetWait(t, "installed", func() bool { h := me.v.heavyView(); return h.Installed && !h.Installing })
	if h := me.v.heavyView(); h.Error != "" {
		t.Fatalf("heavy %+v", h)
	}
	heavySupported = func() bool { return false }
	if w := me.req("POST", "/api/voice/heavy/install", local, testKey, ""); w.Code != 400 {
		t.Fatalf("install off Windows: %d", w.Code)
	}
}
