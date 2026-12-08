// SPDX-License-Identifier: GPL-3.0-or-later

// Package speak reads text aloud on this PC's default playback device (PROTOCOL 49.7: Claude's answers). On
// Windows it is Windows' own speech engine (SAPI 5), on a Mac macOS's own voices (`say`, say.go), or on either the
// natural voice (an offline neural voice, natural.go); elsewhere there is none.
package speak

import (
	"errors"
	"time"
)

// Rates: how much faster (or slower) than normal an engine speaks, in steps. 0 is the voice's normal speed; on
// Windows each step is SAPI's own (+5 is about 1.7 times as fast, -5 about 0.6 times), and a Mac's match them.
const (
	MinRate = -5
	MaxRate = 5
)

const maxSentence = 4000 // longer text is cut (an answer is cut long before this)

// pollEvery is how often an engine looks whether what it plays is done, while it plays.
var pollEvery = 30 * time.Millisecond

// ErrUnsupported: no speech engine on this system.
var ErrUnsupported = errors.New("reading aloud needs Windows or a Mac")

// ErrUnknownVoice: SetVoice with an id that isn't one of Voices.
var ErrUnknownVoice = errors.New("that voice isn't installed")

// Voice is an installed voice.
type Voice struct {
	ID   string `json:"id"`   // the engine's own id (on Windows its registry token, on a Mac its name)
	Name string `json:"name"` // "Microsoft Zira Desktop"
	Lang string `json:"lang"` // "en-US" ("" when the voice doesn't say)
}

// Engine is a running speech engine. Text is spoken as plain text, never as markup, in the order it was queued.
// Every method is safe for concurrent use and only Voices, SetVoice and Close wait for the engine.
type Engine interface {
	// Say queues text and returns at once.
	Say(text string)
	// Stop drops everything queued and cuts what is being said.
	Stop()
	// Done is closed while nothing is queued or being said (a later Say makes a new one).
	Done() <-chan struct{}
	// Speaking reports whether something is queued or being said.
	Speaking() bool
	// Voices lists the installed voices.
	Voices() ([]Voice, error)
	// SetVoice picks the voice for what is queued from now on ("" = the system's default voice).
	SetVoice(id string) error
	// SetRate sets the speed for what is queued from now on (MinRate..MaxRate, clamped).
	SetRate(rate int)
	// Close stops and frees the engine.
	Close()
}

// New starts the engine (Windows: SAPI's voice object on a thread of its own; a Mac: `say`).
func New() (Engine, error) { return newEngine() }

// ListVoices lists the installed voices without keeping an engine running.
func ListVoices() ([]Voice, error) { return listVoices() }

// Supported reports whether this system has a speech engine.
func Supported() bool { return supported }

func clampRate(r int) int { return min(max(r, MinRate), MaxRate) }
