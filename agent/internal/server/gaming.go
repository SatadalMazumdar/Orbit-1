// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"runtime/debug"
	"sync"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// What gaming mode turns off besides the agents (docs/NOTES.md 6, PROTOCOL 18.1), so that Orbit takes as little memory
// and processor as it can while a game runs:
//
//   - Meetings: the call detector offers and starts none, the meeting shortcuts, the quick launcher's hotkey, a voice
//     command and the API start none (errGaming), and the island says once why. A meeting that is on when gaming
//     mode comes on by hand stops the normal way (a recording is saved and its notes are written); one that is on when
//     a full-screen game turns it on is left alone, since a game starting must never throw away a recording the user
//     wanted, and runs until it ends as usual.
//   - Voice: the listener stops, so the speech models (light and heavy) and the voice detector are unloaded and the
//     microphone is let go; the natural voice and Ask Claude's Claude Code process end. A meeting left alone keeps
//     them until it ends. When gaming mode ends the listener starts again by itself, as config "voice" says (nothing
//     is written to config, so a restart or a crash comes back in the right state).
//   - Hidden web views (the tray flyout, the quick launcher; Windows) are freed at once instead of after their idle
//     time, and the phones' photo thumbnails kept for the dashboard are dropped. Each loads again on demand.
//   - Then the memory freed goes back to the system: debug.FreeOSMemory, and on Windows the working set is trimmed
//     (only Orbit's own process; nothing is done to the game or any other program).
//
// gameStep notices the changes: on every config change and every gameTick (a hand-set time running out, a game
// starting or closing). Phone calls, messages, priority calls, the phones' actions and screen control are untouched.

// gameTick is how often a full-screen game and the end of a hand-set time are looked for (a variable for tests).
var gameTick = 10 * time.Second

// gameMeetText is what the island says when gaming mode refuses or doesn't offer a meeting; gameMeetEnded when it
// stopped one.
const (
	gameMeetText  = "Gaming mode: meetings are off"
	gameMeetEnded = "Gaming mode: meeting ended"
)

// errGaming: a meeting can't start in gaming mode.
var errGaming = errors.New(gameMeetText)

// The parts tests replace.
var (
	gameFreeViews = platform.FreeHiddenWebViews
	gameTrim      = platform.TrimMemory
)

// gameState is what gameStep last saw.
type gameState struct {
	mu   sync.Mutex
	on   bool // gaming mode was on
	hand bool // … switched on by hand
	said bool // the island said that meetings are off, this time gaming mode is on
}

var gameOf sync.Map // *Server → *gameState

func (s *Server) game() *gameState {
	g, _ := gameOf.LoadOrStore(s, &gameState{})
	return g.(*gameState)
}

// gameOn: gaming mode is on right now (by hand, or a full-screen game while the auto switch is on).
func (s *Server) gameOn() bool { return s.gamingNow(s.cfg.Get().Agents, s.opt.Now()) }

// watchGaming runs gameStep until ctx ends (Server.Start, not in demo).
func (s *Server) watchGaming(ctx context.Context) {
	poke := make(chan struct{}, 1)
	s.cfg.Watch(func(_, _ config.Config) { voicePoke(poke) })
	t := time.NewTicker(gameTick)
	defer t.Stop()
	for {
		s.gameStep()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-poke:
		}
	}
}

// gameStep compares gaming mode now with what it was, and turns things off or lets them come back.
func (s *Server) gameStep() {
	now := s.opt.Now()
	p := s.cfg.Get().Agents
	hand := p.Gaming.On(now)
	on := s.gamingNow(p, now)
	g := s.game()
	g.mu.Lock()
	wasOn, wasHand := g.on, g.hand
	g.on, g.hand = on, hand
	if !on {
		g.said = false
	}
	g.mu.Unlock()
	if on == wasOn && hand == wasHand {
		return
	}
	v := s.voice()
	if hand && !wasHand && v.meetStop("") { // on by hand: the meeting ends the normal way (saved, notes written)
		logf("gaming mode: the meeting was stopped")
		s.gameSay(gameMeetEnded, true)
	}
	if on == wasOn {
		return
	}
	voicePoke(v.changed) // the listener goes, or comes back (voiceState.manage)
	if on {
		v.dictCancel() // a dictation being spoken ends; those spoken before it go to the Copy card (voice_dictate.go)
	}
	if !on {
		logf("gaming mode off: voice and meetings are back")
		return
	}
	v.meet.mu.Lock() // a call offered now isn't any more
	asked := v.meet.call.ask != nil
	v.meet.call.ask = nil
	v.meet.mu.Unlock()
	if asked {
		s.HideCard(callCardID)
	}
	if !v.meetOn() { // a meeting left alone keeps Claude and the voice until it ends (manage frees them then)
		v.claudeShutdown()
	}
	s.photos().thumbs.dropAll()
	gameFreeViews()
	s.memFree()
	logf("gaming mode on: meetings and voice are off")
}

// gameSay shows text on the island; once each time gaming mode is on unless always.
func (s *Server) gameSay(text string, always bool) {
	g := s.game()
	g.mu.Lock()
	said := g.said
	g.said = true
	g.mu.Unlock()
	if !said || always {
		s.voice().meetCard(text, "")
	}
}

// gameRest: voice rests for gaming mode (no meeting is on: one left alone keeps it until it ends).
func (v *voiceState) gameRest() bool { return v.s.gameOn() && !v.meetOn() }

// gameFree ends what voice keeps besides the listener (Claude Code, the natural voice) and gives the memory back,
// once the listener stopped for gaming mode.
func (v *voiceState) gameFree() {
	v.claudeShutdown()
	v.s.memFree()
}

// memFree gives memory Orbit freed back to the system: the Go heap's, then (Windows) the working set.
func (s *Server) memFree() {
	debug.FreeOSMemory()
	gameTrim()
}

// dropAll forgets every thumbnail (they are fetched again from the phone on demand).
func (c *thumbCache) dropAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m, c.ll, c.bytes = nil, nil, 0
}
