// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"orbit/internal/config"
	"orbit/internal/speak"
	"orbit/internal/voice"
)

// Reading Claude's answers aloud (PROTOCOL 49.7, Windows and macOS): each finished sentence of an answer is queued on a
// speech engine (speak) as it arrives, so the first is heard while the rest still streams. The engine is the system's
// own (SAPI on Windows, `say` on a Mac; config.SpeakWindows, "the Windows voice" below) or, when chosen and installed,
// the natural voice (an offline neural voice, a download of its own); the natural voice is loaded when "ask Claude" is
// heard and freed when the conversation ends, and if it can't be loaded the Windows voice reads instead. Only the first talkMax characters are read; the rest stays on the card. The voice
// stops at once when the answer is cancelled, when asking Claude, voice or reading aloud is turned off, when Orbit
// pauses (PROTOCOL 48) and when it stops. The microphone hears the speakers, so while the voice speaks the listener
// only takes speech that starts with "Orbit" (voice.Session.Playing) or has "Orbit, stop" in it, and the follow-up
// window opens when it's done.
//
//	POST   /api/voice/claude/say            (local) reads a short test sentence with the chosen engine, voice and speed
//	POST   /api/voice/natural/install       (local) download the natural voice (progress in GET's claude.natural)
//	DELETE /api/voice/natural/install       (local) delete it (the Windows voice reads from then on)

const (
	talkMax  = 600                          // characters of an answer read aloud
	talkWait = 2 * time.Minute              // the card waits at most this long for the voice to finish
	talkRest = "The rest is on the screen." // said when an answer is longer than talkMax
	talkTest = "Hi, this is how Claude's answers will sound."
)

// The speech engines and the Windows voices (fakes in tests).
var (
	speakNew     = speak.New
	speakVoices  = speak.ListVoices
	speakNatural = func() (speak.Engine, error) {
		t, err := voice.LoadTTS(voice.PathsIn(voiceDir()))
		if err != nil {
			return nil, err
		}
		return speak.NewNatural(t), nil
	}
	naturalInstalled = func() bool { return voice.NaturalInstalled(voiceDir()) }
	naturalSupported = voice.Supported
)

var errTalkFailed = errors.New("the speech engine didn't start a moment ago")

// talkState is reading aloud's part of voiceState.
type talkState struct {
	mu       sync.Mutex
	eng      speak.Engine // nil: not started (or closed)
	kind     string       // eng is config.SpeakWindows or config.SpeakNatural
	cur      atomic.Pointer[speak.Engine]
	failAt   time.Time // starting it failed then: not tried again for a while
	natFail  bool      // the natural voice couldn't be loaded: the Windows voice reads until eng is closed
	natWhy   string    // … why (logged once)
	voice    string    // the voice and speed set on eng
	rate     int
	run      int  // the answer being read (claudeRun.id; 0 = none)
	chars    int  // characters of it queued
	full     bool // talkMax reached: the rest isn't read
	voices   []speak.Voice
	voicesAt time.Time
	// installing the natural voice
	natInstalling bool
	natProgress   float64
	natErr        string
}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("POST /api/voice/claude/say", s.localOnly(s.voiceSay))
		s.mux.Handle("POST /api/voice/natural/install", s.localOnly(s.installNatural))
		s.mux.Handle("DELETE /api/voice/natural/install", s.localOnly(s.uninstallNatural))
	})
}

// talkOn: answers are read aloud now.
func (v *voiceState) talkOn() bool {
	c := v.s.cfg.Get().Voice
	return c.Enabled && c.Claude.Enabled && c.Claude.SpeakOn() && !v.s.paused()
}

// talkEngine is the engine, started if need be, with the voice and speed of the settings: the natural voice when
// it's chosen and loads, else the Windows voice. force: try now even if starting just failed.
func (v *voiceState) talkEngine(force bool) (speak.Engine, error) {
	cl := v.s.cfg.Get().Voice.Claude
	want := config.SpeakWindows
	if cl.Natural() {
		want = config.SpeakNatural
	}
	t := &v.talk
	t.mu.Lock()
	defer t.mu.Unlock()
	if force && want == config.SpeakNatural && t.kind != want {
		t.natFail = false // the Test button: try the natural voice again
	}
	if t.eng != nil && t.kind != want && (want == config.SpeakWindows || !t.natFail) { // the engine was switched
		go t.eng.Close() // the natural voice finishes a sentence being made first: not under t.mu
		t.eng = nil
		t.cur.Store(nil)
	}
	if t.eng == nil && want == config.SpeakNatural && !t.natFail {
		var e speak.Engine
		err := errors.New("it isn't installed")
		if naturalInstalled() {
			e, err = speakNatural()
		}
		if err != nil {
			t.natFail = true
			if why := err.Error(); why != t.natWhy {
				t.natWhy = why
				logf("voice: the natural voice can't read answers (%s): the system's voice reads them", why)
			}
		} else {
			t.eng, t.kind, t.voice, t.rate, t.natWhy = e, config.SpeakNatural, "", 0, ""
			t.cur.Store(&e)
		}
	}
	if t.eng == nil {
		if !force && time.Since(t.failAt) < time.Minute {
			return nil, errTalkFailed
		}
		e, err := speakNew()
		if err != nil {
			t.failAt = time.Now()
			logf("voice: can't read answers aloud: %v", err)
			return nil, err
		}
		t.eng, t.kind, t.voice, t.rate = e, config.SpeakWindows, "", 0
		t.cur.Store(&e)
	}
	id := cl.SpeakVoice
	if t.kind == config.SpeakNatural {
		id = cl.NaturalVoice
	}
	if id != t.voice {
		if err := t.eng.SetVoice(id); err != nil { // uninstalled since: the default voice reads
			logf("voice: the chosen voice for answers: %v", err)
			t.eng.SetVoice("")
		}
		t.voice = id
	}
	if cl.SpeakRate != t.rate {
		t.eng.SetRate(cl.SpeakRate)
		t.rate = cl.SpeakRate
	}
	return t.eng, nil
}

