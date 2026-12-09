// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"slices"
	"strings"
)

// The listening loop. Audio from the microphone goes through a voice detector, which costs next to nothing; the
// speech model only runs while someone is speaking:
//
//   - while a stretch of speech goes on, what there is of it is read every quarter second, so the island can show
//     "Orbit" and the words as they're said. If it hasn't started with "Orbit" after a couple of seconds, reading
//     stops until the stretch ends (someone talking, a video playing).
//   - when the speaker stops (0.4 s of quiet), the whole stretch is read. The model is small and wobbles on short
//     clips ("next trck", "orrbt"), so when that reading isn't a sure command the clip is read again cut slightly
//     differently, and the reading that matches something Orbit can do best wins. With Final (the heavy model) a
//     stretch that may be for Orbit is read by it once more and that reading is the one that runs (see Final); the
//     small model's readings above only count against it when it isn't a sure command.
//   - "Orbit" on its own waits a few seconds for the command to follow.
//   - "Orbit, ask Claude …" is dictation (PROTOCOL 49.7): once a reading shows it, the stretch is held open through
//     pauses of up to about 1.2 s and may run 30 s; its one reading at the end is the question, as the model wrote
//     it. "Orbit, ask Claude" alone waits a few seconds for the question; while FollowUp says so, a stretch without
//     the wake word is a question too.
//   - while Orbit reads an answer aloud (Playing) the microphone hears the speakers: a stretch heard during it, or
//     within echoTail after, only counts when it starts with the wake word. With speakers the detector hears Orbit's
//     voice as one long stretch, so "Orbit, stop" said over it is in the middle of one: while such a stretch goes on,
//     its newest stopWindow is read every stopEvery, and the wake word directly followed by a stop word stops Orbit
//     at once (Stop). Nothing else said then acts.
//   - "Orbit, <command>" in the middle of other speech (dictating to another app, a call): while a stretch that
//     didn't start with the wake word goes on, it is read every midEvery (its newest midWindow; during its first
//     wakeBy the readings above do), and the wake word followed by a sure command runs that command once it's
//     finished: a reading at least midAgain later has it too, or the stretch ends. Audio up to then isn't read for it
//     again. Only sure matches of what Orbit can run (and a stop word for Claude's answer) count: no "Did you mean…?",
//     no answer to one, no question for Claude, and nothing is shown until it runs. Of the learned aliases only single
//     words count as the wake word there ("or wait" is talk), and when the stretch ends only its newest midWindow is
//     read for one, so a command is never run seconds after it was said. Off unless Mid.
//
// Everything is counted in samples, not wall time: the same audio always gives the same result.

// Rate is the sample rate of everything here: 16 kHz mono.
const Rate = 16000

const (
	feedStep     = Rate * 30 / 1000 // audio goes to the detector in pieces this long
	preRoll      = Rate * 35 / 100  // kept from before the detector noticed speech
	firstPartial = Rate / 2         // the first reading of a stretch in progress
	partialEvery = Rate / 4         // then this often
	wakeBy       = Rate * 5 / 2     // no "Orbit" by then: stop reading until the stretch ends
	minStretch   = Rate * 9 / 10    // shorter (with preRoll and the closing quiet) isn't a word: a click, a cough
	maxStretch   = Rate * 10        // longer is cut here
	voteMax      = Rate * 6         // only stretches up to this long are read again
	tailCut      = Rate / 4         // one more reading drops this much closing quiet
	headCut      = Rate * 15 / 100  // another starts this much later
	lastCovers   = Rate * 45 / 100  // a reading this close to the end has the whole stretch
	waitFor      = Rate * 5         // "Orbit" alone: how long the command may take to start
	waitShow     = Rate / 2         // how often the waiting "Orbit" is shown again (it stays up)
	idleKeep     = Rate             // audio kept while nobody speaks
	// dictation (a question for Claude)
	vadQuiet   = Rate * 4 / 10         // the detector turns quiet after about this much quiet
	dictHold   = Rate*12/10 - vadQuiet // then a question is held open this much longer (about 1.2 s of quiet in all)
	dictMax    = Rate * 30             // a question is cut here
	dictWindow = Rate * 8              // a long question in progress: only its newest audio is read for the island
	dictCost   = 8                     // … and it's read at most every (audio read) / dictCost: the cost stays flat
	askWaitFor = Rate * 6              // "Orbit, ask Claude" alone: how long the question may take to start
	echoTail   = Rate * 4 / 10         // Orbit's own voice may still be heard this long after it stopped speaking
	stopEvery  = Rate / 2              // a stretch heard while Orbit speaks is read for "Orbit, stop" this often …
	stopWindow = Rate * 3              // … its newest this much only: the cost stays flat however long it runs
	// "Orbit, <command>" in the middle of speech. A reading of a window up to 3.5 s costs about 70 ms of one core
	// (one recogniser thread, measured), so the interval sets the cost: at most one reading a second, only while
	// speech goes on. Measured on continuous talk: the whole listener about 14% of a core with it, 11% without
	// (PROTOCOL 49.1). The window holds a command of up to 1.5 s in two readings midAgain apart.
	midEvery  = Rate          // a stretch that didn't start with "Orbit" is read for one this often …
	midWindow = Rate * 3      // … its newest this much only
	midAgain  = Rate / 2      // a command is run when a reading this much later still has it (it was said in full)
	midLeast  = Rate * 8 / 10 // a shorter reading can't hold "Orbit" and a command
	midWords  = 8             // a command is at most this many words
	// a question read on its own (Question): it starts this much before its first word as the light model times it
	// (the times are of the word's first piece) …
	questionLead = Rate / 5
	questionGap  = Rate * 2 / 5 // … and at least this much after the prefix's last word started ("Claude" lasts about 0.4 s)
	minQuestion  = Rate / 2     // shorter isn't a question
)

