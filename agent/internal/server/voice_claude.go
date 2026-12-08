// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/platform"
)

// Asking Claude by voice (PROTOCOL 49.7): "Orbit, ask Claude …" is dictation (voice.Session); the
// question, as text, goes to Claude Code running headless on this PC (claudecode), and the answer streams onto the
// island's answer card. One Claude Code process is one conversation: it starts as soon as "ask Claude" is heard,
// stays for follow-ups (asked without "Orbit" for a few seconds after an answer, with config voice.claude.followUp),
// and ends after claudeIdle without a question, when asking (or voice) is turned off and when Orbit stops. Nothing
// here ever runs on the listening loop: the listener only hands questions over. While a meeting is on (PROTOCOL 49.8,
// voice_meeting.go) answers are silent, nothing is asked without "Orbit", and questions go to the meeting's own
// session (meet_session.go) instead.

const (
	claudeCardID    = "voice-claude"
	claudeShowEvery = 150 * time.Millisecond // a streaming answer's card changes at most this often
	claudeErrShow   = 4 * time.Second
	claudeRecentMax = 200 // runes of an answer kept in the recent list
	claudeCheckOK   = 10 * time.Minute
	claudeCheckNone = 30 * time.Second
	claudePillFor   = 5 * time.Minute // "Claude is thinking…" stays until the answer (or its error) replaces it
)

// Times of an answer (variables for tests).
var (
	claudeIdle      = 5 * time.Minute  // a conversation ends after this long without a question
	claudeFollowFor = 8 * time.Second  // the follow-up window after an answer
	claudeStay      = 20 * time.Second // an answer stays this long after it's done; a long one longer
	claudeStayMax   = time.Minute
	claudeRecheck   = time.Second // the mouse is on the island when the answer should go: look again then
)

// claudeConv is one Claude Code conversation (claudecode.Proc; a fake in tests).
type claudeConv interface {
	Ask(ctx context.Context, question string, on func(claudecode.Line)) (claudecode.ResultInfo, error)
	Alive() bool
	Close()
}

// The Claude Code backend (variables for tests).
var (
	claudeFind    = claudecode.Find
	claudeVersion = claudecode.Version
	claudeStart   = func(o claudecode.Options) (claudeConv, error) {
		p, err := claudecode.Start(o)
		if err != nil {
			return nil, err
		}
		return p, nil
	}
	claudeDir = func() string { return filepath.Join(platform.DataDir(), "claude") }
)

// claudeState is asking Claude's part of voiceState.
type claudeState struct {
	mu       sync.Mutex
	conv     claudeConv  // the conversation (nil = none)
	noWeb    bool        // conv was started without the web (claudecode.Options.NoWeb): it has had a meeting's words
	idle     *time.Timer // ends it after claudeIdle
	run      *claudeRun  // the question being answered (nil = none)
	runs     int         // questions asked (a run's id)
	follow   time.Time   // a follow-up may come without "Orbit" until then
	answer   string      // the answer on the card ("" = no card)
	card     platform.IslandCard
	hide     *time.Timer    // takes the card away (or ends the follow-up window first)
	startMu  sync.Mutex     // one Start at a time
	answers  sync.WaitGroup // answer goroutines, and their wait for the voice (tests wait for them)
	foundAt  time.Time      // when found / version were checked
	foundOK  bool
	version  string
	pillMine bool // the voice pill says what Claude does ("Claude is thinking…")

	meet *meetSess // the meeting's session (meet_session.go; nil = none)
}

type claudeRun struct {
	id     int
	q      string // the question as shown and logged
	cancel context.CancelFunc
	done   chan struct{} // closed when its answer is over: the next question waits for it (one at a time)
	// send is what goes to Claude, made once its conversation is known (nil: q); a meeting's answer sends the
	// meeting's words, which are never shown in the recent list or logged
	send func(conv claudeConv) string
	// conv is the conversation it goes to (nil: the running one, claudeConvNow): a meeting's session
	conv    func() (claudeConv, error)
	meeting bool          // asked in a meeting: logged without its words
	silent  bool          // never read aloud, and no follow-up window after it (a meeting)
	stay    time.Duration // the done answer stays this long (0: by its length)
}