// talkWarm starts the engine while the question is still being said (it takes a moment).
func (v *voiceState) talkWarm() {
	if v.talkOn() {
		v.talkEngine(false)
	}
}

// talkSay reads one sentence of r's answer aloud (from the answer's goroutine: queues it, never waits for it).
func (v *voiceState) talkSay(r *claudeRun, sentence string) {
	text := talkText(sentence)
	if text == "" || !v.talkOn() {
		return
	}
	e, err := v.talkEngine(false)
	if err != nil {
		return
	}
	hindi := voice.Devanagari(text) // Hindi: only a Hindi voice reads it (voice_hindi.go)
	var hv speak.Voice
	hok := false
	if hindi {
		hv, hok = talkHindi(v.talkVoices(false), v.s.cfg.Get().Voice.Claude.SpeakVoice)
	}
	t := &v.talk
	t.mu.Lock()
	defer t.mu.Unlock()
	if !v.current(r) { // stopped meanwhile (talkStop runs under t.mu too, so nothing is said after it)
		return
	}
	if t.run != r.id {
		t.run, t.chars, t.full = r.id, 0, false
	}
	if t.full {
		return
	}
	if hindi && !v.talkHindiSet(e, hv, hok) { // no voice reads it: this answer is shown, not read, from here on
		t.full = true
		return
	}
	n := len([]rune(text))
	switch {
	case t.chars+n <= talkMax:
		e.Say(text)
	case t.chars == 0: // one very long sentence: up to a word near the limit
		e.Say(talkCut(text, talkMax))
		e.Say(talkRest)
		t.full = true
	default:
		e.Say(talkRest)
		t.full = true
	}
	t.chars += n
}

// talkStop cuts what is being said and drops the rest.
func (v *voiceState) talkStop() {
	t := &v.talk
	t.mu.Lock()
	defer t.mu.Unlock()
	t.run = 0
	if t.eng != nil {
		t.eng.Stop()
	}
}

// talkClose stops and frees the engine (reading aloud, asking Claude or voice turned off; the engine switched; the
// conversation ended; Orbit stopping). The natural voice is tried again the next time.
func (v *voiceState) talkClose() {
	t := &v.talk
	t.mu.Lock()
	e := t.eng
	t.eng, t.kind, t.run, t.natFail = nil, "", 0, false
	t.cur.Store(nil)
	t.mu.Unlock()
	if e != nil {
		e.Close()
	}
}

// talkPlaying reports whether the voice speaks now. Called from the microphone's capture callback: no waiting.
func (v *voiceState) talkPlaying() bool {
	if e := v.talk.cur.Load(); e != nil {
		return (*e).Speaking()
	}
	return false
}

// talkLeft is closed once what was queued of r's answer has been said; nil: nothing of it is being read.
func (v *voiceState) talkLeft(r *claudeRun) <-chan struct{} {
	t := &v.talk
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.eng == nil || t.run != r.id || !t.eng.Speaking() {
		return nil
	}
	return t.eng.Done()
}

// talkVoices lists the installed voices (looked up at most once a minute).
func (v *voiceState) talkVoices(fresh bool) []speak.Voice {
	t := &v.talk
	t.mu.Lock()
	list, at := t.voices, t.voicesAt
	t.mu.Unlock()
	if !fresh && !at.IsZero() && time.Since(at) < time.Minute {
		return list
	}
	list, err := speakVoices()
	if err != nil || list == nil {
		list = []speak.Voice{}
	}
	t.mu.Lock()
	t.voices, t.voicesAt = list, time.Now()
	t.mu.Unlock()
	return list
}

// voiceSay reads a test sentence with the chosen engine, voice and speed (Settings' Test button).
func (s *Server) voiceSay(w http.ResponseWriter, r *http.Request) {
	v := s.voice()
	v.talkStop()
	e, err := v.talkEngine(true)
	switch {
	case errors.Is(err, speak.ErrUnsupported):
		writeErr(w, http.StatusBadRequest, "reading answers aloud needs Windows or a Mac")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "couldn't start the system's speech engine: "+err.Error())
		return
	}
	if s.cfg.Get().Voice.Claude.Natural() {
		v.talk.mu.Lock()
		kind, why := v.talk.kind, v.talk.natWhy
		v.talk.mu.Unlock()
		if kind != config.SpeakNatural {
			writeErr(w, http.StatusInternalServerError, "couldn't start the natural voice: "+why)
			return
		}
	}
	e.Say(talkTest)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// naturalView is the natural voice's state for Settings (GET /api/voice's claude.natural).