// Transcriber writes down speech (16 kHz mono samples, -1..1).
type Transcriber interface {
	Transcribe(samples []float32) (string, error)
}

// Detector tells speech from everything else. Speaking turns true shortly after speech starts and false once it
// has been quiet for a moment.
type Detector interface {
	Accept(samples []float32)
	Speaking() bool
	Reset()
}

// Spoken is one command said to Orbit: its words and what they match, best first.
type Spoken struct {
	Rest string
	Rank []Scored
	Mid  bool // said in the middle of other speech: never handed to Claude (PROTOCOL 49.20)
}

// Said is a stretch of speech said to Orbit.
type Said struct {
	Heard    string // for people: "Orbit volume down, mute"
	Commands []Spoken
}

// Session is one listening run. Set the fields, then Feed it the microphone's audio; not safe for concurrent use.
type Session struct {
	Engine  Transcriber
	VAD     Detector
	Aliases []string        // learned ways of saying "Orbit"
	Targets func() []Target // what a command can run (asked once per stretch)
	// Live gets what is being said to Orbit as it's said ("Orbit next tr…"); "" when that turned out to be nothing.
	Live func(text string)
	// Said gets a finished stretch that was said to Orbit and has a command.
	Said func(Said)
	// Heard gets every finished stretch as read, the chosen reading first (training).
	Heard func(readings []string)
	// Thorough reads every stretch every way (training).
	Thorough bool
	// Asking reports whether Orbit asked something and waits for the answer; the next stretch then goes to Answer
	// as read, wake word or not ("yes", "the second one").
	Asking func() bool
	Answer func(text string)
	// Asked gets a question for Claude (PROTOCOL 49.7): what followed "Orbit, ask Claude" as the model wrote it, or a
	// whole stretch said after "Orbit, ask Claude" alone or while FollowUp is true. nil: no asking, "ask Claude …" is
	// an ordinary command.
	Asked func(question string)
	// AskStart is told once per stretch when the ask prefix is first heard, before the question is done (Claude
	// can get ready meanwhile).
	AskStart func()
	// Dictating gets a question for Claude as it's said ("" before its first word); Live("") takes it away.
	Dictating func(question string)
	// FollowUp reports whether a question for Claude may come without the wake word (an answer was just given).
	FollowUp func() bool
	// Playing reports whether Orbit is speaking aloud (an answer read out), asked as each piece of audio is taken. A
	// stretch heard while it does, or within echoTail after, is likely Orbit's own voice through the speakers: unless
	// it starts with the wake word it's dropped (not a command, an answer or a question, and not shown), so "Orbit,
	// stop" still works.
	Playing func() bool
	// Stops are the words that stop Orbit's voice when said right after the wake word over it ("stop", "never mind");
	// Stop stops it (and what it reads) and reports whether something was going on. nil: only a stretch that starts
	// with "Orbit, stop" does (through Said, when it ends).
	Stops []string
	Stop  func() bool
	// Mid: "Orbit, <command>" in the middle of a stretch of other speech runs too (the listening loop above). false:
	// only a stretch that starts with the wake word is a command.
	Mid bool
	// ForOrbit is told which audio was said to Orbit (a command, a question for Claude, an answer to Orbit's
	// question): stream positions (Pos) from where the detector heard speech to where the speaker stopped; for a
	// command in the middle of speech, the newest audio read for it. A meeting's transcript leaves it out (PROTOCOL
	// 49.8).
	ForOrbit func(from, to int)
	// Final, when set, reads a finished stretch said to Orbit once more for what runs: the command and the question for
	// Claude (the heavy model, PROTOCOL 49.1). Everything else is Engine's: the readings while a stretch goes on, the
	// wake word, commands in the middle of speech, answers to Orbit's question, "Orbit, stop" over its voice. When it
	// fails, or has no words, Engine's reading stands.
	Final Transcriber
	// Question, when set, reads a question for Claude in place of Final: in the user's languages when that is more
	// than English (PROTOCOL 49.15), and only the question's own audio, after the ask prefix (where Engine's reading
	// with word times, a WordReader, puts it), so the English "Orbit, ask Claude" doesn't decide the language Whisper
	// writes the question in. Commands stay Final's (English). When it fails, or has no words, Engine's reading stands.
	Question Transcriber

	buf      []float32
	base     int // stream position of buf[0]
	now      int // stream position after the last sample
	speaking bool
	start    int // of the stretch in progress
	onAt     int // … where the detector heard it start (start without the audio kept from before)
	partAt   int // when it was last read
	partial  string
	wake     bool // a reading of this stretch started with "Orbit"
	shown    bool // Live has words up
	waitTill int  // > 0: "Orbit" was said alone; a stretch starting before this is the command
	waitAt   int
	askTill  int  // > 0: "Orbit, ask Claude" was said alone; a stretch starting before this is the question
	dict     bool // the stretch in progress is a question for Claude: held open through pauses, up to dictMax
	whole    bool // … all of it is the question (no wake word needed: after "ask Claude" alone, or a follow-up)
	held     bool // … the detector went quiet at heldAt; the stretch ends if it stays quiet for dictHold
	heldAt   int
	played   bool // Playing was true at playedAt
	playedAt int
	echo     bool // the stretch in progress was heard while Orbit spoke (or just after)
	stopAt   int  // … when it was last read for "Orbit, stop"
	stopped  bool // … and that stopped Orbit: the rest of it is dropped
	dropped  bool // … the Ask Claude shortcut took the question back (askkey.go): not read either
	targets  []Target
	vocab    map[string]bool

	midAt    int            // the stretch in progress was last read for "Orbit, <command>" in the middle of it
	midFrom  int            // … audio before this was acted on (a command ran): not read for one again
	midSeen  map[string]int // … the commands the last reading had, and when each was first seen
	midAlias []string       // … the learned aliases that count as the wake word there: single words only
}

