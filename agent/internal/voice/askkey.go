// SPDX-License-Identifier: GPL-3.0-or-later

package voice

// The Ask Claude shortcut (PROTOCOL 49.16): a key press does what "Orbit, ask Claude" said alone does, or takes it
// back. Like everything else of a Session, it runs on the listener's goroutine.

// askKeyLate: a stretch that started at most this long before the press is the question (the listener reads the
// press when it gets to it, which can be after the first words were captured).
const askKeyLate = Rate

// AskWaiting reports whether a question for Claude is awaited (after "Orbit, ask Claude" alone, or the shortcut) or
// being said.
func (s *Session) AskWaiting() bool {
	return s.Asked != nil && (s.askTill > 0 || s.speaking && s.dict && !s.dropped)
}

// AskKey is a press of the Ask Claude shortcut. While a question is awaited or being said it takes that back: the
// question being said is dropped, nothing is asked, the island's listening card goes. Otherwise it waits for a
// question as after "Orbit, ask Claude" alone: a stretch that just started (not Orbit's own voice, not a command, not
// an answer to Orbit's question) is the question, else the next one. Reports whether it now waits; false without
// asking (Asked nil) too.
func (s *Session) AskKey() bool {
	if s.Asked == nil {
		return false
	}
	if s.AskWaiting() {
		s.askTill = 0
		if s.speaking {
			s.dropped, s.stopped = true, true // end() drops the rest
			s.dict, s.whole, s.held = false, false, false
		}
		s.live("")
		return false
	}
	s.waitTill = 0
	if s.speaking && !s.echo && !s.wake && !s.stopped && !s.asking() && s.now-s.onAt <= askKeyLate {
		s.dict, s.whole = true, true
	} else {
		s.askTill, s.waitAt = s.now+askWaitFor, s.now
	}
	s.dictating("")
	return true
}