// claudeOn: asking Claude is turned on.
func (v *voiceState) claudeOn() bool {
	c := v.s.cfg.Get().Voice
	return c.Enabled && c.Claude.Enabled
}

// claudeKey is what needs a new Claude Code process when it changes.
func claudeKey(c config.Voice) string {
	if !c.Enabled || !c.Claude.Enabled {
		return ""
	}
	return c.Claude.Dir + "\x00" + c.Claude.Model + "\x00" + strings.Join(c.Claude.MCP, ",")
}

// claudeOptions is how to start Claude Code now: the program, the folder (checked), the model (Opus unless another is
// chosen), the prompt file
// (written each time: it's tiny, and the data folder may have been cleaned), and the Orbit Notes vault as a folder it
// may also read.
func (v *voiceState) claudeOptions() (claudecode.Options, error) {
	c := v.s.cfg.Get().Voice.Claude
	exe, err := claudeFind()
	if err != nil {
		return claudecode.Options{}, errors.New("Claude Code isn't installed on this PC")
	}
	dir := c.Dir
	if dir == "" {
		if dir, err = os.UserHomeDir(); err != nil {
			return claudecode.Options{}, errors.New("no home folder for Claude")
		}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return claudecode.Options{}, errors.New("Claude's folder isn't there")
	}
	pd := claudeDir()
	prompt := filepath.Join(pd, "prompt.txt")
	if err := os.MkdirAll(pd, 0o700); err != nil {
		return claudecode.Options{}, err
	}
	if err := os.WriteFile(prompt, []byte(claudecode.Prompt), 0o600); err != nil {
		return claudecode.Options{}, err
	}
	o := claudecode.Options{Exe: exe, Dir: dir, Model: c.ModelName(), Prompt: prompt}
	if nd := v.notesDir(); nd != "" && !inDirs(nd, []string{dir}) { // the Orbit Notes vault too, read-only
		o.AddDirs = []string{nd}
	}
	return o, nil
}

// notesDir is the Orbit Notes vault's folder while it's there ("" = none): Claude may read it too, and meeting answers
// look there first (PROTOCOL 49.7, 49.8).
func (v *voiceState) notesDir() string {
	d := v.s.vaultDir()
	if st, err := os.Stat(d); err != nil || !st.IsDir() || !filepath.IsAbs(d) {
		return ""
	}
	return d
}

// claudeConvNow is the conversation's process: the one running, else a new one. noWeb: the question carries a
// meeting's words (other people's): it goes to a conversation without the web, never to one that has it, and a
// conversation that had them never gets the web back (a new one starts for the next plain question).
func (v *voiceState) claudeConvNow(noWeb bool) (claudeConv, error) {
	c := &v.claude
	c.startMu.Lock()
	defer c.startMu.Unlock()
	c.mu.Lock()
	conv, convNoWeb := c.conv, c.noWeb
	c.mu.Unlock()
	if conv != nil && conv.Alive() && convNoWeb == noWeb {
		return conv, nil
	}
	o, err := v.claudeOptions()
	if err != nil {
		return nil, err
	}
	o.NoWeb = noWeb
	conv, err = claudeStart(o)
	if err != nil {
		return nil, errors.New("couldn't start Claude Code: " + err.Error())
	}
	c.mu.Lock()
	old := c.conv
	c.conv, c.noWeb = conv, noWeb
	c.mu.Unlock()
	if old != nil {
		old.Close()
	}
	v.claudeIdleFrom()
	return conv, nil
}

// claudeIdleFrom (re)starts the idle countdown: the conversation ends claudeIdle from now unless asked again.
func (v *voiceState) claudeIdleFrom() {
	c := &v.claude
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idle != nil {
		c.idle.Stop()
	}
	c.idle = time.AfterFunc(claudeIdle, func() {
		c.mu.Lock()
		conv := c.conv
		if c.run != nil || conv == nil {
			c.mu.Unlock()
			return // answering: the answer's end starts it again
		}
		c.conv = nil
		c.mu.Unlock()
		conv.Close()
		v.talkClose() // the voice's memory too (the natural voice: about 240 MB); "ask Claude" loads it again
	})
}