// Feed takes captured audio, any amount.
func (s *Session) Feed(samples []float32) {
	for len(samples) > 0 {
		n := min(len(samples), feedStep)
		s.step(samples[:n], n == len(samples))
		samples = samples[n:]
	}
}

// Pos is the stream position: how much audio was fed since the session started or was Reset.
func (s *Session) Pos() int { return s.now }

// Reset forgets the stretch in progress (the microphone changed, training took over).
func (s *Session) Reset() {
	s.buf, s.base, s.now = s.buf[:0], 0, 0
	s.speaking, s.wake, s.waitTill, s.askTill, s.partial = false, false, 0, 0, ""
	s.dict, s.whole, s.held, s.played, s.echo, s.stopped = false, false, false, false, false, false
	s.midSeen = nil
	s.VAD.Reset()
	s.live("")
}

// step feeds one piece. last: no more audio is waiting behind it, so there's time to read a stretch in progress.
func (s *Session) step(chunk []float32, last bool) {
	s.buf = append(s.buf, chunk...)
	s.now += len(chunk)
	s.VAD.Accept(chunk)
	if s.Playing != nil && s.Playing() {
		s.played, s.playedAt = true, s.now
	}
	on := s.VAD.Speaking()
	if s.speaking && s.echoing() { // Orbit started speaking during the stretch
		s.echo = true
	}
	switch {
	case on && !s.speaking:
		s.begin()
	case s.held && on: // speech again within the pause: the same question goes on
		s.held = false
	case s.speaking && !on && s.dict && !s.held:
		s.held, s.heldAt = true, s.now
	case s.speaking && !on && (!s.held || s.now-s.heldAt >= dictHold):
		s.end()
	case s.speaking && s.now-s.start >= s.longest():
		s.end()
		s.VAD.Reset()
	case s.speaking && last && !s.held:
		s.read()
	}
	if s.speaking && s.echo && last && !s.stopped && s.Stop != nil && s.now-s.stopAt >= stopEvery {
		s.stopAt = s.now
		if text, err := s.Engine.Transcribe(s.clip(max(s.start, s.now-stopWindow), s.now)); err == nil && s.stopOver(text) {
			s.stopped = true
		}
	}
	// a command in the middle of speech; while the stretch is young the island's readings look for it (read)
	if s.speaking && last && !s.held && !s.dropped && s.mid() && (s.midFrom > s.start || s.now-s.start > wakeBy || s.asking()) {
		next := midEvery
		if len(s.midSeen) > 0 {
			next = midAgain
		}
		if from := max(s.start, s.midFrom, s.now-midWindow); s.now-s.midAt >= next && s.now-from >= midLeast {
			s.midAt = s.now
			if text, err := s.Engine.Transcribe(s.clip(from, s.now)); err == nil {
				s.midRead(text, from == s.start, false)
			}
		}
	}
	if s.speaking {
		return
	}
	if len(s.buf) > 2*idleKeep {
		n := copy(s.buf, s.buf[len(s.buf)-idleKeep:])
		s.base += len(s.buf) - n
		s.buf = s.buf[:n]
	}
	if s.waitTill > 0 {
		switch {
		case s.now >= s.waitTill:
			s.waitTill = 0
			s.live("")
		case s.now-s.waitAt >= waitShow:
			s.waitAt = s.now
			s.live("Orbit")
		}
	}
	if s.askTill > 0 {
		switch {
		case s.now >= s.askTill:
			s.askTill = 0
			s.live("")
		case s.now-s.waitAt >= waitShow:
			s.waitAt = s.now
			s.dictating("")
		}
	}
}

