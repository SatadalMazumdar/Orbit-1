// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"errors"
	"strings"
	"time"
	"unicode"

	"orbit/internal/platform"
)

// How long Claude is on the island (PROTOCOL 49.19): an answer stays as long as it takes to read, Claude thinking or
// writing never longer than its process may take, and nothing it shows is left without something that removes it.

// Reading time (variables for tests): 6 s to notice it plus 0.35 s a word (about 170 words a minute), at least 10 s,
// at most 2 minutes, counted from the answer's last word (or the end of its voice, read aloud).
var (
	answerNotice  = 6 * time.Second
	answerPerWord = 350 * time.Millisecond
	answerMin     = 10 * time.Second
	answerMax     = 2 * time.Minute
	answerResume  = 5 * time.Second // the pointer left a held answer: at least this long more
)

// Claude's bounds on the island (variables for tests): thinking (nothing written yet) for longer than its first
// answer may take, or a whole answer for longer than it may run, ends the question with a plain message for
// claudeOverdueShow. claudecode's own timeouts come first; these are the net for a process that never says so.
var (
	claudeThinkMax    = 80 * time.Second  // claudecode.FirstWait (60 s) and 20 s more
	claudeRunMax      = 200 * time.Second // claudecode.RunMax (3 min) and 20 s more
	claudeOverdueShow = 6 * time.Second
)

// claudePointer reports whether the mouse is on the island (a test replaces it).
var claudePointer = platform.IslandPointerOn

// answerWords counts an answer's words for its reading time: words between spaces (Hindi's too), and in a script
// written without spaces (Chinese, Japanese, Thai) a word for every two of its letters.
func answerWords(text string) int {
	n := 0
	for _, f := range strings.Fields(text) {
		dense, other := 0, false
		for _, r := range f {
			switch {
			case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer):
				dense++
			case unicode.IsLetter(r) || unicode.IsDigit(r):
				other = true
			}
		}
		w := (dense + 1) / 2
		if other || w == 0 {
			w++
		}
		n += w
	}
	return n
}

// answerStay is how long a done answer stays: 6 s + 0.35 s a word, between 10 s and 2 minutes.
func answerStay(text string) time.Duration {
	d := answerNotice + time.Duration(answerWords(text))*answerPerWord
	return min(max(d, answerMin), answerMax)
}

// answerClock is a done answer's time left: it runs while nobody points at the island, is held while someone does
// (being read, scrolled), and starts again with at least answerResume once they leave.
type answerClock struct {
	left time.Duration
	at   time.Time // the last step
	held bool
}

func newAnswerClock(now time.Time, stay time.Duration) answerClock {
	return answerClock{left: stay, at: now}
}

// step moves the clock to now (pointer: the mouse is on the island) and returns the time left.
func (c *answerClock) step(now time.Time, pointer bool) time.Duration {
	switch {
	case pointer:
		c.held = true
	case c.held:
		c.held = false
		c.left = max(c.left, answerResume)
	default:
		c.left -= now.Sub(c.at)
	}
	c.at = now
	return c.left
}

// claudeWatch is the net under r: ended with a plain message if nothing is written within claudeThinkMax or it
// still runs after claudeRunMax. The returned func stops it (the answer is over).
func (v *voiceState) claudeWatch(r *claudeRun) (stop func()) {
	think := time.AfterFunc(claudeThinkMax, func() {
		if !r.wrote.Load() {
			v.claudeOverdue(r, "Claude didn't answer")
		}
	})
	run := time.AfterFunc(claudeRunMax, func() { v.claudeOverdue(r, "Claude took too long") })
	return func() { think.Stop(); run.Stop() }
}

// claudeOverdue ends r, still being answered past its bound: it says so (as a failed answer does, with any part of the
// answer shown taken away) and stops the process' turn.
func (v *voiceState) claudeOverdue(r *claudeRun, msg string) {
	if !v.current(r) {
		return
	}
	logf("voice: Claude's answer was overdue: %s", msg)
	v.claudeFailedFor(r, errors.New(msg), claudeOverdueShow)
	r.cancel()
}

// claudeDoing is what Claude does now for the status pill ("" = nothing: no question is answered).
func (v *voiceState) claudeDoing() string {
	c := &v.claude
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.run == nil {
		return ""
	}
	return nonEmpty(c.doing, "Claude is thinking…")
}
