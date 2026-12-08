// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The natural voice (PROTOCOL 49.7): an offline neural voice (Supertonic 3, voice.TTS) instead of Windows' own. A
// worker makes one sentence at a time and hands it to playback, so the next sentence is made while one plays and
// they follow each other without a gap. Stop cuts the sound at once and drops what's queued; a sentence being made
// then is thrown away when it's done. The playback device is opened when something is to be heard and let go once
// everything has been, so a new default device is used from the next answer on.

// Synth makes speech: voice.TTS (a fake in tests).
type Synth interface {
	SampleRate() int
	// Generate says text with voice sid at speed (1 = normal, larger is faster): mono samples, -1..1.
	Generate(text string, sid int, speed float32) ([]float32, error)
	Close()
}

// NaturalVoices are the natural voice's voices: sid 0–4 are female, 5–9 male (upstream's F1–F5, M1–M5).
var NaturalVoices = []Voice{
	{"F1", "Female 1", "en"}, {"F2", "Female 2", "en"}, {"F3", "Female 3", "en"}, {"F4", "Female 4", "en"},
	{"F5", "Female 5", "en"}, {"M1", "Male 1", "en"}, {"M2", "Male 2", "en"}, {"M3", "Male 3", "en"},
	{"M4", "Male 4", "en"}, {"M5", "Male 5", "en"},
}

// DefaultNaturalVoice is the voice for "".
const DefaultNaturalVoice = "F1"

// naturalSid is a voice id's speaker number (-1: not one of NaturalVoices).
func naturalSid(id string) int {
	if id == "" {
		id = DefaultNaturalVoice
	}
	for i, v := range NaturalVoices {
		if v.ID == id {
			return i
		}
	}
	return -1
}

// NaturalSpeed is the natural voice's speed for a rate step: each step up is 1.5^(1/5) (about 8.4 %) faster, each
// step down 0.75^(1/5) (about 5.6 %) slower, so -5 is 0.75, 0 is 1 and +5 is 1.5 (the model gets hard to follow
// past those).
func NaturalSpeed(rate int) float32 {
	r := float64(clampRate(rate))
	if r >= 0 {
		return float32(math.Pow(1.5, r/MaxRate))
	}
	return float32(math.Pow(0.75, r/MinRate))
}

// player plays 16-bit mono audio on the default playback device (waveOut on Windows; a fake in tests). Safe for
// concurrent use.
type player interface {
	// Play queues samples after what's queued and returns at once.
	Play(pcm []int16) error
	// Busy reports whether something queued is still to be heard.
	Busy() bool
	// Reset cuts the sound at once and drops everything queued.
	Reset()
	// Close lets go of the device.
	Close()
}

// openPlayer opens the default playback device for rate (a variable for tests).
var openPlayer = openDevice

// natural is the natural voice's Engine.
type natural struct {
	syn    Synth
	wake   chan struct{}
	quit   chan struct{}
	exited chan struct{}
	once   sync.Once
	active atomic.Bool // Speaking: read from the microphone's capture callback, so never behind mu

	mu        sync.Mutex
	queue     []string
	gen       uint64 // bumped by Stop: a sentence made for an older gen is dropped
	making    bool   // a sentence of makingGen is being made
	makingGen uint64
	out       player // the open device (nil: none); opened and closed by the worker only
	idle      chan struct{}
	sid       int
	speed     float32
	closed    bool
}

// NewNatural starts the natural voice on syn (loaded by the caller); Close closes syn too.
func NewNatural(syn Synth) Engine {
	e := &natural{syn: syn, wake: make(chan struct{}, 1), quit: make(chan struct{}), exited: make(chan struct{}),
		idle: make(chan struct{}), speed: 1}
	close(e.idle)
	go e.run()
	return e
}

func (e *natural) poke() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// setIdle: nothing is queued, made or heard any more (mu held).
func (e *natural) setIdle() {
	if e.active.Load() {
		e.active.Store(false)
		close(e.idle)
	}
}

// run is the worker: it makes the queued sentences one by one, hands each to the device, and lets the device go
// once everything has been heard.
func (e *natural) run() {
	defer close(e.exited)
	for {
		e.mu.Lock()
		if len(e.queue) > 0 && !e.closed {
			text := e.queue[0]
			e.queue = e.queue[1:]
			gen, sid, speed := e.gen, e.sid, e.speed
			e.making, e.makingGen = true, gen
			e.mu.Unlock()
			samples, err := e.syn.Generate(text, sid, speed)
			e.mu.Lock()
			e.making = false
			out, keep := e.out, gen == e.gen && !e.closed && err == nil && len(samples) > 0
			e.mu.Unlock()
			if keep {
				e.play(gen, out, samples)
			}
			continue
		}
		busy := e.out != nil && e.out.Busy()
		if !busy && len(e.queue) == 0 && !(e.making && e.makingGen == e.gen) {
			e.setIdle()
			if e.out != nil { // everything was heard: the device goes until the next sentence
				e.out.Close()
				e.out = nil
			}
		}
		e.mu.Unlock()
		var poll <-chan time.Time
		if busy {
			poll = time.After(pollEvery)
		}
		select {
		case <-e.quit:
			return
		case <-e.wake:
		case <-poll:
		}
	}
}

// play hands a sentence made for gen to the device (opened first if need be): only if nothing stopped it meanwhile.
func (e *natural) play(gen uint64, out player, samples []float32) {
	pcm := make([]int16, len(samples))
	for i, s := range samples {
		pcm[i] = int16(max(-1, min(1, s)) * math.MaxInt16)
	}
	if out == nil { // opening can take a moment (a Bluetooth headset): not while holding mu
		var err error
		if out, err = openPlayer(e.syn.SampleRate()); err != nil {
			return
		}
		e.mu.Lock()
		e.out = out
		e.mu.Unlock()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if gen == e.gen && !e.closed { // Stop bumps gen and resets the device under mu: nothing is played after it
		out.Play(pcm)
	}
}

func (e *natural) Say(text string) {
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

func (e *natural) Stop() {
	e.mu.Lock()
	e.gen++
	e.queue = nil
	if e.out != nil {
		e.out.Reset()
	}
	e.setIdle()
	e.mu.Unlock()
	e.poke()
}

func (e *natural) Done() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.idle
}

func (e *natural) Speaking() bool { return e.active.Load() }

func (e *natural) Voices() ([]Voice, error) { return append([]Voice(nil), NaturalVoices...), nil }

func (e *natural) SetVoice(id string) error {
	sid := naturalSid(id)
	if sid < 0 {
		return ErrUnknownVoice
	}
	e.mu.Lock()
	e.sid = sid
	e.mu.Unlock()
	return nil
}

func (e *natural) SetRate(rate int) {
	e.mu.Lock()
	e.speed = NaturalSpeed(rate)
	e.mu.Unlock()
}

func (e *natural) Close() {
	e.once.Do(func() {
		e.mu.Lock()
		e.closed, e.queue = true, nil
		e.gen++
		if e.out != nil {
			e.out.Reset()
		}
		e.setIdle()
		e.mu.Unlock()
		close(e.quit)
		<-e.exited // after a sentence being made
		if e.out != nil {
			e.out.Close()
			e.out = nil
		}
		e.syn.Close()
	})
}