func (s *Session) waiting() bool { return s.waitTill > 0 }

// echoing reports whether Orbit speaks now or stopped less than echoTail ago.
func (s *Session) echoing() bool { return s.played && s.now-s.playedAt <= echoTail }

// longest is how long the stretch in progress may run.
func (s *Session) longest() int {
	if s.dict {
		return dictMax
	}
	return maxStretch
}

func (s *Session) followUp() bool { return s.Asked != nil && s.FollowUp != nil && s.FollowUp() }

// dictating shows a question for Claude as it's said.
func (s *Session) dictating(q string) {
	s.shown = true
	if s.Dictating != nil {
		s.Dictating(q)
	}
}

// askStart tells AskStart, once per stretch.
func (s *Session) askStart() {
	if !s.dict {
		s.dict = true
		if s.AskStart != nil {
			s.AskStart()
		}
	}
}

func (s *Session) asking() bool { return s.Asking != nil && s.Asking() }

func (s *Session) live(text string) {
	if text == "" && !s.shown {
		return
	}
	s.shown = text != ""
	if s.Live != nil {
		s.Live(text)
	}
}

// clip is the stretch in progress, from..to in stream positions.
func (s *Session) clip(from, to int) []float32 {
	from, to = max(from, s.base), min(to, s.now)
	if to <= from {
		return nil
	}
	return s.buf[from-s.base : to-s.base]
}

func (s *Session) begin() {
	s.speaking = true
	s.start, s.onAt = max(s.now-preRoll, s.base), s.now
	s.partAt, s.partial, s.wake = s.start+firstPartial-partialEvery, "", false
	s.held = false
	s.echo = s.echoing()
	s.stopAt, s.stopped = s.now, false
	s.dropped = false
	s.midAt, s.midFrom, s.midSeen = s.start, s.start, nil
	s.midAlias = s.midAlias[:0]
	for _, a := range s.Aliases { // "or wait", "a bit" are ordinary words in the middle of talk
		if len(strings.Fields(a)) == 1 {
			s.midAlias = append(s.midAlias, a)
		}
	}
	// "Orbit" alone came before: this stretch is its command, even in the follow-up window
	s.whole = s.Asked != nil && (s.askTill > 0 || s.followUp() && !s.waiting()) && !s.asking() && !s.echo
	s.dict = s.whole
	s.targets = nil
	if s.Targets != nil {
		s.targets = s.Targets()
	}
	s.vocab = map[string]bool{}
	for _, t := range s.targets {
		for _, p := range t.Phrases {
			for _, w := range Words(p) {
				s.vocab[w] = true
			}
		}
	}
}

