// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"context"
	"os"
	"sync"
	"time"
)

// Reading after a meeting side by side (PROTOCOL 49.9). Passes (voice_catchup.go) run beside each other, each from
// the moment it starts, with its own progress and its own Stop: one never waits for, stops or delays another. Their
// readings share the processor: at most catchSlots at once across them all, config voice.meeting.readers, or (0, the
// default) catchSlotsAuto. A model that can (a Whisper: voice.Engine.SideBySide, one loaded copy shared by every
// reading) reads that many of a meeting's stretches at once; the others one at a time.
//
// Live work always comes first (heavyGate.enterBack): a background reading starts only when no meeting is on,
// Dictation isn't busy, and no command, Dictation or meeting reading runs or waits for the processor; none of those
// ever waits for one that hasn't started, and on Windows each runs at below-normal priority (catchLow), so the owner's
// own work gets the processor first. A reading under way can't be cut short: at most one stretch, as before.
//
// Claude Code writes the notes of several meetings at once, at most notesAtOnce: the rest wait their turn, in order
// (claudeTurns). A question to Claude and a dictation's cleanup never wait for them.

// catchSlotsAuto is how many readings run at once when voice.meeting.readers is 0: one, on every PC. Measured with
// Whisper large-v3 on a 24-thread i7-13700KF (PROTOCOL 49.9): one reading at a time 3.7 stretches a minute; two at once
// on the one loaded copy 3.2 (each 36 s instead of 16 s, the same words), two on two loaded copies 2.9 (and 1.8 GB
// more): more at once is slower, not quicker. A live reading with one beside it took 36 s instead of 16 s, so none
// runs beside live work.
func catchSlotsAuto() int { return 1 }

// notesAtOnce is how many Claude Code runs write meeting notes at once (a variable for tests).
var notesAtOnce = 3

// catchSlots is how many background readings run at once.
func (v *voiceState) catchSlots() int {
	if n := v.s.cfg.Get().Voice.Meeting.Readers; n > 0 {
		return n
	}
	return catchSlotsAuto()
}

// catchReaders is how many of j's stretches are read side by side: as many as may run at all when its model can, else one.
func (v *voiceState) catchReaders(j *catchJob) int {
	if !j.side {
		return 1
	}
	return v.catchSlots()
}

// catchLive: a meeting is on or Dictation is busy (they read live, and go first).
func (v *voiceState) catchLive() bool {
	return v.meetOn() || v.dictBusy()
}

// catchSide: eng reads side by side (voice.Engine.SideBySide).
func catchSide(eng any) bool {
	s, ok := eng.(interface{ SideBySide() bool })
	return ok && s.SideBySide()
}

// enterBack is enter for a background reading with model key: it goes in only when nothing is live, no other
// reading runs or waits (urgent or not), fewer than slots() background readings run, and, for a model that reads
// alone, none of its own runs. A live reading never waits for it: enter doesn't look at the background ones.
func (g *heavyGate) enterBack(ctx context.Context, key any, alone bool, live func() bool, slots func() int) error {
	for {
		on, most := live(), slots() // outside g.mu: live takes the meeting's and Dictation's locks
		g.mu.Lock()
		if !on && !g.busy && g.urgent == 0 && g.waiting == 0 && g.back < most && (!alone || g.per[key] == 0) {
			g.back++
			if g.per == nil {
				g.per = map[any]int{}
			}
			g.per[key]++
			g.mu.Unlock()
			return nil
		}
		if g.free == nil {
			g.free = make(chan struct{})
		}
		free := g.free
		g.mu.Unlock()
		select {
		case <-free:
		case <-time.After(catchPoll): // a meeting or Dictation started or ended
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// leaveBack ends a background reading entered with key.
func (g *heavyGate) leaveBack(key any) {
	g.mu.Lock()
	g.back--
	if g.per[key]--; g.per[key] <= 0 {
		delete(g.per, key)
	}
	g.wake()
	g.mu.Unlock()
}

// claudeTurns lets at most notesAtOnce Claude Code runs write notes at once; the others wait their turn, in the
// order they came.
type claudeTurns struct {
	mu    sync.Mutex
	on    int
	queue []chan struct{}
}

// take waits for a turn.
func (t *claudeTurns) take() {
	t.mu.Lock()
	if t.on < notesAtOnce && len(t.queue) == 0 {
		t.on++
		t.mu.Unlock()
		return
	}
	ch := make(chan struct{})
	t.queue = append(t.queue, ch)
	t.mu.Unlock()
	<-ch
}

// give ends a turn: the next one waiting has it.
func (t *claudeTurns) give() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.queue) > 0 {
		close(t.queue[0])
		t.queue = t.queue[1:]
		return
	}
	t.on--
}

// promptWrite writes a system prompt for Claude Code into its file, unless it's there already: several runs at once
// read the same file, so it's never rewritten under one that is starting (and when it changes, it's put in place
// whole).
func promptWrite(path, text string) error {
	if b, err := os.ReadFile(path); err == nil && bytes.Equal(b, []byte(text)) {
		return nil
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, []byte(text), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return os.WriteFile(path, []byte(text), 0o600)
	}
	return nil
}
