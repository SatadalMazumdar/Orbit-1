// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"orbit/internal/config"
	"orbit/internal/voice"
)

// The heavy speech model (PROTOCOL 49.1, Windows): config voice.model "heavy". It is one choice for everything voice
// reads. The small model keeps doing what must be instant (the voice detector, spotting "Orbit", the words on the
// island while someone speaks, commands in the middle of speech, "Orbit, stop" over Orbit's voice); the heavy one reads
// a finished stretch said to Orbit once more, and that reading is the command that runs or the question for Claude
// (voice.Session.Final), and it reads meetings (voice_meeting.go). It is loaded while voice is on (the listener holds
// it; about 1.1 GB) and by a meeting, one instance for both: its readings take turns (heavyGate), a command's ahead of
// a meeting's waiting stretches. A command's reading that fails or isn't done within heavyWait is dropped and the small
// model's stands. Chosen but not installed, or not loadable, everything is read by the small model and GET /api/voice
// says why.
//
//	POST   /api/voice/heavy/install (local) download it (and the runtime, if listening hasn't yet), in the background
//	DELETE /api/voice/heavy/install (local) delete it (the choice goes back to light)

// heavyReader is the loaded heavy model (a fake in tests).
type heavyReader interface {
	voice.Transcriber
	Close()
}

// The heavy model's parts that tests replace.
var (
	heavyLoad = func() (heavyReader, error) {
		e, err := voice.LoadHeavy(voice.PathsIn(voiceDir()))
		if err != nil {
			return nil, err
		}
		return e, nil
	}
	heavyInstalled = func() bool { return voice.HeavyInstalled(voiceDir()) }
	heavyInstall   = voice.InstallHeavy
	heavySupported = voice.Supported
	// heavyWait is how long a command waits for the heavy model's reading (a question longer than heavyLong waits
	// heavyPer more for each second beyond it)
	heavyWait = 1500 * time.Millisecond
)

const (
	heavyLong = 10 * voice.Rate // the longest command (voice.Session cuts a stretch there): longer is a question
	heavyPer  = 200 * time.Millisecond

	heavyMissing = "The heavy speech model isn't installed: the light one reads everything"
	heavyFailed  = "The heavy speech model couldn't be loaded: the light one reads everything"
)

var errHeavySlow = errors.New("the heavy speech model took too long")

// heavyState is the heavy model's part of voiceState.
type heavyState struct {
	load  sync.Mutex // one load or free at a time (held while it loads: a few seconds)
	mu    sync.Mutex
	eng   heavyReader // loaded (nil = not)
	users int         // the listener and a meeting
	why   string      // the last load failed: heavyFailed
	gate  heavyGate
	// installing it
	installing bool
	progress   float64
	err        string
}

// heavyAcquire loads the heavy model (once) for a user, or says why it can't (heavyMissing, heavyFailed); heavyRelease
// frees it after the last one.
func (v *voiceState) heavyAcquire() (heavyReader, string) {
	h := &v.heavy
	h.load.Lock()
	defer h.load.Unlock()
	h.mu.Lock()
	eng := h.eng
	h.mu.Unlock()
	if eng == nil {
		if !heavyInstalled() {
			return nil, heavyMissing
		}
		t0 := time.Now()
		e, err := heavyLoad()
		h.mu.Lock()
		h.why = ""
		if err != nil {
			h.why = heavyFailed
		}
		h.mu.Unlock()
		if err != nil {
			logf("voice: the heavy speech model: %v", err)
			return nil, heavyFailed
		}
		logf("voice: the heavy speech model loaded in %s", time.Since(t0).Round(100*time.Millisecond))
		eng = e
	}
	h.mu.Lock()
	h.eng = eng
	h.users++
	h.mu.Unlock()
	return eng, ""
}

func (v *voiceState) heavyRelease() {
	h := &v.heavy
	h.load.Lock()
	defer h.load.Unlock()
	h.mu.Lock()
	h.users--
	eng := h.eng
	last := h.users <= 0
	if last {
		h.users, h.eng = 0, nil
	}
	h.mu.Unlock()
	if last && eng != nil {
		eng.Close() // waits for a reading still going on
	}
}

// heavyFinal is the listener's voice.Session.Final: the heavy model while it's chosen and loaded, else nil.
func (v *voiceState) heavyFinal() voice.Transcriber {
	if !v.s.cfg.Get().Voice.Heavy() {
		return nil
	}
	v.heavy.mu.Lock()
	eng := v.heavy.eng
	v.heavy.mu.Unlock()
	if eng == nil {
		return nil
	}
	return heavyCommand{v: v, eng: eng}
}

// heavyRead reads samples with eng when it's its turn (urgent: ahead of the others waiting). ctx ends the wait; a
// reading that started runs to its end.
func (v *voiceState) heavyRead(ctx context.Context, eng heavyReader, samples []float32, urgent bool) (string, error) {
	if err := v.heavy.gate.enter(ctx, urgent); err != nil {
		return "", err
	}
	defer v.heavy.gate.leave()
	return eng.Transcribe(samples)
}

// heavyCommand reads a stretch said to Orbit with the heavy model, ahead of a meeting's waiting stretches; when that
// takes longer than heavyWait (more for a long question) it gives up with errHeavySlow and the small model's reading
// stands. The listener waits for it meanwhile (the audio queues and is caught up on after).
type heavyCommand struct {
	v   *voiceState
	eng heavyReader
}