// claudeWarm starts Claude Code while the question is still being said ("ask Claude" was just heard): it takes a
// few seconds to get ready. From the listener: never waits.
func (v *voiceState) claudeWarm() {
	if !v.claudeOn() {
		return
	}
	if r := v.meetNow(); r != nil { // during a meeting the question goes to its session (meetQuestion), silently
		v.claude.answers.Add(1)
		go func() {
			defer v.claude.answers.Done()
			v.meetSessGet(r)
		}()
		return
	}
	go v.claudeConvNow(false)
	go v.talkWarm()
}

// claudeBusy reports whether a question is being answered.
func (v *voiceState) claudeBusy() bool {
	v.claude.mu.Lock()
	defer v.claude.mu.Unlock()
	return v.claude.run != nil
}

// claudeFollowing reports whether a question may come without "Orbit" now (the follow-up window).
func (v *voiceState) claudeFollowing() bool {
	if v.meetOn() { // others are talking: never a question without "Orbit"
		return false
	}
	c := &v.claude
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.follow)
}

// claudeAsk asks Claude a question (from the listener: it only hands it over). While a meeting is on, the meeting so
// far goes with it and the answer is silent (meetQuestion).
func (v *voiceState) claudeAsk(q string) { v.claudeStart(v.meetQuestion(q)) }

// claudeStart asks r (its q, send, silent and stay set). A question asked while another is answered replaces it, and
// the last answer's card goes (its "Listening…" would be wrong from now on).
func (v *voiceState) claudeStart(r *claudeRun) {
	v.mu.Lock()
	training := v.training > 0
	v.shown = "" // the answer takes the island over
	v.mu.Unlock()
	if training || !v.claudeOn() {
		return
	}
	c := &v.claude
	c.mu.Lock()
	prev := c.run
	if prev != nil {
		prev.cancel()
	}
	c.runs++
	ctx, cancel := context.WithCancel(context.Background())
	r.id, r.cancel, r.done = c.runs, cancel, make(chan struct{})
	c.run, c.follow = r, time.Time{}
	card := c.card.ID != ""
	c.answer, c.card = "", platform.IslandCard{}
	if c.hide != nil {
		c.hide.Stop()
		c.hide = nil
	}
	c.mu.Unlock()
	v.talkStop() // the last answer, if it's still being read
	if card {
		v.s.HideCard(claudeCardID)
	}
	v.claudePill("Claude is thinking…")
	c.answers.Add(1)
	go func() {
		defer c.answers.Done()
		defer close(r.done)
		if prev != nil { // its process is being ended: this one needs a new one
			<-prev.done
		}
		v.claudeAnswer(ctx, r)
	}()
}

// claudePill shows what Claude is doing on the voice pill, until the answer comes.
func (v *voiceState) claudePill(text string) {
	v.claude.mu.Lock()
	v.claude.pillMine = true
	v.claude.mu.Unlock()
	v.s.ShowCard(platform.IslandCard{ID: voiceCardID, Kind: "info", Icon: "mic", Style: voiceCardStyle, Text: text,
		Accent: "live", Until: time.Now().Add(claudePillFor)}, nil)
}

// claudePillOff takes the pill away if it's still Claude's (not someone's words, said meanwhile).
func (v *voiceState) claudePillOff() {
	c := &v.claude
	c.mu.Lock()
	mine := c.pillMine
	c.pillMine = false
	c.mu.Unlock()
	v.mu.Lock()
	ours := v.shown == ""
	v.mu.Unlock()
	if mine && ours {
		v.s.HideCard(voiceCardID)
	}
}

// current reports whether r is still the question being answered.
func (v *voiceState) current(r *claudeRun) bool {
	v.claude.mu.Lock()
	defer v.claude.mu.Unlock()
	return v.claude.run == r
}