// read reads the stretch in progress for the island.
func (s *Session) read() {
	if s.dropped {
		return
	}
	if s.dict {
		s.readQuestion()
		return
	}
	if s.now-s.partAt < partialEvery || !(s.wake || s.waiting() || s.now-s.start <= wakeBy) || s.asking() || s.midFrom > s.start {
		return
	}
	s.partAt = s.now
	text, err := s.Engine.Transcribe(s.clip(s.start, s.now))
	if err != nil {
		return
	}
	s.partial = text
	if s.Asked != nil {
		if q, ok := askSplit(text, s.Aliases, !s.waiting()); ok { // "Orbit, ask Claude": a question from here on
			s.wake = true
			s.askStart()
			s.dictating(q)
			return
		}
	}
	p := Parse(text, s.Aliases)
	if !p.Wake && s.mid() {
		s.midAt = s.now
		s.midRead(text, false, false)
	}
	switch {
	case p.Wake:
		s.wake = true
		s.live(s.tidy(p).Show())
	case s.waiting() && !s.echo:
		if w := Words(text); len(w) > 0 {
			s.live(s.tidy(Parsed{Wake: true, Commands: []string{strings.Join(w, " ")}}).Show())
		}
	}
}

// readQuestion reads a question for Claude in progress for the island. A long one is read less often, and only its
// newest dictWindow of audio (the island shows the newest words anyway): reading costs about as much as the audio
// is long, so a 30 s question read in full four times a second would keep a core busy.
func (s *Session) readQuestion() {
	n := s.now - s.start
	if s.now-s.partAt < max(partialEvery, min(n, dictWindow)/dictCost) {
		return
	}
	s.partAt = s.now
	from := max(s.start, s.now-dictWindow)
	text, err := s.Engine.Transcribe(s.clip(from, s.now))
	if err != nil {
		return
	}
	s.partial = text
	if from > s.start { // the start isn't in this reading: its words as they are
		if !s.echo || s.wake {
			s.dictating(strings.TrimSpace(text))
		}
		return
	}
	if p := Parse(text, s.Aliases); s.whole && p.Wake { // "Orbit, …" in a follow-up: a command or a new ask
		s.whole, s.wake = false, true
		if _, ok := askSplit(text, s.Aliases, true); !ok {
			s.dict = false
			s.live(s.tidy(p).Show())
			return
		}
	}
	if s.echo && !s.wake { // a follow-up that Orbit's voice came into: not shown (end drops it)
		return
	}
	s.dictating(s.question(text))
}

// stopOver stops Orbit's voice if a reading of a stretch heard over it has the wake word directly followed by a stop
// word; true: it did.
func (s *Session) stopOver(text string) bool {
	if s.Stop == nil || !wakeStop(text, s.Aliases, s.Stops) {
		return false
	}
	s.shown = false // the result takes the island over
	return s.Stop()
}

// wakeStop reports whether text has the wake word directly followed by one of stops, anywhere in it.
func wakeStop(text string, aliases, stops []string) bool {
	f := Words(text)
	for i := range f {
		n := wakeAt(f, i, aliases)
		if n == 0 {
			continue
		}
		for _, st := range stops {
			w := Words(st)
			if len(w) > 0 && i+n+len(w) <= len(f) && slices.Equal(f[i+n:i+n+len(w)], w) {
				return true
			}
		}
	}
	return false
}

// mid reports whether the stretch in progress is read for "Orbit, <command>" in the middle of it (Mid): speech that
// didn't start with the wake word, isn't Orbit's own voice (only stopOver then), a question for Claude or the command
// after "Orbit" alone.
func (s *Session) mid() bool {
	return s.Mid && s.speaking && !s.wake && !s.echo && !s.dict && !s.waiting() && !s.stopped && !s.Thorough && s.Said != nil
}

// midCmd is a command found after the wake word in the middle of speech.
type midCmd struct {
	Spoken
	key string // what it runs: a target's ID, or "stop" (Stop)
}

// midRead looks for commands in a reading of speech that didn't start with the wake word and runs those said in
// full: a command an earlier reading in a row had at least midAgain before, or any when the stretch ended (last; a
// long one cut at maxStretch too: what follows is another stretch). atStart: the reading has the stretch's start,
// where the wake word makes it an ordinary command (end). true: something ran.
func (s *Session) midRead(text string, atStart, last bool) bool {
	if atStart && Parse(text, s.Aliases).Wake {
		s.midSeen = nil
		return false
	}
	seen := map[string]int{}
	var run []midCmd
	for _, c := range s.midFind(text) {
		if _, dup := seen[c.key]; dup {
			continue
		}
		at, ok := s.midSeen[c.key]
		if !ok {
			at = s.now
		}
		seen[c.key] = at
		if last || s.now-at >= midAgain {
			run = append(run, c)
		}
	}
	s.midSeen = seen
	if len(run) == 0 {
		return false
	}
	s.midFrom, s.midSeen = s.now, nil
	s.forOrbit(max(s.start, s.now-midWindow), s.now)
	ran := false
	var cmds []Spoken
	for _, c := range run {
		switch {
		case c.key != "stop":
			c.Spoken.Mid = true
			cmds = append(cmds, c.Spoken)
		case s.Stop != nil && s.Stop():
			s.shown, ran = false, true
		}
	}
	if len(cmds) > 0 {
		rests := make([]string, len(cmds))
		for i, c := range cmds {
			rests[i] = c.Rest
		}
		s.shown = false // the result takes the island over
		s.Said(Said{Heard: Parsed{Wake: true, Commands: rests}.Show(), Commands: cmds})
		ran = true
	}
	return ran
}

