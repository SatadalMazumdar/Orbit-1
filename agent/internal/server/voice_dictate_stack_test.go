// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// dictSlow is the fake speech model with a slow reader: each reading takes per (the big model on a busy PC), and
// waits while gate is set (a reading that doesn't end until the test says). It reads every utterance in the audio,
// in order (fakeVoiceEngine reads only the last), so audio of one dictation landing in another shows. Loads and
// frees are counted.
type dictSlow struct {
	*fakeVoiceEngine
	per    time.Duration
	gate   atomic.Pointer[chan struct{}]
	loads  *atomic.Int32
	closes *atomic.Int32
}

func (e *dictSlow) Transcribe(s []float32) (string, error) {
	if g := e.gate.Load(); g != nil {
		<-*g
	}
	time.Sleep(e.per)
	var out []string
	last := -1
	for _, v := range s {
		if v == 0 {
			continue
		}
		if id := int(math.Round(float64(v)*32768)) / 328; id != last {
			out, last = append(out, e.texts[id]), id
		}
	}
	return strings.Join(out, " "), nil
}

func (e *dictSlow) Close() { e.closes.Add(1) }

// slow gives r a slow speech model (per a reading).
func (r *dictRig) slow(per time.Duration) *dictSlow {
	e := &dictSlow{fakeVoiceEngine: r.eng, per: per, loads: &atomic.Int32{}, closes: &atomic.Int32{}}
	r.eng.texts[6] = "see you soon."
	voiceLoad = func() (voiceEngine, error) { e.loads.Add(1); return e, nil }
	return e
}

// hold is one hold of the shortcut: pressed, utterance id spoken for secs (0: a tap), let go.
func (r *dictRig) hold(id int, secs float64) {
	r.key(dictHold, platform.DictDown)
	r.opened()
	if secs > 0 {
		r.speak(0, 0.2)
		r.speak(id, secs)
		r.speak(0, 0.2)
		r.after(time.Duration((secs + 0.6) * float64(time.Second)))
	} else {
		r.after(100 * time.Millisecond)
	}
	r.key(dictHold, platform.DictUp)
}

// typings is what was typed, a call each.
func (r *dictRig) typings() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.typed)
}

func (r *dictRig) setMods(on bool) {
	r.mu.Lock()
	r.mods = on
	r.mu.Unlock()
}

// The owner's case (2026-12-09): a hold let go by accident, the shortcut pressed again at once while the first was
// still being read, and spoken into. Before, the press started nothing (one dictation at a time), the first one's
// microphone stayed open, so the start of the second went into the first and the rest was lost, and the first's
// text, ready while the keys were down again, went to the Copy card after 2 s instead of being typed. Now: both, in
// order, typed as one once the second hold ends.
func TestDictateStackOwner(t *testing.T) {
	r := newDictRig(t)
	r.slow(80 * time.Millisecond)
	dictModsWait = 300 * time.Millisecond
	r.hold(1, 1.5) // let go by accident
	r.setMods(true)
	r.key(dictHold, platform.DictDown) // pressed again while the first is read
	r.opened()
	time.Sleep(30 * time.Millisecond)
	r.speak(0, 0.2)
	r.speak(5, 1.5)
	time.Sleep(500 * time.Millisecond) // the first is read by now, the keys still down: nothing typed, no Copy card
	if got := r.typings(); len(got) != 0 {
		t.Fatalf("typed while the shortcut was held: %q", got)
	}
	if c := r.card(); c != nil {
		t.Fatalf("a card while held: %+v", c)
	}
	r.speak(0, 0.2)
	r.after(3 * time.Second)
	r.key(dictHold, platform.DictUp)
	r.setMods(false)
	r.done()
	if got := r.typings(); !slices.Equal(got, []string{"Hello world. And send it on friday "}) {
		t.Fatalf("typed %q", got)
	}
}

// Three holds in a row while the earlier ones are read: all three, in order, as one run; a tap among them types
// nothing and drops nothing.
func TestDictateStackThreeAndTap(t *testing.T) {
	r := newDictRig(t)
	r.slow(60 * time.Millisecond)
	r.hold(1, 1.5)
	r.hold(5, 1.5)
	r.hold(6, 1.5)
	r.done()
	if got := r.typings(); !slices.Equal(got, []string{"Hello world. And send it on friday See you soon. "}) {
		t.Fatalf("three: %q", got)
	}
	r.mu.Lock()
	r.typed = nil
	r.mu.Unlock()
	r.hold(1, 1.5)
	r.hold(0, 0) // a tap
	r.hold(5, 1.5)
	r.done()
	if got := r.typings(); !slices.Equal(got, []string{"Hello world. And send it on friday "}) {
		t.Fatalf("with a tap between: %q", got)
	}
}