// claudeAnswer gets r's answer onto the island, then keeps it there a while (off the listening loop).
func (v *voiceState) claudeAnswer(ctx context.Context, r *claudeRun) {
	defer r.cancel()
	started := time.Now()
	var conv claudeConv
	var err error
	if r.conv != nil {
		conv, err = r.conv()
	} else {
		conv, err = v.claudeConvNow(r.send != nil) // send: the run carries other people's words
	}
	if ctx.Err() != nil {
		v.claudeLog(r, "cancelled")
		return
	}
	if err != nil {
		v.claudeFailed(r, err)
		return
	}
	var text strings.Builder
	var shownAt time.Time
	status, toolRan := "", false
	say := sentences{emit: func(s string) { // read aloud as each sentence is done (voice_speak.go)
		if ctx.Err() == nil && !r.silent {
			v.talkSay(r, s)
		}
	}}
	show := func(force bool) {
		if !force && time.Since(shownAt) < claudeShowEvery || !v.current(r) {
			return
		}
		shownAt = time.Now()
		t := claudeClean(text.String())
		if t == "" { // nothing said yet: what Claude does is on the pill
			if status != "" {
				v.claudePill(status)
			}
			return
		}
		v.claudePillOff()
		v.claudeCard(t, true, status, false)
	}
	q := r.q
	if r.send != nil {
		q = r.send(conv)
	}
	res, err := conv.Ask(ctx, q, func(l claudecode.Line) {
		switch l.Kind {
		case claudecode.Message:
			if toolRan { // what came before the tool was a preamble ("Let me check."): the answer starts again
				text.Reset()
				toolRan = false
			}
		case claudecode.Tool:
			status, toolRan = claudecode.ToolStatus(l.Tool), true
			say.flush()
			show(true)
		case claudecode.Text:
			text.WriteString(l.Text)
			say.add(l.Text)
			if status != "" {
				status = ""
				show(true)
			} else {
				show(false)
			}
		}
	})
	v.claudeIdleFrom()
	if ctx.Err() != nil { // cancelled ("Orbit, stop", Close) or another question took over: whoever did it showed so
		v.claudeLog(r, "cancelled")
		return
	}
	if err == nil && res.IsError {
		err = errors.New("Claude: " + nonEmpty(strings.TrimSpace(res.Text), "something went wrong"))
	}
	if err != nil {
		v.claudeFailed(r, err)
		return
	}
	answer := claudeClean(nonEmpty(res.Text, text.String()))
	if answer == "" {
		v.claudeFailed(r, errors.New("Claude had no answer"))
		return
	}
	say.flush()
	v.claudeDone(r, answer, time.Since(started))
}

// claudeDone shows a finished answer from its start, then (once it has been read aloud) opens the follow-up window
// and keeps the card for a while.
func (v *voiceState) claudeDone(r *claudeRun, answer string, took time.Duration) {
	c := &v.claude
	c.mu.Lock()
	if c.run != r {
		c.mu.Unlock()
		return
	}
	c.run = nil
	c.mu.Unlock()
	v.claudePillOff()
	v.remember(voiceHeard{Heard: r.q, Intent: "claude", Result: voiceClipN(answer, claudeRecentMax), OK: true, At: v.s.now()})
	v.claudeLog(r, "answered in "+took.Round(100*time.Millisecond).String())
	stay := min(claudeStay+time.Duration(len([]rune(answer))/40)*time.Second, claudeStayMax)
	if r.stay > 0 {
		stay = r.stay
	}
	follow := v.s.cfg.Get().Voice.Claude.FollowUpOn() && !r.silent
	spoken := v.talkLeft(r)
	if spoken == nil {
		v.claudeListen(answer, stay, follow)
		return
	}
	// still being read: no "Listening…" yet (the microphone would hear the voice); the card waits for it
	v.claudeCard(answer, false, "", false)
	c.answers.Add(1)
	go func() {
		defer c.answers.Done()
		select {
		case <-spoken:
		case <-time.After(talkWait):
		}
		c.mu.Lock()
		same := c.answer == answer && c.run == nil // not closed, stopped or replaced meanwhile
		c.mu.Unlock()
		if same {
			v.claudeListen(answer, stay, follow)
		}
	}()
}

// claudeListen opens the follow-up window under a done answer (follow) and keeps the card stay long.
func (v *voiceState) claudeListen(answer string, stay time.Duration, follow bool) {
	c := &v.claude
	if follow {
		c.mu.Lock()
		c.follow = time.Now().Add(claudeFollowFor)
		c.mu.Unlock()
	}
	v.claudeCard(answer, false, "", follow)
	if follow {
		v.claudeLater(claudeFollowFor, func() { v.claudeFollowEnd(answer, stay-claudeFollowFor) })
	} else {
		v.claudeLater(stay, func() { v.claudeExpire(answer) })
	}
}