// midFind finds the commands in a reading of speech: after each wake word (of the learned aliases only single words:
// midAlias), the words (up to midWords, before the
// next wake word) that are a sure match of something Orbit can run, the best match and on a tie the most words
// ("stop ringing", not "stop"); or else a stop word while Stop is set. Anything less sure is no command.
func (s *Session) midFind(text string) []midCmd {
	f := Words(text)
	var out []midCmd
	for i := 0; i < len(f); {
		n := wakeAt(f, i, s.midAlias)
		if n == 0 {
			i++
			continue
		}
		j := i + n
		for j < len(f) && IsWake(f[j]) { // "Orbit, Orbit, pause"
			j++
		}
		e := j
		for e < len(f) && e-j < midWords && !IsWake(f[e]) {
			e++
		}
		var best *midCmd
		score := 0.0
		for k := j + 1; k <= e; k++ {
			rest := strings.Join(f[j:k], " ")
			rank := Rank(rest, s.targets)
			if run, _ := Decide(rank); run != nil && run.Score >= score {
				best, score = &midCmd{Spoken{Rest: rest, Rank: rank}, run.ID}, run.Score
			}
		}
		if best == nil && s.Stop != nil {
			for _, st := range s.Stops {
				if w := Words(st); len(w) > 0 && j+len(w) <= len(f) && slices.Equal(f[j:j+len(w)], w) {
					best = &midCmd{Spoken{Rest: strings.Join(w, " ")}, "stop"}
					break
				}
			}
		}
		if best != nil {
			out = append(out, *best)
		}
		i = max(j, i+1)
	}
	return out
}

// forOrbit tells ForOrbit that from..to was said to Orbit.
func (s *Session) forOrbit(from, to int) {
	if s.ForOrbit != nil && to > from {
		s.ForOrbit(from, to)
	}
}

// wakeIn reports whether the wake word is somewhere in text (not at its start): "Orbit, …" said in the middle of speech
// is for Orbit, never the answer to its question.
func (s *Session) wakeIn(text string) bool {
	f := Words(text)
	for i := 1; i < len(f); i++ {
		if wakeAt(f, i, s.Aliases) > 0 {
			return true
		}
	}
	return false
}

// question is the question for Claude in a reading of a dictation stretch.
func (s *Session) question(text string) string {
	if s.whole {
		return strings.TrimSpace(text)
	}
	return askRest(text, s.Aliases)
}

// tidy snaps misheard words to the nearest word of something that can be said ("trck" → "track"), for showing.
func (s *Session) tidy(p Parsed) Parsed {
	out := Parsed{Wake: p.Wake}
	for _, c := range p.Commands {
		f := strings.Fields(c)
		for i, w := range f {
			if s.vocab[w] || len(w) < 3 {
				continue
			}
			best, sim := "", 0.7
			for v := range s.vocab {
				if x := wordSim(w, v); x > sim || x == sim && best != "" && v < best {
					best, sim = v, x
				}
			}
			if best != "" {
				f[i] = best
			}
		}
		out.Commands = append(out.Commands, strings.Join(f, " "))
	}
	return out
}

// reading is one way the model read a stretch, matched to what Orbit can do.
type reading struct {
	text  string
	wake  bool
	cmds  []Spoken
	sure  bool    // every command is a sure match
	score float64 // mean of the commands' best match
}

