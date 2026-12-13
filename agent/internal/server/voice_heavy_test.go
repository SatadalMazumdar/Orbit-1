// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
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
	if w := me.req("GET", "/api/voice", local, testKey, ""); !strings.Contains(w.Body.String(), `"model":"light","models":[`) ||
		!strings.Contains(w.Body.String(), `"heavy":{"installed":false,"installing":false,`) {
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
	if w.Code != 200 || !me.cfg.Get().Voice.Heavy() || !strings.Contains(w.Body.String(), `"model":"heavy","models":[`) ||
		!strings.Contains(w.Body.String(), `"note":"`+modelMissing("heavy")+`"`) {
		t.Fatalf("heavy, not installed: %d %s", w.Code, w.Body)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = true; return nil })
	if h, why := v.heavyAcquire("heavy"); h != nil || why != modelMissing("heavy") {
		t.Fatalf("acquired %v (%s) before it's installed", h, why)
	}
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechLight || mv.Note != modelMissing("heavy") {
		t.Fatalf("view %+v", mv)
	}
	me.v.meetStop("")

	me.set(func() { me.heavyThere = true; me.sound = playPaced(pcm48(1, 1.2)) })
	if h, _ := v.heavyAcquire("heavy"); h == nil || !v.heavyView().Loaded || v.heavyFinal() == nil { // the listener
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

	heavyLoad = func(string) (heavyReader, error) { return nil, errors.New("not enough memory") }
	if h, why := v.heavyAcquire("heavy"); h != nil || why != modelFailed("heavy") || v.heavyView().Note != modelFailed("heavy") {
		t.Fatalf("not loadable: %v %q %+v", h, why, v.heavyView())
	}
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != config.SpeechLight || mv.Note != modelFailed("heavy") {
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
	if w := me.req("GET", "/api/voice", local, testKey, ""); !strings.Contains(w.Body.String(), `"model":"heavy","models":[`) {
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
	if h, _ := me.v.heavyAcquire("heavy"); h == nil {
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
	// a command runs off the listening loop (voiceState.said), so the question can be answered before the volume
	// change ends: the recent list's order isn't fixed
	r := me.v.status().Recent
	vol := slices.ContainsFunc(r, func(h voiceHeard) bool { return h.Intent == voice.VolumeDown })
	ask := slices.ContainsFunc(r, func(h voiceHeard) bool { return h.Intent == "claude" && h.Heard == "what's two plus two?" })
	if len(r) != 2 || !vol || !ask {
		t.Fatalf("recent %+v", r)
	}
	if q := me.conv(0).questions(); !slices.Equal(q, []string{"what's two plus two?"}) {
		t.Fatalf("asked %q", q)
	}
	n := me.heavy.readings()
	if n != 2 {
		t.Fatalf("the heavy model read %d times, want the command and the question", n)
	}
	heavyWait = func(string) time.Duration { return 30 * time.Millisecond }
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
	heavyInstall = func(ctx context.Context, dir, id string, _ *http.Client, progress func(done, total int64)) error {
		if dir != voiceDir() || id != "heavy" {
			t.Errorf("installing %s in %s", id, dir)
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
	if w := me.req("POST", "/api/voice/models/whisper-large/install", local, testKey, ""); w.Code != 409 ||
		!strings.Contains(w.Body.String(), "Heavy (Parakeet 0.6B) is still downloading") {
		t.Fatalf("a second download at once: %d %s", w.Code, w.Body)
	}
	release <- errors.New("the server answered 503")
	meetWait(t, "the error", func() bool { return me.v.heavyView().Error != "" })
	if h := me.v.heavyView(); h.Installing || h.Installed || h.Error != "Couldn't download Heavy (Parakeet 0.6B): the server answered 503" {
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

// heavyView is "heavy" as GET /api/voice's heavy says it.
func (v *voiceState) heavyView() heavyView { return heavyOf(v.modelViews()) }

// The catalogue: GET lists every model with its numbers; any of them may be chosen, anything else is refused. Only one
// model besides the light one is in memory: another one waits for its users to let go, and a meeting read with one
// keeps it (choosing another is refused till it ends). Deleting one leaves the others; the light
// one goes only with the whole of voice.
func TestVoiceModels(t *testing.T) {
	me := newMeetEnv(t, map[int]string{1: "Shall we start?"})
	v := me.v
	var got voiceView
	w := me.req("GET", "/api/voice", local, testKey, "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Models) != len(voice.Models) {
		t.Fatalf("GET %v %s", err, w.Body)
	}
	for i, m := range voice.Models {
		mv := got.Models[i]
		if mv.ID != m.ID || mv.Name != m.Name || mv.Line != m.Line || mv.Memory != m.Memory || mv.Download <= 0 ||
			mv.Chosen != (m.ID == "light") || mv.Kind != m.Kind || mv.Licence != m.Licence {
			t.Errorf("%s: %+v", m.ID, mv)
		}
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = false; return nil })
	if w := me.req("PUT", "/api/voice", local, testKey, `{"model":"whisper-small"}`); w.Code != 400 {
		t.Fatalf("unknown model: %d", w.Code)
	}
	if w := me.req("PUT", "/api/voice", local, testKey, `{"model":"whisper-turbo"}`); w.Code != 200 ||
		!strings.Contains(w.Body.String(), `"note":"`+modelMissing("whisper-turbo")+`"`) {
		t.Fatalf("turbo, not installed: %d %s", w.Code, w.Body)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = true; return nil })
	me.set(func() { me.heavyThere = true })

	// one in memory at a time
	if h, _ := v.heavyAcquire("heavy"); h == nil {
		t.Fatal("heavy not loaded")
	}
	if h, why := v.heavyAcquire("whisper-turbo"); h != nil || why != heavyBusy {
		t.Fatalf("two loaded: %v %q", h, why)
	}
	if v.heavyFinal() != nil {
		t.Fatal("commands read by heavy with turbo chosen")
	}
	v.heavyRelease()
	if h, _ := v.heavyAcquire("whisper-turbo"); h == nil {
		t.Fatal("turbo not loaded")
	}
	if c, ok := v.heavyFinal().(heavyCommand); !ok || c.wait != 4*time.Second {
		t.Fatalf("final %+v", v.heavyFinal())
	}
	if loads, closed := me.heavy.counts(); loads != 2 || closed != 1 || !slices.Equal(me.heavy.ids, []string{"heavy", "whisper-turbo"}) {
		t.Fatalf("loaded %d %v, freed %d", loads, me.heavy.ids, closed)
	}
	if ms := v.modelViews(); !ms[3].Loaded || !ms[3].Chosen || ms[3].Note != "" || ms[1].Loaded {
		t.Fatalf("views %+v", ms)
	}

	// a meeting read with it keeps it
	me.v.meetStart()
	if mv := me.v.meetView(); mv.Reading != "whisper-turbo" || mv.Note != "" {
		t.Fatalf("view %+v", mv)
	}
	if w := me.req("PUT", "/api/voice", local, testKey, `{"model":"whisper-large"}`); w.Code != 409 ||
		!strings.Contains(w.Body.String(), "it is read with Whisper large-v3-turbo") {
		t.Fatalf("another model during the meeting: %d %s", w.Code, w.Body)
	}
	if w := me.req("DELETE", "/api/voice/models/whisper-turbo/install", local, testKey, ""); w.Code != 409 {
		t.Fatalf("delete while it reads a meeting: %d", w.Code)
	}
	me.v.meetStop("")
	v.heavyRelease()

	for _, c := range []struct {
		method, path string
		code         int
	}{{"DELETE", "/api/voice/models/light/install", 400}, {"DELETE", "/api/voice/models/huge/install", 404},
		{"POST", "/api/voice/models/huge/install", 404}} {
		if w := me.req(c.method, c.path, local, testKey, ""); w.Code != c.code {
			t.Errorf("%s %s: %d", c.method, c.path, w.Code)
		}
	}
	// deleting the chosen one puts the choice back to light; the others stay
	dir := voiceDir()
	for _, id := range []string{"heavy", "whisper-large"} {
		m, _ := voice.ModelByID(id)
		os.MkdirAll(m.Folder(dir), 0o755)
		os.WriteFile(filepath.Join(m.Folder(dir), ".installed"), nil, 0o644)
	}
	me.cfg.Update(func(c *config.Config) error { c.Voice.Model = "whisper-large"; return nil })
	if w := me.req("DELETE", "/api/voice/models/whisper-large/install", local, testKey, ""); w.Code != 200 ||
		me.cfg.Get().Voice.Speech() != config.SpeechLight {
		t.Fatalf("delete the chosen one: %d %s", w.Code, w.Body)
	}
	large, _ := voice.ModelByID("whisper-large")
	heavy, _ := voice.ModelByID("heavy")
	if _, err := os.Stat(large.Folder(dir)); err == nil {
		t.Error("large-v3 is still there")
	}
	if _, err := os.Stat(heavy.Folder(dir)); err != nil {
		t.Error("deleting one deleted another")
	}
	// deleting the one Dictation reads with (and meetings) puts theirs back to the commands' one
	me.cfg.Update(func(c *config.Config) error {
		c.Voice.Dictation.Speech, c.Voice.Meeting.Speech = "heavy", "heavy"
		return nil
	})
	if w := me.req("DELETE", "/api/voice/models/heavy/install", local, testKey, ""); w.Code != 200 ||
		me.cfg.Get().Voice.Dictation.Speech != "" || me.cfg.Get().Voice.Meeting.Speech != "" {
		t.Fatalf("delete Dictation's: %d %s", w.Code, w.Body)
	}
}
