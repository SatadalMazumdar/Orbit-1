// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"time"
	"unicode/utf8"

	"orbit/internal/platform"
	"orbit/internal/voice"
)

// Typing a dictation, and fixing what was typed (PROTOCOL 49.18, Your words). dictType is the one way a dictation's
// text goes into the app: the person's words first (always, voice_words.go), then Claude's cleanup when it's on
// (which may also report a word corrected out loud), then typing. A typed text is kept, in memory only, for
// dictRecentFor, at most dictRecentMax of them, in the panel beside the island (platform.IslandDictTyped), each with
// Fix: the person corrects it there and Enter saves; Orbit compares before and after (voice.LearnFix) and keeps what
// that teaches, saying "Learned: …" with Undo. Copy puts the fixed text on this PC's clipboard (private, as the Copy
// card does) to paste over what was typed: Orbit never changes the text in the other app, and doesn't watch what the
// person edits there (that would mean reading other apps' text fields).
//
// After a text is typed the sign beside the island stays dictFixSign, a tick, so Fix is a click away; the panel also
// shows the typed ones while the next dictation is spoken.

// The parts tests replace.
var (
	dictRecentFor = 10 * time.Minute // a typed text stays in the panel this long …
	dictFixSign   = 20 * time.Second // … and the sign beside the island this long after the last one
)

const (
	dictRecentMax = 5 // typed texts kept at most
	dictTypedSign = "Typed: click to fix"
	dictNoLesson  = "Nothing to learn from that"
)

// dictFix is the typed texts' part of dictState.
type dictFix struct {
	typed    []dictTyped
	seq      int
	signTill time.Time
	fixing   int        // the one being fixed in the panel (0: none)
	learned  string     // the panel's line: what was learned last ("" none) …
	undo     *wordsUndo // … and how to take it back (nil: there's nothing to)
	noteTill time.Time  // … until then
}

// dictTyped is a dictation's text typed a moment ago.
type dictTyped struct {
	id    int
	text  string
	at    time.Time
	fixed bool
}

// dictType puts a dictation's text (read: as the speech model read it, tidied) into the app in front.
func (v *voiceState) dictType(read string) {
	text := v.wordsApply(read)
	text, learned := v.dictClean(text, read)
	if v.dictDeliver(text) {
		typedCount(text)
		v.dictKeepTyped(text)
		v.dictCopyTyped(text)
	}
	if len(learned) > 0 {
		v.dictLearn(learned, wordsSpoken)
	}
}

// dictCopyTyped puts a typed text on this PC's clipboard too when Dictation's Copy is on, marked private as the Copy
// card does (never synced to other devices or kept in the history).
func (v *voiceState) dictCopyTyped(text string) {
	if !v.s.cfg.Get().Voice.Dictation.Copy || v.s.opt.Demo || text == "" {
		return
	}
	v.s.clip.remember(clipHash(text)) // clipboard sync takes it for Orbit's own write
	if err := v.s.setPrivateClip(text); err != nil {
		logf("dictation: couldn't set the clipboard: %v", err)
	}
}

// dictKeepTyped keeps a typed text for Fix.
func (v *voiceState) dictKeepTyped(text string) {
	now := time.Now()
	v.dict.mu.Lock()
	f := &v.dict.fix
	f.seq++
	f.typed = append(f.typed, dictTyped{id: f.seq, text: text, at: now})
	if n := len(f.typed); n > dictRecentMax {
		f.typed = slices.Delete(f.typed, 0, n-dictRecentMax)
	}
	f.signTill = now.Add(dictFixSign)
	v.dict.mu.Unlock()
	v.dictShown()
	time.AfterFunc(dictFixSign+50*time.Millisecond, v.dictShown) // the sign goes
	time.AfterFunc(dictRecentFor+50*time.Millisecond, v.dictShown)
}

// dictTypedNow are the texts still kept (v.dict.mu held: the older ones go).
func (v *voiceState) dictTypedNow(now time.Time) []dictTyped {
	f := &v.dict.fix
	f.typed = slices.DeleteFunc(f.typed, func(t dictTyped) bool { return now.Sub(t.at) >= dictRecentFor && t.id != f.fixing })
	if !now.Before(f.noteTill) {
		f.learned, f.undo = "", nil
	}
	return f.typed
}

// dictFixPanel fills the panel's Fix part (v.dict.mu held).
func (v *voiceState) dictFixPanel(p *platform.IslandDictPanel, now time.Time) {
	for _, t := range v.dictTypedNow(now) {
		p.Typed = append(p.Typed, platform.IslandDictTyped{ID: t.id, Text: t.text, Fixed: t.fixed})
	}
	p.Learned, p.Undo = v.dict.fix.learned, v.dict.fix.undo != nil
}