func (s *Session) weigh(text string) reading {
	r := reading{text: text}
	p := Parse(text, s.Aliases)
	r.wake = p.Wake
	cmds := p.Commands
	if !p.Wake && s.waiting() { // "Orbit" came before: the whole stretch is the command
		if w := Words(text); len(w) > 0 {
			cmds = []string{strings.Join(w, " ")}
		}
	}
	r.sure = len(cmds) > 0
	for _, c := range cmds {
		rank := Rank(c, s.targets)
		if run, _ := Decide(rank); run == nil {
			if parts := Split(c, s.targets); parts != nil { // several commands in one breath
				for _, part := range parts {
					r.cmds = append(r.cmds, Spoken{Rest: part, Rank: Rank(part, s.targets)})
				}
				continue
			}
			r.sure = false
		}
		r.cmds = append(r.cmds, Spoken{Rest: c, Rank: rank})
	}
	for _, c := range r.cmds {
		if len(c.Rank) > 0 {
			r.score += c.Rank[0].Score
		}
	}
	if len(r.cmds) > 0 {
		r.score /= float64(len(r.cmds))
	}
	return r
}

// orbit: the reading is for Orbit (the wake word, or a command after "Orbit" alone).
func (r reading) orbit(waiting bool) bool { return r.wake || waiting && len(r.cmds) > 0 }

// better: a reading for Orbit beats one that isn't, then the one that matches better.
func (r reading) better(o reading, waiting bool) bool {
	if a, b := r.orbit(waiting), o.orbit(waiting); a != b {
		return a
	}
	return r.score > o.score
}

// final is Final's reading of from..to; ok: there is one, with words.
func (s *Session) final(from, to int) (string, bool) {
	if s.Final == nil {
		return "", false
	}
	t, err := s.Final.Transcribe(s.clip(from, to))
	return t, err == nil && len(Words(t)) > 0
}

// questionRead is Question's reading of the question in from..to; ok: it has words (Latin or Devanagari). All of a
// stretch that needed no wake word (whole) is the question; otherwise it starts at the first word after the ask
// prefix in Engine's reading with word times (questionLead before it, and at least questionGap after the prefix's
// last word started).
func (s *Session) questionRead(from, to int, whole, waiting bool) (string, bool) {
	start := from
	if !whole {
		wr, ok := s.Engine.(WordReader)
		if !ok {
			return "", false
		}
		_, words, err := wr.TranscribeWords(s.clip(from, to))
		if err != nil {
			return "", false
		}
		var f []string
		var at []int
		for _, w := range words {
			for _, x := range Words(w.Text) {
				f, at = append(f, x), append(at, w.At)
			}
		}
		i, ok := askIndex(f, s.Aliases, !waiting)
		if !ok {
			i = askRestIndex(f, s.Aliases)
		}
		switch {
		case i >= len(f) && i > 0: // nothing the light model could write followed the prefix: what's after it
			start = from + at[i-1] + questionGap
		case i > 0:
			start = from + max(at[i-1]+questionGap, at[i]-questionLead)
		}
	}
	if to-start < minQuestion {
		return "", false
	}
	t, err := s.Question.Transcribe(s.clip(start, to))
	t = strings.TrimSpace(t)
	return t, err == nil && HasWords(t)
}

// asked finds a question for Claude in the final reading of a stretch: after the ask prefix, or all of a stretch
// that needed no wake word (whole) unless it starts with one. dict: a reading in progress had the prefix.
func (s *Session) asked(text string, dict, whole, waiting bool) (string, bool) {
	if s.Asked == nil {
		return "", false
	}
	if q, ok := askSplit(text, s.Aliases, !waiting && !whole); ok {
		return q, true
	}
	wake := Parse(text, s.Aliases).Wake
	switch {
	case whole && !wake:
		return strings.TrimSpace(text), len(Words(text)) > 0
	case dict && !whole:
		return askRest(text, s.Aliases), true
	}
	return "", false
}