// claudeFollowEnd: the follow-up window closed with answer still on the card; it stays left more.
func (v *voiceState) claudeFollowEnd(answer string, left time.Duration) {
	c := &v.claude
	c.mu.Lock()
	same := c.answer == answer && c.run == nil
	c.mu.Unlock()
	if !same {
		return
	}
	v.claudeCard(answer, false, "", false)
	v.claudeLater(max(left, time.Second), func() { v.claudeExpire(answer) })
}

// claudeExpire takes answer's card away, unless the mouse is on the island (being read: look again soon).
func (v *voiceState) claudeExpire(answer string) {
	c := &v.claude
	c.mu.Lock()
	same := c.answer == answer && c.run == nil
	c.mu.Unlock()
	if !same {
		return
	}
	if platform.IslandPointerOn() {
		v.claudeLater(claudeRecheck, func() { v.claudeExpire(answer) })
		return
	}
	v.claudeHide()
}

// claudeLater runs f after d (one pending at a time: a newer answer replaces it).
func (v *voiceState) claudeLater(d time.Duration, f func()) {
	c := &v.claude
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hide != nil {
		c.hide.Stop()
	}
	c.hide = time.AfterFunc(d, f)
}

// claudeCard shows the answer card: text (tail: still coming, its newest lines show), a status at the title's
// right, and "Listening…" in the live colour while a follow-up may come.
func (v *voiceState) claudeCard(text string, tail bool, status string, listening bool) {
	card := platform.IslandCard{ID: claudeCardID, Kind: "info", Icon: "message", Title: "Claude", Style: platform.CardStyleAnswer,
		Text: text, Tail: tail, Note: status, Buttons: []platform.IslandButton{{ID: "copy", Label: "Copy"}, {ID: "close", Label: "Close"}}}
	if listening {
		card.Accent, card.Note = "live", "Listening…"
	}
	c := &v.claude
	c.mu.Lock()
	c.answer, c.card = text, card
	c.mu.Unlock()
	v.s.ShowCard(card, v.claudeButton)
}

// claudeButton is a click on the answer card: Copy (the card stays), Close or a dismissal (an answer still coming
// stops).
func (v *voiceState) claudeButton(id string) {
	c := &v.claude
	if id == "copy" {
		c.mu.Lock()
		text, card := c.answer, c.card
		c.mu.Unlock()
		if text != "" && !v.s.opt.Demo {
			if err := v.s.opt.Desktop.SetClipboard(text); err != nil {
				logf("voice: couldn't copy Claude's answer: %v", err)
			}
		}
		if card.ID != "" {
			v.s.ShowCard(card, v.claudeButton) // a click takes a card away: put it back
		}
		return
	}
	v.claudeStop()
}

// claudeStop cancels the question being answered and takes the answer card away ("Orbit, stop", Close). false:
// nothing was going on.
func (v *voiceState) claudeStop() bool {
	c := &v.claude
	c.mu.Lock()
	r := c.run
	up := c.answer != "" || r != nil
	c.run, c.follow = nil, time.Time{}
	c.mu.Unlock()
	v.talkStop()
	if r != nil {
		r.cancel() // its answer logs it
	}
	if up {
		v.claudePillOff()
		v.claudeHide()
	}
	return up
}

// claudeHide takes the answer card away.
func (v *voiceState) claudeHide() {
	c := &v.claude
	c.mu.Lock()
	c.answer, c.card, c.follow = "", platform.IslandCard{}, time.Time{}
	if c.hide != nil {
		c.hide.Stop()
		c.hide = nil
	}
	c.mu.Unlock()
	v.s.HideCard(claudeCardID)
}

// claudeFailed says on the island that r couldn't be answered.
func (v *voiceState) claudeFailed(r *claudeRun, err error) {
	c := &v.claude
	c.mu.Lock()
	if c.run != r {
		c.mu.Unlock()
		return
	}
	c.run = nil
	c.mu.Unlock()
	v.talkStop() // a failed answer says nothing aloud (a preamble may have started)
	msg := err.Error()
	v.claudeLog(r, "failed: "+msg)
	v.remember(voiceHeard{Heard: r.q, Intent: "claude", Result: msg, At: v.s.now()})
	v.claude.mu.Lock()
	v.claude.pillMine = true
	v.claude.mu.Unlock()
	v.mu.Lock()
	v.shown = ""
	v.mu.Unlock()
	v.s.ShowCard(platform.IslandCard{ID: voiceCardID, Kind: "info", Icon: "mic", Style: voiceCardStyle, Text: voiceClipN(msg, 80),
		Accent: "bad", Until: time.Now().Add(claudeErrShow)}, nil)
}