// Cancel (hands-free) cancels the dictation being spoken only: the one before it is still typed.
func TestDictateStackCancel(t *testing.T) {
	r := newDictRig(t)
	e := r.slow(40 * time.Millisecond)
	g := make(chan struct{})
	e.gate.Store(&g) // the first isn't read until the second is cancelled
	r.hold(1, 1.5)
	r.key(dictToggle, platform.DictDown)
	r.opened()
	r.speak(5, 1.5)
	r.e.srv.cardClicked(dictCtlCardID, "cancel")
	for deadline := time.Now().Add(2 * time.Second); ; {
		r.v.dict.mu.Lock()
		spoken := r.v.dict.run
		r.v.dict.mu.Unlock()
		if spoken == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("not cancelled")
		}
		time.Sleep(time.Millisecond)
	}
	e.gate.Store(nil)
	close(g)
	r.done()
	if got := r.typings(); !slices.Equal(got, []string{"Hello world. "}) {
		t.Fatalf("typed %q", got)
	}
}

// At most dictWaitMax dictations wait: a 6th press says so and starts nothing; the five are typed, in order.
func TestDictateStackSixth(t *testing.T) {
	r := newDictRig(t)
	e := r.slow(0)
	g := make(chan struct{})
	e.gate.Store(&g)
	ids := []int{1, 5, 6, 1, 5}
	for _, id := range ids {
		r.hold(id, 1)
	}
	r.key(dictHold, platform.DictDown)
	if c := r.card(); c == nil || c.Text != dictBusy {
		t.Fatalf("6th press: %+v", c)
	}
	select {
	case <-r.opens:
		t.Fatal("the 6th press opened the microphone")
	default:
	}
	r.key(dictHold, platform.DictUp)
	e.gate.Store(nil)
	close(g)
	r.done()
	want := "Hello world. And send it on friday See you soon. Hello world. And send it on friday "
	if got := strings.Join(r.typings(), ""); got != want {
		t.Fatalf("typed %q", got)
	}
}

// Dictation switched off with texts waiting: the one being spoken ends, those spoken before it are still typed.
func TestDictateStackOff(t *testing.T) {
	r := newDictRig(t)
	e := r.slow(20 * time.Millisecond)
	g := make(chan struct{})
	e.gate.Store(&g)
	ctx, cancel := context.WithCancel(context.Background())
	managed := make(chan struct{})
	go func() { defer close(managed); r.v.dictManage(ctx) }() // as startVoice runs it
	defer func() { cancel(); <-managed }()
	r.hold(1, 1.5)
	r.key(dictHold, platform.DictDown)
	r.opened()
	r.speak(5, 1)
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Dictation.On = false; return nil })
	for deadline := time.Now().Add(2 * time.Second); ; {
		r.v.dict.mu.Lock()
		spoken := r.v.dict.run
		r.v.dict.mu.Unlock()
		if spoken == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the dictation being spoken didn't end")
		}
		time.Sleep(time.Millisecond)
	}
	e.gate.Store(nil)
	close(g)
	r.done()
	if got := r.typings(); !slices.Equal(got, []string{"Hello world. "}) {
		t.Fatalf("typed %q", got)
	}
}

