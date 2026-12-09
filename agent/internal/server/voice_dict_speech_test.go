// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/config"
)

// idReader is a speech model of the catalogue that reads what the light one does, with its id after it.
type idReader struct {
	id string
	m  *idModels
}

func (h *idReader) Transcribe(s []float32) (string, error) {
	t, err := h.m.light.Transcribe(s)
	if t != "" {
		t += " via-" + h.id
	}
	return t, err
}

func (h *idReader) Close() { h.m.mu.Lock(); h.m.closed[h.id]++; h.m.mu.Unlock() }

// idModels counts the loads and frees of each model.
type idModels struct {
	mu     sync.Mutex
	light  *fakeVoiceEngine
	loads  map[string]int
	closed map[string]int
}

func (m *idModels) count(id string) (loads, closed int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loads[id], m.closed[id]
}

// withIDModels makes every model of the catalogue "installed", each loading an idReader.
func withIDModels(t *testing.T, r *dictRig) *idModels {
	m := &idModels{light: r.eng, loads: map[string]int{}, closed: map[string]int{}}
	oldLoad, oldIn := heavyLoad, heavyInstalled
	t.Cleanup(func() { heavyLoad, heavyInstalled = oldLoad, oldIn })
	heavyInstalled = func(string) bool { return true }
	heavyLoad = func(id string) (heavyReader, error) {
		m.mu.Lock()
		m.loads[id]++
		m.mu.Unlock()
		return &idReader{id: id, m: m}, nil
	}
	return m
}

func waitFreed(t *testing.T, m *idModels, id string, n int) {
	t.Helper()
	dictWait(t, id+" freed", func() bool { _, c := m.count(id); return c >= n })
}

// Each use reads with its own model: an older config reads dictations with the commands' model; Dictation's own
// reads them (and nothing else), loaded at the first press, kept between dictations and freed after dictKeep; the
// commands' reading stays theirs.
func TestDictSpeechOwn(t *testing.T) {
	r := newDictRig(t)
	m := withIDModels(t, r)
	dictKeep = 150 * time.Millisecond

	// an older config: no Dictation.Speech, the commands' model reads dictations
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Model = "whisper-turbo"; return nil })
	if c := r.e.cfg.Get().Voice; c.DictSpeech() != "whisper-turbo" || c.Dictation.Speech != "" {
		t.Fatalf("older config: %q", c.DictSpeech())
	}
	r.hold(1, 1)
	r.done()
	if got := r.text(); got != "Hello world. via-whisper-turbo " {
		t.Fatalf("typed %q", got)
	}
	waitFreed(t, m, "whisper-turbo", 1)

	// Dictation's own model, the commands on light: it reads dictations; loaded once for two, then freed
	r.e.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Dictation.Speech = config.SpeechLight, "whisper-large"
		return nil
	})
	r.mu.Lock()
	r.typed = nil
	r.mu.Unlock()
	r.hold(1, 1)
	r.done()
	r.hold(5, 1)
	r.done()
	if got := r.text(); got != "Hello world. via-whisper-large And send it on friday via-whisper-large " {
		t.Fatalf("typed %q", got)
	}
	if l, c := m.count("whisper-large"); l != 1 || c != 0 {
		t.Fatalf("whisper-large: loaded %d, freed %d", l, c)
	}
	if r.v.heavyFinal() != nil {
		t.Fatal("commands read with Dictation's model")
	}
	waitFreed(t, m, "whisper-large", 1)
	if r.v.ownLoaded("whisper-large") {
		t.Fatal("still loaded")
	}

	// the three uses, three models: each reads with its own
	r.e.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Dictation.Speech, c.Voice.Meeting.Speech = config.SpeechHeavy, "whisper-turbo", "whisper-distil"
		return nil
	})
	c := r.e.cfg.Get().Voice
	if c.Speech() != config.SpeechHeavy || c.DictSpeech() != "whisper-turbo" || c.MeetSpeech() != "whisper-distil" {
		t.Fatalf("uses: %q %q %q", c.Speech(), c.DictSpeech(), c.MeetSpeech())
	}
	if h, _ := r.v.heavyAcquire(config.SpeechHeavy); h == nil { // the listener
		t.Fatal("commands' model")
	}
	if f, ok := r.v.heavyFinal().(heavyCommand); !ok || f.eng.(*idReader).id != config.SpeechHeavy {
		t.Fatalf("commands read with %+v", r.v.heavyFinal())
	}
	r.mu.Lock()
	r.typed = nil
	r.mu.Unlock()
	r.hold(1, 1)
	r.done()
	if got := r.text(); got != "Hello world. via-whisper-turbo " {
		t.Fatalf("typed %q", got)
	}
	r.v.heavyRelease()
}