// end: the speaker stopped. Read the stretch and act on it.
func (s *Session) end() {
	from, to, quiet := s.start, s.now, s.now // quiet: when the speaker stopped (a held question: before the hold)
	if s.held {
		quiet = s.heldAt
	}
	dict, whole, echo, mid := s.dict, s.whole, s.echo, s.mid()
	spoke := func() { s.forOrbit(s.onAt, quiet-vadQuiet) } // the stretch was said to Orbit
	s.speaking, s.held, s.dict, s.whole, s.echo = false, false, false, false, false
	if s.stopped { // "Orbit, stop" was heard over Orbit's voice and acted on: the rest is that voice
		s.stopped = false
		return
	}
	waiting := s.waiting()
	asking := s.asking()
	if quiet-from < minStretch && !s.wake && !waiting && !asking && !s.Thorough {
		if whole && s.askTill == 0 { // a cough in the follow-up window: nothing was asked
			s.live("")
		}
		return
	}
	text, err := s.Engine.Transcribe(s.clip(from, to))
	if err != nil {
		s.live("")
		return
	}
	if echo && !Parse(text, s.Aliases).Wake { // most likely Orbit's own voice: nothing for Orbit, but "Orbit, stop" in it
		if !s.stopOver(text) {
			s.live("")
		}
		return
	}
	// a command that ended the stretch: only the newest midWindow is read for it, as while it went on (a command said
	// earlier that those readings never confirmed doesn't run seconds later), and only when the whole reading has one
	// somewhere; after a command ran, only what came after. Once one ran, the stretch is done.
	if mid && (s.midFrom > from || !Parse(text, s.Aliases).Wake) {
		switch w := max(from, s.midFrom, to-midWindow); {
		case w == from:
			s.midRead(text, false, true)
		case to-w >= midLeast && (s.midFrom > from || len(s.midFind(text)) > 0):
			if t, err := s.Engine.Transcribe(s.clip(w, to)); err == nil {
				s.midRead(t, false, true)
			}
		}
		if s.midFrom > from {
			return
		}
	}
	if asking && !Parse(text, s.Aliases).Wake && !s.wakeIn(text) { // an answer; "Orbit, …" is a new command instead
		spoke()
		if s.Answer != nil {
			s.Answer(text)
		}
		return
	}
	if q, ok := s.asked(text, dict, whole, waiting); ok {
		if !dict { // the prefix only showed in this reading (the listener fell behind): hold it open like any question
			s.speaking, s.dict, s.held, s.heldAt, s.wake = true, true, true, s.now, true
			if s.AskStart != nil {
				s.AskStart()
			}
			s.dictating(q)
			return
		}
		if s.Question != nil { // in the user's languages, its own audio only
			if t, ok := s.questionRead(from, to, whole, waiting); ok {
				text, q = t, t
			}
		} else if len(Words(q)) > 0 { // the question as Final reads it
			if t, ok := s.final(from, to); ok {
				if fq, ok := s.asked(t, dict, whole, waiting); ok && len(Words(fq)) > 0 {
					text, q = t, fq
				}
			}
		}
		if s.Heard != nil {
			s.Heard([]string{text})
		}
		spoke()
		s.waitTill, s.askTill = 0, 0
		if !HasWords(q) { // only "Orbit, ask Claude": the question follows
			s.askTill, s.waitAt = s.now+askWaitFor, s.now
			s.dictating("")
			return
		}
		s.shown = false // the answer takes the island over
		s.Asked(q)
		return
	}
	best := s.weigh(text)
	all := []string{text}
	orbit := best.wake || s.wake || waiting || nearWake(text)
	var light []string // Engine's reading, when Final's took its place: it still counts when the clip is read again
	if orbit && !s.Thorough {
		// Final's reading stands unless it lost what makes the stretch a command, or Engine's is a sure one and it isn't
		if t, ok := s.final(from, to); ok {
			if f := s.weigh(t); (f.orbit(waiting) || !best.orbit(waiting)) && (f.sure || !best.sure) {
				light, best = []string{text}, f
				all = append(all, t)
			}
		}
	}
	again := s.Thorough || !best.sure && orbit
	if again && to-from <= voteMax {
		more := light
		if s.partial != "" && to-s.partAt <= lastCovers {
			more = append(more, s.partial)
		}
		for _, c := range [][]float32{s.clip(from, to-tailCut), s.clip(from+headCut, to)} {
			if t, err := s.Engine.Transcribe(c); err == nil {
				more = append(more, t)
			}
		}
		for i, t := range more {
			if i >= len(light) {
				all = append(all, t)
			}
			if r := s.weigh(t); r.better(best, waiting) {
				best = r
			}
		}
	}
	if s.Heard != nil {
		i := 0
		for j, t := range all {
			if t == best.text {
				i = j
				break
			}
		}
		all[0], all[i] = all[i], all[0]
		s.Heard(all)
	}
	switch {
	case len(best.cmds) > 0 && (best.wake || waiting):
		spoke()
		s.waitTill, s.askTill, s.shown = 0, 0, false // the result takes the island over
		if s.Said != nil {
			rests := make([]string, len(best.cmds))
			for i, c := range best.cmds {
				rests[i] = c.Rest
			}
			s.Said(Said{Heard: Parsed{Wake: true, Commands: rests}.Show(), Commands: best.cmds})
		}
	case best.wake: // only "Orbit": the command follows
		spoke()
		s.waitTill, s.waitAt, s.askTill = s.now+waitFor, s.now, 0
		s.live("Orbit")
	case waiting: // something that isn't words: keep waiting
	default:
		s.live("")
	}
}