// With voice commands off the speech model is loaded at the first press, kept while dictations come and for
// dictKeep after the last, then freed.
func TestDictateStackModelKept(t *testing.T) {
	r := newDictRig(t)
	e := r.slow(0)
	dictKeep = 400 * time.Millisecond
	r.hold(1, 1)
	r.done()
	time.Sleep(100 * time.Millisecond)
	r.hold(5, 1)
	r.done()
	if n := e.loads.Load(); n != 1 {
		t.Fatalf("loaded %d times", n)
	}
	if e.closes.Load() != 0 {
		t.Fatal("freed while kept")
	}
	for deadline := time.Now().Add(3 * time.Second); e.closes.Load() == 0; {
		if time.Now().After(deadline) {
			t.Fatal("never freed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.v.mu.Lock()
	eng := r.v.engine
	r.v.mu.Unlock()
	if eng != nil {
		t.Fatal("the engine is still loaded")
	}
	if got := strings.Join(r.typings(), ""); got != "Hello world. And send it on friday " {
		t.Fatalf("typed %q", got)
	}
}

// dictPill records what the status pill and the dictation panel are given.
type dictPill struct {
	mu     sync.Mutex
	status []platform.IslandStatus
	panel  *platform.IslandDictPanel
	on     func(string)
	panels []platform.IslandDictPanel // every panel given (nil ones left out)
}

func (r *dictRig) pill() *dictPill {
	p := &dictPill{}
	islandStatusSupported = func() bool { return true }
	islandStatusSet = func(l []platform.IslandStatus) { p.mu.Lock(); p.status = slices.Clone(l); p.mu.Unlock() }
	dictPanelSet = func(d *platform.IslandDictPanel, on func(string)) {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.panel, p.on = d, on
		if d != nil {
			p.panels = append(p.panels, *d)
		}
	}
	r.e.cfg.Update(func(c *config.Config) error { c.Island.Bar = true; c.Island.FloatStatus = nil; return nil })
	return p
}

func (p *dictPill) sign() *platform.IslandStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.status {
		if s.ID == dictStatusID {
			return &s
		}
	}
	return nil
}

func (p *dictPill) now() *platform.IslandDictPanel {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.panel
}

func dictWait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !ok(); {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(time.Millisecond)
	}
}

// With the status pill: while one is spoken, no card at all, only the pill's lively microphone; the panel has its
// words, and the earlier texts not typed yet above them; while texts are written, a steady pencil; then nothing.
// Hands-free has Stop and Cancel in the panel, and Stop types.
func TestDictateStackPill(t *testing.T) {
	r := newDictRig(t)
	e := r.slow(30 * time.Millisecond)
	p := r.pill()
	g := make(chan struct{})
	r.key(dictHold, platform.DictDown)
	r.opened()
	if s := p.sign(); s == nil || s.Icon != "mic" || !s.Live || !s.Panel || s.Words != dictTitle {
		t.Fatalf("sign while held: %+v", s)
	}
	if len(r.e.srv.Cards()) != 0 {
		t.Fatalf("cards while dictating: %+v", r.e.srv.Cards())
	}
	r.speak(0, 0.2)
	r.speak(1, 1.5)
	r.speak(0, 0.8) // a pause: the piece is read while held
	dictWait(t, "the words in the panel", func() bool { d := p.now(); return d != nil && d.Listening && d.Text == "um, hello world." })
	e.gate.Store(&g) // the rest waits
	r.after(3 * time.Second)
	r.key(dictHold, platform.DictUp)
	r.key(dictToggle, platform.DictDown) // hands-free, at once
	r.opened()
	dictWait(t, "hands-free in the panel", func() bool {
		d := p.now()
		return d != nil && d.Listening && d.Buttons && len(d.Waiting) == 1
	})
	if len(r.e.srv.Cards()) != 0 {
		t.Fatalf("cards while dictating hands-free: %+v", r.e.srv.Cards())
	}
	r.speak(5, 1.5)
	p.mu.Lock()
	on := p.on
	p.mu.Unlock()
	on(platform.DictActStop)
	dictWait(t, "the pencil while writing", func() bool { s := p.sign(); return s != nil && s.Icon == "edit" && !s.Live })
	e.gate.Store(nil)
	close(g)
	r.done()
	if got := r.typings(); !slices.Equal(got, []string{"Hello world. And send it on friday "}) {
		t.Fatalf("typed %q", got)
	}
	dictWait(t, "the sign goes", func() bool { return p.sign() == nil && p.now() == nil })
	if c := r.card(); c != nil {
		t.Fatalf("card after typing: %+v", c)
	}
	// what must be seen still shows as a card: nothing heard; can't start; the Copy card
	r.hold(4, 1)
	r.done()
	if c := r.card(); c == nil || c.Text != dictNothing {
		t.Fatalf("nothing heard: %+v", c)
	}
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Mic = ""; return nil })
	r.key(dictHold, platform.DictDown)
	if c := r.card(); c == nil || c.Text != dictNoMic || c.Accent != "bad" {
		t.Fatalf("can't start: %+v", c)
	}
	r.key(dictHold, platform.DictUp)
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Mic = "mic1"; return nil })
	r.mu.Lock()
	r.typeErr = platform.ErrTypeAdmin
	r.mu.Unlock()
	r.hold(1, 1)
	r.done()
	if c := r.card(); c == nil || c.Title != dictAdminTitle || c.Text != "Hello world. " {
		t.Fatalf("copy card: %+v", c)
	}
}