// claudeLog is the one log line of a question (as commands are logged: what was said, and how it went). A meeting's
// questions are logged without words: neither the question nor anything Claude said.
func (v *voiceState) claudeLog(r *claudeRun, how string) {
	if r.meeting {
		if strings.HasPrefix(how, "failed: Claude: ") {
			how = "failed: Claude said it couldn't answer"
		}
		logf("voice: asked Claude in a meeting: %s", how)
		return
	}
	logf("voice: asked Claude %q: %s", r.q, how)
}

// claudeShutdown ends everything: the answer, the card, the conversation (asking turned off, Orbit stopping).
func (v *voiceState) claudeShutdown() {
	v.claudeStop()
	v.claudeEnd()
	v.talkClose()
}

// claudeEnd ends the conversation's process, and a meeting's session (its folder, model or servers changed; shutting
// down).
func (v *voiceState) claudeEnd() {
	v.meetSessEnd()
	c := &v.claude
	c.mu.Lock()
	conv := c.conv
	c.conv = nil
	if c.idle != nil {
		c.idle.Stop()
		c.idle = nil
	}
	c.mu.Unlock()
	if conv != nil {
		conv.Close()
	}
}

// claudeStatus is whether Claude Code is installed, and its version (checked now and then: it runs it).
func (v *voiceState) claudeStatus() (bool, string) {
	c := &v.claude
	c.mu.Lock()
	ok, ver, at := c.foundOK, c.version, c.foundAt
	c.mu.Unlock()
	keep := claudeCheckNone
	if ok {
		keep = claudeCheckOK
	}
	if !at.IsZero() && time.Since(at) < keep {
		return ok, ver
	}
	exe, err := claudeFind()
	ok, ver = err == nil, ""
	if ok {
		ver, _ = claudeVersion(exe)
		ver = strings.TrimSpace(strings.TrimSuffix(ver, "(Claude Code)"))
	}
	c.mu.Lock()
	c.foundOK, c.version, c.foundAt = ok, ver, time.Now()
	c.mu.Unlock()
	return ok, ver
}

// voiceClipN shortens s to n runes.
func voiceClipN(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

var (
	mdMarks  = regexp.MustCompile("\\*\\*|__|`+")
	mdHeads  = regexp.MustCompile(`(?m)^\s{0,3}(#{1,6}|[-*•]|\d+[.)])\s+`)
	mdSpaces = regexp.MustCompile(`\s+`)
)

// claudeClean is an answer for the card: Markdown's marks dropped (asked for plain text, Claude still uses some),
// on one line.
func claudeClean(s string) string {
	s = mdHeads.ReplaceAllString(s, "")
	s = mdMarks.ReplaceAllString(s, "")
	return strings.TrimSpace(mdSpaces.ReplaceAllString(s, " "))
}

// sentences cuts a streaming answer into sentences for emit, in order: at ". ", "! ", "? " or a line break.
type sentences struct {
	buf  string
	emit func(string)
}

func (s *sentences) add(t string) {
	s.buf += t
	for {
		i := strings.IndexFunc(s.buf, func(r rune) bool { return r == '\n' })
		for j := 0; j+1 < len(s.buf); j++ {
			if c := s.buf[j]; (c == '.' || c == '!' || c == '?') && (s.buf[j+1] == ' ' || s.buf[j+1] == '\n') {
				if i < 0 || j < i {
					i = j
				}
				break
			}
		}
		if i < 0 {
			return
		}
		s.out(s.buf[:i+1])
		s.buf = s.buf[i+1:]
	}
}

// flush emits what's left (the answer ended, or a tool runs).
func (s *sentences) flush() {
	s.out(s.buf)
	s.buf = ""
}

func (s *sentences) out(t string) {
	if t = claudeClean(t); t != "" && s.emit != nil {
		s.emit(t)
	}
}