func (c heavyCommand) Transcribe(samples []float32) (string, error) {
	wait := heavyWait + time.Duration(max(0, len(samples)-heavyLong))*heavyPer/voice.Rate
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	samples = slices.Clone(samples) // the session's buffer moves on if this is given up on
	type reading struct {
		text string
		err  error
	}
	done := make(chan reading, 1)
	go func() {
		t, err := c.v.heavyRead(ctx, c.eng, samples, true)
		done <- reading{t, err}
	}()
	select {
	case r := <-done:
		return r.text, r.err
	case <-ctx.Done():
		logf("voice: the heavy speech model took more than %s: the light one's reading was used", wait.Round(100*time.Millisecond))
		return "", errHeavySlow
	}
}

// heavyGate lets one heavy reading run at a time; urgent ones go ahead of the others waiting.
type heavyGate struct {
	mu     sync.Mutex
	busy   bool
	urgent int           // urgent readings waiting
	free   chan struct{} // closed (and replaced) when the gate frees or an urgent one gives up
}

func (g *heavyGate) enter(ctx context.Context, urgent bool) error {
	g.mu.Lock()
	if urgent {
		g.urgent++
	}
	for g.busy || !urgent && g.urgent > 0 {
		if g.free == nil {
			g.free = make(chan struct{})
		}
		free := g.free
		g.mu.Unlock()
		select {
		case <-free:
			g.mu.Lock()
		case <-ctx.Done():
			g.mu.Lock()
			if urgent {
				g.urgent--
				g.wake() // the others may go now
			}
			g.mu.Unlock()
			return ctx.Err()
		}
	}
	g.busy = true
	if urgent {
		g.urgent--
	}
	g.mu.Unlock()
	return nil
}

func (g *heavyGate) leave() {
	g.mu.Lock()
	g.busy = false
	g.wake()
	g.mu.Unlock()
}

// wake lets the waiting ones look again (g.mu held).
func (g *heavyGate) wake() {
	if g.free != nil {
		close(g.free)
		g.free = nil
	}
}

// ---- API (local) ---------------------------------------------------------------------------------------------------

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("POST /api/voice/heavy/install", s.localOnly(s.installHeavy))
		s.mux.Handle("DELETE /api/voice/heavy/install", s.localOnly(s.uninstallHeavy))
	})
}

// heavyView is the heavy model for Settings (GET /api/voice's heavy).
type heavyView struct {
	Installed  bool    `json:"installed"`
	Installing bool    `json:"installing"`
	Progress   float64 `json:"progress,omitempty"` // 0..1 while installing
	Error      string  `json:"error,omitempty"`    // the download failed
	Download   int64   `json:"downloadBytes"`      // what installing fetches (the runtime too, if it's missing)
	Loaded     bool    `json:"loaded"`             // in memory now
	Note       string  `json:"note,omitempty"`     // it's chosen, but the light one reads everything: why
}

func (v *voiceState) heavyView() heavyView {
	c := v.s.cfg.Get().Voice
	h := &v.heavy
	h.mu.Lock()
	hv := heavyView{Installing: h.installing, Progress: h.progress, Error: h.err, Loaded: h.eng != nil}
	why := h.why
	h.mu.Unlock()
	if !hv.Installing {
		hv.Installed = heavyInstalled()
	}
	hv.Download = voice.HeavyDownloadSize(voiceDir())
	switch {
	case !c.Heavy() || hv.Installing:
	case !hv.Installed:
		hv.Note = heavyMissing
	case c.Enabled && !hv.Loaded && why != "":
		hv.Note = why
	}
	return hv
}

// installHeavy downloads the heavy speech model (and the runtime, if listening hasn't yet), in the background; once
// it's there and chosen, the listener loads it.
func (s *Server) installHeavy(w http.ResponseWriter, r *http.Request) {
	if !heavySupported() {
		writeErr(w, http.StatusBadRequest, "the heavy speech model needs Windows")
		return
	}
	v := s.voice()
	h := &v.heavy
	h.mu.Lock()
	if h.installing {
		h.mu.Unlock()
		writeJSON(w, http.StatusAccepted, s.voiceView())
		return
	}
	h.installing, h.progress, h.err = true, 0, ""
	h.mu.Unlock()
	go func() {
		client := &http.Client{Timeout: 30 * time.Minute}
		err := heavyInstall(context.Background(), voiceDir(), client, func(done, total int64) {
			h.mu.Lock()
			h.progress = min(float64(done)/float64(max(total, 1)), 1)
			h.mu.Unlock()
		})
		h.mu.Lock()
		h.installing, h.progress = false, 0
		if err != nil {
			h.err = "Couldn't download the heavy speech model: " + err.Error()
		}
		h.mu.Unlock()
		if err != nil {
			logf("voice: heavy speech model install: %v", err)
			return
		}
		logf("voice: heavy speech model installed")
		voicePoke(v.changed) // the listener loads it when it's chosen
	}()
	writeJSON(w, http.StatusAccepted, s.voiceView())
}

// uninstallHeavy deletes the heavy speech model; the choice goes back to light, so the listener lets go of it.
func (s *Server) uninstallHeavy(w http.ResponseWriter, r *http.Request) {
	v := s.voice()
	v.heavy.mu.Lock()
	busy := v.heavy.installing
	v.heavy.mu.Unlock()
	switch run := v.meetNow(); {
	case busy:
		writeErr(w, http.StatusConflict, "the heavy speech model is still downloading")
		return
	case run != nil && run.heavy != nil:
		writeErr(w, http.StatusConflict, "stop the meeting first: it is read with the heavy model")
		return
	}
	if _, err := s.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Meeting.Model = "", ""
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	voicePoke(v.changed)
	for i := 0; i < 50; i++ { // the listener lets go of the model when it restarts without it
		v.heavy.mu.Lock()
		loaded := v.heavy.eng != nil
		v.heavy.mu.Unlock()
		if !loaded {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := voice.RemoveHeavy(voiceDir()); err != nil {
		writeErr(w, http.StatusInternalServerError, "couldn't delete the heavy speech model: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.voiceView())
}
