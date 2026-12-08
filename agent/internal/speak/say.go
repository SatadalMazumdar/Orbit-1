// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"context"
	"math"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
)

// The Mac's own voices (say_darwin.go): macOS's `say` command reads what is queued, its text on standard input
// (never as an argument), with the chosen voice (-v) and speed (-r, words a minute). What is queued while it speaks is
// read in one go next, so sentences follow each other without a new start each. Stop ends the command at once.
// The engine's logic is here so it is tested everywhere; the command itself runs only on a Mac.

// sayRun speaks text with voice ("" = the system's) at wpm (0 = the voice's own speed) and returns once it has been
// said or ctx ended.
type sayRun func(ctx context.Context, voice string, wpm int, text string) error

// sayEngine is the Mac's Engine.
type sayEngine struct {
	run    sayRun
	list   func() ([]Voice, error)
	wake   chan struct{}
	quit   chan struct{}
	exited chan struct{}
	once   sync.Once
	active atomic.Bool // Speaking: read from the microphone's capture callback, so never behind mu

	mu     sync.Mutex
	queue  []string
	stop   context.CancelFunc // ends what is being said (nil: nothing)
	idle   chan struct{}
	voice  string
	rate   int
	closed bool
}

func newSay(run sayRun, list func() ([]Voice, error)) *sayEngine {
	e := &sayEngine{run: run, list: list, wake: make(chan struct{}, 1), quit: make(chan struct{}),
		exited: make(chan struct{}), idle: make(chan struct{})}
	close(e.idle)
	go e.work()
	return e
}

func (e *sayEngine) poke() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// setIdle: nothing is queued or said any more (mu held).
func (e *sayEngine) setIdle() {
	if e.active.Load() {
		e.active.Store(false)
		close(e.idle)
	}
}

// work says what is queued, everything queued so far in one go.
func (e *sayEngine) work() {
	defer close(e.exited)
	for {
		e.mu.Lock()
		if len(e.queue) > 0 && !e.closed {
			text := strings.Join(e.queue, " ")
			e.queue = nil
			ctx, cancel := context.WithCancel(context.Background())
			e.stop = cancel
			voice, wpm := e.voice, sayWPM(e.rate)
			e.mu.Unlock()
			e.run(ctx, voice, wpm, text)
			cancel()
			e.mu.Lock()
			e.stop = nil
			e.mu.Unlock()
			continue
		}
		e.setIdle()
		e.mu.Unlock()
		select {
		case <-e.quit:
			return
		case <-e.wake:
		}
	}
}

func (e *sayEngine) Say(text string) {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > maxSentence {
		text = string(r[:maxSentence])
	}
	if text == "" {
		return
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	if !e.active.Load() {
		e.idle = make(chan struct{})
		e.active.Store(true)
	}
	e.queue = append(e.queue, text)
	e.mu.Unlock()
	e.poke()
}

// cut drops what is queued and ends what is being said (mu held).
func (e *sayEngine) cut() {
	e.queue = nil
	if e.stop != nil {
		e.stop()
	}
	e.setIdle()
}

func (e *sayEngine) Stop() {
	e.mu.Lock()
	e.cut()
	e.mu.Unlock()
	e.poke()
}

func (e *sayEngine) Done() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.idle
}

func (e *sayEngine) Speaking() bool { return e.active.Load() }

func (e *sayEngine) Voices() ([]Voice, error) { return e.list() }

func (e *sayEngine) SetVoice(id string) error {
	if id != "" {
		list, err := e.list()
		if err != nil {
			return err
		}
		if !hasVoice(list, id) {
			return ErrUnknownVoice
		}
	}
	e.mu.Lock()
	e.voice = id
	e.mu.Unlock()
	return nil
}

func hasVoice(list []Voice, id string) bool {
	for _, v := range list {
		if v.ID == id {
			return true
		}
	}
	return false
}

func (e *sayEngine) SetRate(rate int) {
	e.mu.Lock()
	e.rate = clampRate(rate)
	e.mu.Unlock()
}

func (e *sayEngine) Close() {
	e.once.Do(func() {
		e.mu.Lock()
		e.closed = true
		e.cut()
		e.mu.Unlock()
		close(e.quit)
		<-e.exited
	})
}

// sayNormal is about how many words a minute macOS's voices say at their own speed.
const sayNormal = 185

// sayWPM is `say -r` for a rate (MinRate..MaxRate): 0 is the voice's own speed (no -r), +5 about 1.7 times as fast
// and -5 about 0.6 times, as Windows' steps.
func sayWPM(rate int) int {
	r := float64(clampRate(rate))
	switch {
	case r > 0:
		return int(math.Round(sayNormal * math.Pow(1.7, r/MaxRate)))
	case r < 0:
		return int(math.Round(sayNormal * math.Pow(0.6, r/MinRate)))
	}
	return 0
}

// sayLang is a voice's language as `say -v ?` gives it ("en_US", "zh_CN", "en-scotland").
var sayLang = regexp.MustCompile(`^[a-z]{2,3}([_-][A-Za-z0-9]+)*$`)

// parseVoices reads `say -v ?`: one voice a line, "Name   lang   # sample sentence", the name possibly with spaces
// and brackets ("Eddy (English (US))"). The voice's id is its name (what -v takes).
func parseVoices(out string) []Voice {
	list := []Voice{}
	for _, line := range strings.Split(out, "\n") {
		head, _, ok := strings.Cut(line, "#")
		if !ok {
			continue
		}
		f := strings.Fields(head)
		if len(f) < 2 || !sayLang.MatchString(f[len(f)-1]) {
			continue
		}
		lang := f[len(f)-1]
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(head), lang))
		if name == "" || strings.HasPrefix(name, "-") || hasVoice(list, name) {
			continue
		}
		list = append(list, Voice{ID: name, Name: name, Lang: strings.ReplaceAll(lang, "_", "-")})
	}
	return list
}