// dictFixShows: the panel has something of the Fix part to show (v.dict.mu held).
func (v *voiceState) dictFixShows(now time.Time) bool {
	return len(v.dictTypedNow(now)) > 0 || v.dict.fix.learned != ""
}

// dictFixSigned: the sign stays for the typed texts (v.dict.mu held): one is being fixed, or one was typed a moment ago.
func (v *voiceState) dictFixSigned(now time.Time) bool {
	f := &v.dict.fix
	return f.fixing != 0 || len(v.dictTypedNow(now)) > 0 && now.Before(f.signTill)
}

// dictFixAct is a button of the panel's Fix part (false: act isn't one): Fix, its end (saved or not), Copy, Undo.
func (v *voiceState) dictFixAct(act string) bool {
	name, id, text := platform.DictActOf(act)
	now := time.Now()
	switch name {
	case platform.DictActFix:
		v.dict.mu.Lock()
		if slices.ContainsFunc(v.dict.fix.typed, func(t dictTyped) bool { return t.id == id }) {
			v.dict.fix.fixing = id
		}
		v.dict.mu.Unlock()
	case platform.DictActFixOff:
		v.dict.mu.Lock()
		v.dict.fix.fixing = 0
		v.dict.fix.signTill = now.Add(dictFixSign)
		v.dict.mu.Unlock()
		time.AfterFunc(dictFixSign+50*time.Millisecond, v.dictShown)
	case platform.DictActFixed:
		v.dictFixed(id, text, now)
	case platform.DictActCopy:
		v.dict.mu.Lock()
		i := slices.IndexFunc(v.dict.fix.typed, func(t dictTyped) bool { return t.id == id })
		copyText := ""
		if i >= 0 {
			copyText = v.dict.fix.typed[i].text
		}
		v.dict.mu.Unlock()
		if copyText != "" && !v.s.opt.Demo {
			v.s.clip.remember(clipHash(copyText)) // clipboard sync takes it for Orbit's own write
			if err := v.s.setPrivateClip(copyText); err != nil {
				logf("dictation: couldn't set the clipboard: %v", err)
			}
		}
	case platform.DictActUndo:
		v.dict.mu.Lock()
		u := v.dict.fix.undo
		v.dict.fix.learned, v.dict.fix.undo = "", nil
		v.dict.mu.Unlock()
		v.wordsTakeBack(u)
	default:
		return false
	}
	v.dictShown()
	return true
}

// dictFixed takes a fix of the typed text id: the text is now the fix, and what it teaches is kept.
func (v *voiceState) dictFixed(id int, after string, now time.Time) {
	v.dict.mu.Lock()
	v.dict.fix.fixing = 0
	v.dict.fix.signTill = now.Add(dictFixSign)
	i := slices.IndexFunc(v.dict.fix.typed, func(t dictTyped) bool { return t.id == id })
	before := ""
	if i >= 0 {
		before = v.dict.fix.typed[i].text
	}
	ok := i >= 0 && after != "" && utf8.RuneCountInString(after) <= 2000 && after != voiceTrim(before)
	if ok {
		v.dict.fix.typed[i].text, v.dict.fix.typed[i].fixed = after+" ", true
	}
	v.dict.mu.Unlock()
	time.AfterFunc(dictFixSign+50*time.Millisecond, v.dictShown)
	if !ok {
		return
	}
	if lesson := voice.LearnFix(before, after); len(lesson) > 0 {
		v.dictLearn(lesson, wordsFixed)
		return
	}
	v.dictNote(dictNoLesson, nil)
}

// dictLearn keeps what a fix or a spoken correction taught, and says so in the panel with Undo (a spoken one on the
// island too: the panel may be shut).
func (v *voiceState) dictLearn(fixes []voice.WordFix, how string) {
	kept, u := v.wordsLearn(fixes, how)
	if len(kept) == 0 {
		if how == wordsFixed {
			v.dictNote(dictNoLesson, nil)
		}
		return
	}
	note := "Learned: " + wordsNote(kept)
	v.dictNote(note, u)
	if how == wordsSpoken {
		v.dictSay(note, "")
	}
}

// dictNote is the panel's Learned line, for dictRecentFor (u: Undo takes it back; nil: no Undo).
func (v *voiceState) dictNote(note string, u *wordsUndo) {
	v.dict.mu.Lock()
	v.dict.fix.learned, v.dict.fix.undo, v.dict.fix.noteTill = note, u, time.Now().Add(dictRecentFor)
	v.dict.mu.Unlock()
	v.dictShown()
}

// voiceTrim is text without the space Tidy puts after it.
func voiceTrim(text string) string {
	for len(text) > 0 && (text[len(text)-1] == ' ' || text[len(text)-1] == '\n') {
		text = text[:len(text)-1]
	}
	return text
}