type naturalView struct {
	Installed  bool          `json:"installed"`
	Installing bool          `json:"installing"`
	Progress   float64       `json:"progress,omitempty"` // 0..1 while installing
	Error      string        `json:"error,omitempty"`
	Download   int64         `json:"downloadBytes"` // what installing fetches (the runtime too, if it's missing)
	Voices     []speak.Voice `json:"voices"`
}

func (v *voiceState) naturalView() naturalView {
	t := &v.talk
	t.mu.Lock()
	nv := naturalView{Installing: t.natInstalling, Progress: t.natProgress, Error: t.natErr, Voices: speak.NaturalVoices}
	t.mu.Unlock()
	if !nv.Installing {
		nv.Installed = naturalInstalled()
	}
	nv.Download = voice.NaturalDownloadSize(voiceDir())
	return nv
}

// installNatural downloads the natural voice (and the runtime, if listening hasn't yet), in the background.
func (s *Server) installNatural(w http.ResponseWriter, r *http.Request) {
	if !naturalSupported() {
		writeErr(w, http.StatusBadRequest, "the natural voice needs Windows, a Mac or Linux")
		return
	}
	t := &s.voice().talk
	t.mu.Lock()
	if t.natInstalling {
		t.mu.Unlock()
		writeJSON(w, http.StatusAccepted, s.voiceView())
		return
	}
	t.natInstalling, t.natProgress, t.natErr = true, 0, ""
	t.mu.Unlock()
	go func() {
		client := &http.Client{Timeout: 15 * time.Minute}
		err := voiceNaturalInstall(context.Background(), voiceDir(), client, func(done, total int64) {
			t.mu.Lock()
			t.natProgress = min(float64(done)/float64(max(total, 1)), 1)
			t.mu.Unlock()
		})
		t.mu.Lock()
		t.natInstalling, t.natProgress = false, 0
		if err != nil {
			t.natErr = "Couldn't download the natural voice: " + err.Error()
		}
		t.mu.Unlock()
		if err != nil {
			logf("voice: natural voice install: %v", err)
			return
		}
		logf("voice: natural voice installed")
	}()
	writeJSON(w, http.StatusAccepted, s.voiceView())
}

// voiceNaturalInstall is voice.InstallNatural (a variable for tests).
var voiceNaturalInstall = voice.InstallNatural

// uninstallNatural deletes the natural voice; if it was chosen, the Windows voice reads from now on.
func (s *Server) uninstallNatural(w http.ResponseWriter, r *http.Request) {
	v := s.voice()
	v.talk.mu.Lock()
	busy := v.talk.natInstalling
	v.talk.mu.Unlock()
	if busy {
		writeErr(w, http.StatusConflict, "the natural voice is still downloading")
		return
	}
	if _, err := s.cfg.Update(func(c *config.Config) error {
		if c.Voice.Claude.Natural() {
			c.Voice.Claude.SpeakEngine = config.SpeakWindows
		}
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	v.talkClose() // the model's files are let go before they're deleted
	if err := voice.RemoveNatural(voiceDir()); err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't delete the natural voice: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.voiceView())
}

// knownVoice reports whether id is one of this PC's voices ("" = the default: always).
func (v *voiceState) knownVoice(id string) bool {
	return id == "" || slices.ContainsFunc(v.talkVoices(true), func(x speak.Voice) bool { return x.ID == id })
}

// naturalVoice reports whether id is one of the natural voice's voices ("" = the default: always).
func naturalVoice(id string) bool {
	return id == "" || slices.ContainsFunc(speak.NaturalVoices, func(x speak.Voice) bool { return x.ID == id })
}

var (
	talkLinks = regexp.MustCompile(`\[([^\]]*)\]\([^)\s]*\)`)
	talkURLs  = regexp.MustCompile(`(?i)\b(?:https?://|www\.)[^\s<>"]+`)
	talkMarks = regexp.MustCompile("[*_~|`]+")
)

// talkText is a sentence as it's read: a Markdown link as its text, a bare address as "a link" (never read out
// letter by letter), no Markdown marks left, versions and money spelled out (speak.Spoken). It goes to the engine as
// plain text, never as markup.
func talkText(s string) string {
	s = talkLinks.ReplaceAllString(s, "$1")
	s = talkURLs.ReplaceAllString(s, "a link")
	s = talkMarks.ReplaceAllString(s, " ")
	return speak.Spoken(strings.TrimSpace(mdSpaces.ReplaceAllString(s, " ")))
}

// talkCut is the start of s up to n runes, ended at a word.
func talkCut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	cut := string(r[:n])
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:") + "."
}