// The same model is never loaded twice: Dictation's own and a meeting's own share one; the commands' slot borrows one
// loaded for a use of its own; Dictation reads with the commands' instance when its model is theirs. Freed after the
// last user.
func TestDictSpeechShared(t *testing.T) {
	r := newDictRig(t)
	m := withIDModels(t, r)
	v := r.v
	e1, free1, why := v.speechOpen("whisper-large") // Dictation's own
	if e1 == nil || why != "" {
		t.Fatal(why)
	}
	e2, why := v.ownAcquire("whisper-large") // a meeting's own, the same model
	if e2 != e1 || why != "" {
		t.Fatal("a second instance for the meeting")
	}
	r.e.cfg.Update(func(c *config.Config) error { c.Voice.Model = "whisper-large"; return nil })
	e3, why := v.heavyAcquire("whisper-large") // the commands now use it too: borrowed
	if e3 != e1 || why != "" {
		t.Fatal("a second instance for the commands")
	}
	if l, _ := m.count("whisper-large"); l != 1 {
		t.Fatalf("loaded %d times", l)
	}
	free1()
	free1() // once only
	v.ownRelease("whisper-large")
	if _, c := m.count("whisper-large"); c != 0 {
		t.Fatal("freed while the commands read with it")
	}
	v.heavyRelease()
	if _, c := m.count("whisper-large"); c != 1 {
		t.Fatalf("freed %d times", c)
	}

	// the commands' model loaded by the listener: Dictation takes that one
	if h, _ := v.heavyAcquire("whisper-large"); h == nil {
		t.Fatal("listener")
	}
	e4, free4, _ := v.speechOpen("whisper-large")
	if l, _ := m.count("whisper-large"); l != 2 || e4 == nil || v.ownLoaded("whisper-large") {
		t.Fatalf("loaded %d times, own %v", l, v.ownLoaded("whisper-large"))
	}
	free4()
	v.heavyRelease()
	if _, c := m.count("whisper-large"); c != 2 {
		t.Fatalf("freed %d times", c)
	}
}

// Settings: the model is one on this PC (downloaded), or the commands'; Hindi is offered by the model that reads
// dictations, not the commands'; deleting that model puts it back to the commands'.
func TestDictSpeechSettings(t *testing.T) {
	r := newDictRig(t)
	withIDModels(t, r)
	e := r.e
	get := func() dictView {
		var dv dictView
		if w := e.req("GET", "/api/voice/dictation", local, testKey, ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &dv) != nil {
			t.Fatalf("GET %d %s", w.Code, w.Body)
		}
		return dv
	}
	if dv := get(); dv.Speech != "" || dv.Commands != config.SpeechLight || len(dv.SpeechCanBe) != 5 || dv.Hindi {
		t.Fatalf("view %+v", dv)
	}
	// Dictation on Whisper turbo, commands on light: Hindi offered for dictation
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"speech":"whisper-turbo","language":"hi-en"}`); w.Code != 200 {
		t.Fatalf("PUT %d %s", w.Code, w.Body)
	}
	if dv := get(); !dv.Hindi || dv.Speech != "whisper-turbo" || !e.cfg.Get().Voice.DictHindi() || e.cfg.Get().Voice.Hindi() {
		t.Fatalf("hindi for dictation only: %+v", dv)
	}
	// commands on Whisper turbo, Dictation on light: no Hindi for dictation
	e.cfg.Update(func(c *config.Config) error {
		c.Voice.Model = "whisper-turbo"
		c.Voice.Dictation.Language = ""
		return nil
	})
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"speech":"light"}`); w.Code != 200 {
		t.Fatalf("PUT light %d %s", w.Code, w.Body)
	}
	if dv := get(); dv.Hindi {
		t.Fatal("Hindi offered with the light model reading dictations")
	}
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"language":"hi-en"}`); w.Code != 400 ||
		!strings.Contains(errorOf(t, w), "to read dictations") {
		t.Fatalf("hi-en: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"speech":"huge"}`); w.Code != 400 {
		t.Fatalf("unknown: %d", w.Code)
	}
	heavyInstalled = func(id string) bool { return id != "whisper-large" }
	if w := e.req("PUT", "/api/voice/dictation", local, testKey, `{"speech":"whisper-large"}`); w.Code != 400 ||
		!strings.Contains(errorOf(t, w), "isn’t downloaded") {
		t.Fatalf("not downloaded: %d %s", w.Code, w.Body)
	}
	if dv := get(); len(dv.SpeechCanBe) != 4 {
		t.Fatalf("offered %+v", dv.SpeechCanBe)
	}
}
