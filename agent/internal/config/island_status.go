// SPDX-License-Identifier: GPL-3.0-or-later

package config

// The status pill and how long Claude's answers stay (docs/SYNC.md 2a; PROTOCOL 49.19).

// How long an answer from Claude stays on the island (island.answerStay).
const (
	AnswerStayRead   = "read"   // as long as it takes to read it (the default)
	AnswerStayClosed = "closed" // until it is closed
)

// AnswerStays are island.answerStay's values.
var AnswerStays = []string{AnswerStayRead, AnswerStayClosed}

// FloatStatusOn: what is on (voice listening, a meeting, Claude) floats in its own pill beside the island (the
// default); off, it shows in the island as before.
func (i Island) FloatStatusOn() bool { return i.FloatStatus == nil || *i.FloatStatus }

// AnswersKept: Claude's answers stay until they are closed (island.answerStay "closed"); otherwise, an unknown value
// and an older config included, they stay as long as they take to read.
func (i Island) AnswersKept() bool { return i.AnswerStay == AnswerStayClosed }
