// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"time"
)

// Whose turn it is to read, and the passes' clocks (PROTOCOL 49.9). Every pass starts at once with its own card
// (voice_catchup.go), but the readers (catchSlots: one unless set) are handed out in turn: a pass after a meeting (its
// notes wait, few stretches) before a Read again, and within a kind the one started first. A pass keeps a reader for
// as long as it has stretches left to take, so with one reader one meeting is finished before the next is started;
// with more, a reader the first pass can't use goes to the next one in that order. Live work still goes first
// (heavyGate.enterBack): a pass's reader waits at the gate while a meeting is on or Dictation is busy.
//
// A pass's clock counts only its own work (catchJob.work): a stretch being read, the model loading for it, the speech
// being found in its files. Waiting for its turn, a meeting, a dictation or a command spends none of it, and neither
// does Orbit being off. Read again may spend catchMostAgain that way, and has its Stop. The pass after a meeting has
// one bound on the wall clock instead, catchMost from when it started, whatever it waited for: the notes wait for it.

// Why a pass ended by itself (context.Cause of its context).
var (
	errCatchTime = errors.New("its reading time ran out")
	errCatchWall = errors.New("the notes waited long enough")
)

// work starts (n 1) or ends (n -1) some of j's own work: a reading, the model loading, finding the speech. Only then
// does its allowance go down; when it's spent, j ends (c.mu held).
func (j *catchJob) work(n int) {
	now := time.Now()
	if n > 0 && j.busy == 0 {
		j.since = now
		if j.allow > 0 && j.cancel != nil {
			cancel := j.cancel
			j.timer = time.AfterFunc(max(0, j.allow-j.spent), func() { cancel(errCatchTime) })
		}
	}
	j.busy += n
	if n < 0 && j.busy == 0 {
		j.spent += now.Sub(j.since)
		if j.timer != nil {
			j.timer.Stop()
			j.timer = nil
		}
	}
}

// used is the reading time j has spent (c.mu held).
func (j *catchJob) used() time.Duration {
	if j.busy > 0 {
		return j.spent + time.Since(j.since)
	}
	return j.spent
}

// catchBefore: pass a reads before pass b. A pass after a meeting goes before a Read again; within a kind, the one
// started first (finishing what was started before beginning something new).
func catchBefore(a, b *catchJob) bool {
	if a.again != b.again {
		return !a.again
	}
	return a.seq < b.seq
}

// ahead is the first pass that reads before j and still runs (nil: none; c.mu held).
func (c *catchState) ahead(j *catchJob) *catchJob {
	var first *catchJob
	for _, k := range c.jobs {
		if k != j && k.ended.IsZero() && k.ctx != nil && k.ctx.Err() == nil && catchBefore(k, j) && (first == nil || catchBefore(k, first)) {
			first = k
		}
	}
	return first
}

// turn: j may take one of its places now (c.mu held). Fewer than slots are taken across the passes, and no pass that
// reads before it could take one itself: it is still getting ready (its model loading, its speech being found: it
// will read in a moment), it has places left and a reader of its own free for them, or it reads with the same model
// as j and that model reads one at a time (j couldn't read beside it anyway).
func (c *catchState) turn(j *catchJob, slots int) bool {
	taken := 0
	for _, k := range c.jobs {
		if k.ended.IsZero() {
			taken += k.claimed
		}
	}
	if taken >= slots {
		return false
	}
	for _, k := range c.jobs {
		if k == j || !k.ended.IsZero() || k.ctx == nil || k.ctx.Err() != nil || !catchBefore(k, j) {
			continue
		}
		if !k.ready || k.next < len(k.todo) && (k.on > k.claimed || !k.side && k.eng != nil && k.eng == j.eng) {
			return false
		}
	}
	return true
}

// wakeTurns lets the readers waiting for their turn look again (c.mu held).
func (c *catchState) wakeTurns() {
	if c.turned != nil {
		close(c.turned)
		c.turned = nil
	}
}

// catchClaim waits for j's turn and takes its next place to read (false: none left, or it was stopped). Waiting spends
// none of j's allowance.
func (v *voiceState) catchClaim(ctx context.Context, j *catchJob) (int, bool) {
	c := &v.meet.catch
	shown := false
	for {
		slots := v.catchSlots() // outside c.mu: it reads the config
		c.mu.Lock()
		if ctx.Err() != nil || j.next >= len(j.todo) {
			c.mu.Unlock()
			return 0, false
		}
		if c.turn(j, slots) {
			i := j.todo[j.next]
			j.next++
			j.claimed++
			c.mu.Unlock()
			return i, true
		}
		if c.turned == nil {
			c.turned = make(chan struct{})
		}
		turned := c.turned
		c.mu.Unlock()
		if !shown { // its card says what it waits for
			v.catchShow()
			shown = true
		}
		select {
		case <-turned:
		case <-time.After(catchPoll): // the setting changed, a pass ahead was stopped
		case <-ctx.Done():
		}
	}
}