// Dictation's language: as set for voice (the default), English, or Hindi and English — each reaches the reader;
// Hindi only with a model that can read it; the panel's chip shows it and a click switches and saves it.
func TestDictateLanguage(t *testing.T) {
	r := newDictRig(t)
	v := r.v
	v.heavy.mu.Lock()
	v.heavy.eng, v.heavy.id = &fakeVoiceEngine{}, "whisper-turbo"
	v.heavy.mu.Unlock()
	t.Cleanup(func() { v.heavy.mu.Lock(); v.heavy.eng, v.heavy.id = nil, ""; v.heavy.mu.Unlock() })
	langOf := func(voiceLang, dictLang, model string) (string, bool) {
		r.e.cfg.Update(func(c *config.Config) error {
			c.Voice.Language, c.Voice.Dictation.Language, c.Voice.Model = voiceLang, dictLang, model
			return nil
		})
		v.heavy.mu.Lock()
		v.heavy.id = model
		v.heavy.mu.Unlock()
		h, ok := v.dictFinal(r.e.cfg.Get().Voice, &dictModels{heavy: model, read: &fakeVoiceEngine{}}).(heavyCommand)
		return h.lang, ok
	}
	for _, c := range []struct{ voiceLang, dictLang, model, want string }{
		{config.SpeechHindiEnglish, "", "whisper-turbo", voice.LangHindiEnglish}, // as set for voice
		{config.SpeechEnglish, "", "whisper-turbo", ""},
		{config.SpeechHindiEnglish, config.SpeechEnglish, "whisper-turbo", ""},                     // English whatever voice says
		{config.SpeechEnglish, config.SpeechHindiEnglish, "whisper-turbo", voice.LangHindiEnglish}, // Hindi for dictation only
		{config.SpeechHindiEnglish, config.SpeechHindiEnglish, "whisper-distil", ""},               // a model that can't read Hindi
	} {
		if got, ok := langOf(c.voiceLang, c.dictLang, c.model); !ok || got != c.want {
			t.Errorf("%+v: read in %q (%v)", c, got, ok)
		}
	}
	// a model that can't read Hindi: no chip, and Hindi isn't offered
	if chip := v.dictLangChip(); chip != "" {
		t.Errorf("chip with whisper-distil: %q", chip)
	}
	e := r.e
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"language":"hi-en"}`); w.Code != 400 ||
		!strings.HasPrefix(errorOf(t, w), "Hindi needs Whisper") {
		t.Fatalf("hi-en with a model that can't: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/voice/dictation", local, testKey, ""); !strings.Contains(w.Body.String(), `"hindi":false`) {
		t.Fatalf("GET: %s", w.Body)
	}
	// one that can: offered, the chip switches and saves
	langOf(config.SpeechEnglish, "", "whisper-turbo")
	if w := e.req("GET", "/api/voice/dictation", local, testKey, ""); !strings.Contains(w.Body.String(), `"hindi":true`) ||
		!strings.Contains(w.Body.String(), `"language":""`) {
		t.Fatalf("GET: %s", w.Body)
	}
	if chip := v.dictLangChip(); chip != "English" {
		t.Fatalf("chip %q", chip)
	}
	v.dictAct(platform.DictActLang)
	if got := e.cfg.Get().Voice.Dictation.Language; got != config.SpeechHindiEnglish || v.dictLangChip() != "Hindi + English" {
		t.Fatalf("after a click: %q, chip %q", got, v.dictLangChip())
	}
	v.dictAct(platform.DictActLang)
	if got := e.cfg.Get().Voice.Dictation.Language; got != config.SpeechEnglish {
		t.Fatalf("after a second click: %q", got)
	}
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"language":"hi-en"}`); w.Code != 200 ||
		e.cfg.Get().Voice.Dictation.Language != config.SpeechHindiEnglish {
		t.Fatalf("PUT hi-en: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"language":"fr"}`); w.Code != 400 {
		t.Fatalf("PUT fr: %d", w.Code)
	}
}
