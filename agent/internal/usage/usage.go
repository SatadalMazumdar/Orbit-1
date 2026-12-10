// SPDX-License-Identifier: GPL-3.0-or-later

// Package usage counts what Orbit spends, per day (PROTOCOL 49.21): how many meetings and their minutes, the speech
// models' readings (the sound they read and the compute it took them), Claude Code's calls (the time waited, how
// they failed, and the tokens and price Claude Code reports) and dictations. It is for deciding whether a model run
// on this PC or one paid for per use is the better deal, and it holds numbers and known names only: never a word, a
// name, a title, a path or a window's name. One small file in Orbit's data folder (usage.json, owner-only), written
// at most once a minute and when Orbit stops; days older than KeepDays go. It isn't synced and never leaves the PC
// by itself: an AI reads it through Orbit's MCP (the usage tool), the owner's session through GET /api/usage, and
// the log gets one line a day.
//
// Counting never gets in the way of what is counted: every method is safe on a nil Store, takes a lock for a few
// map updates, and a full disk or a bad file only loses the counts (one log line says so).
package usage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const (
	// FileVersion is the file's shape.
	FileVersion = 1
	// KeepDays is how many days back are kept (and the most a report covers).
	KeepDays = 400
	// SaveEvery is how often the file is written at most (Tick).
	SaveEvery = time.Minute
	// dayKey is how a day is named: this PC's date.
	dayKey = "2006-01-02"
)

// The uses of a speech model.
const (
	UseCommands  = "commands"  // what's said to Orbit, questions for Claude included
	UseShortcut  = "shortcut"  // the shortcut's voice (the launcher)
	UseDictation = "dictation" // Dictation
	UseMeeting   = "meeting"   // a meeting, as it goes
	UseAfter     = "after"     // the stretches a meeting skipped, read after it
	UseAgain     = "again"     // Read again: a recorded meeting read again from its sound
)

// The uses of Claude.
const (
	ClaudeAsk            = "ask"             // Ask Claude, spoken
	ClaudeChat           = "chat"            // a question typed in the chat
	ClaudeMeeting        = "meeting"         // a question in a meeting
	ClaudeMeetingAhead   = "meeting-ahead"   // a meeting's words sent ahead of a question (the silent turn)
	ClaudeNotes          = "notes"           // a meeting's notes
	ClaudeCleanup        = "cleanup"         // Dictation's cleanup
	ClaudeFallback       = "fallback"        // the fallback's routing: what Orbit didn't know
	ClaudeFallbackAnswer = "fallback-answer" // a sentence Orbit didn't know, answered by Claude
)

// How a call to Claude failed.
const (
	FailLimit   = "limit"   // a usage or rate limit
	FailTimeout = "timeout" // no answer in time
	FailOther   = "other"
)

// ModelOther stands for a name that isn't one Orbit knows; ModelUnknown for a call whose model wasn't reported;
// ModelFromLog for what the one-time import found in the log (which doesn't say the model).
const (
	ModelOther   = "other"
	ModelUnknown = "unknown"
	ModelFromLog = "from-log"
)

var (
	speechUses = map[string]bool{UseCommands: true, UseShortcut: true, UseDictation: true, UseMeeting: true, UseAfter: true,
		UseAgain: true}
	claudeUses = map[string]bool{ClaudeAsk: true, ClaudeChat: true, ClaudeMeeting: true, ClaudeMeetingAhead: true,
		ClaudeNotes: true, ClaudeCleanup: true, ClaudeFallback: true, ClaudeFallbackAnswer: true}
	failKinds = map[string]bool{FailLimit: true, FailTimeout: true, FailOther: true}
	// a Claude model's name as Claude Code reports it ("claude-opus-4-5-20251101", "claude-sonnet-4-5[1m]", a cloud
	// provider's "us.anthropic.claude-…-v1:0") or an alias
	claudeModelRe = regexp.MustCompile(`^([a-z0-9.\-]{0,40}claude-[a-z0-9.\-:]{1,60}(\[1m\])?|opus|sonnet|haiku|fable|default)$`)
)

// Logf is where the package's few lines go (the log; a variable for tests).
var Logf = log.Printf

// File is the file's shape.
type File struct {
	Version  int             `json:"version"`
	Imported bool            `json:"imported"`       // the one-time import from the log ran (whatever it found)
	Said     string          `json:"said,omitempty"` // the last day the log's daily line was written for
	Days     map[string]*Day `json:"days"`           // by this PC's date (YYYY-MM-DD)
}

// Day is one day's counts. A meeting counts on the day it ended; everything else when it happened.
type Day struct {
	FromLog   bool                          `json:"fromLog,omitempty"` // some of it came from the one-time import
	Meetings  Meetings                      `json:"meetings"`
	Speech    map[string]*SpeechModel       `json:"speech,omitempty"` // by speech model
	Claude    map[string]map[string]*Claude `json:"claude,omitempty"` // by use, then by Claude's model
	Dictation Dictation                     `json:"dictation"`
}

// Meetings are the day's meetings.
type Meetings struct {
	Count       int     `json:"count"`
	ByItself    int     `json:"byItself"`    // started by itself for a call
	ByHand      int     `json:"byHand"`      // started by hand (a command, the island, the API)
	ListenedSec float64 `json:"listenedSec"` // from start to end, less the pauses
	PausedSec   float64 `json:"pausedSec"`
	Recorded    int     `json:"recorded"`    // how many were recorded
	RecordedSec float64 `json:"recordedSec"` // the recordings' length (pauses are left out of them)
	FromLog     int     `json:"fromLog,omitempty"`
}

// SpeechModel is one speech model's day: its loads and its readings by use.
type SpeechModel struct {
	Loads   int                `json:"loads"`
	LoadSec float64            `json:"loadSec"`
	Uses    map[string]*Speech `json:"uses,omitempty"`
}

// Speech is one model's readings for one use. Sound is what it was given to read (the light model reads the words
// as they're said again and again, so its sound is more than what was said); compute is the time inside the
// recogniser (wall time: on a busy PC that is more than the processor's own).
type Speech struct {
	Readings   int     `json:"readings"`
	SoundSec   float64 `json:"soundSec"`
	ComputeSec float64 `json:"computeSec"`
	TooSlow    int     `json:"tooSlow,omitempty"` // its reading came too late: the light model's was used
	// a meeting: the stretches it fell behind on (skipped as it went) and their sound; of all it skipped and still
	// had waiting when it ended, those kept to read after it and those never read
	Behind       int     `json:"behind,omitempty"`
	BehindSec    float64 `json:"behindSec,omitempty"`
	LeftForAfter int     `json:"leftForAfter,omitempty"`
	// after: the stretches read; meeting and after: the stretches never read
	ReadAfter int `json:"readAfter,omitempty"`
	NeverRead int `json:"neverRead,omitempty"`
}

// Claude is one use's calls with one model.
type Claude struct {
	Calls     int            `json:"calls"`
	WaitSec   float64        `json:"waitSec"`             // from the question to the answer (or the failure)
	Cancelled int            `json:"cancelled,omitempty"` // given up by Orbit or the owner (a new question, "stop")
	Failures  map[string]int `json:"failures,omitempty"`  // by kind: limit, timeout, other
	// what Claude Code reported for the calls that said (Reported of them): tokens, and its estimate of the price in
	// US dollars (not a bill: with a subscription nothing is charged per call)
	Reported   int     `json:"reported"`
	TokensIn   int64   `json:"tokensIn"` // input not read from the cache
	CacheRead  int64   `json:"cacheReadTokens"`
	CacheWrite int64   `json:"cacheWriteTokens"`
	TokensOut  int64   `json:"tokensOut"`
	CostUSD    float64 `json:"costUSD"`
}

// Dictation is the day's dictations.
type Dictation struct {
	Count     int     `json:"count"`
	SpokenSec float64 `json:"spokenSec"` // from the press to the stop
	Chars     int     `json:"chars"`     // characters typed
}

// Store is the counts in memory and their file.
type Store struct {
	mu     sync.Mutex
	path   string
	now    func() time.Time
	f      File
	dirty  bool
	saved  time.Time
	known  map[string]bool // the speech models' names
	failed bool            // the last write failed (said once)
	opened time.Time
	closed bool // Orbit is stopping: what's counted now is written at once
}

// Open reads the file at path (a missing or bad one: the counts start again; a bad one says so in the log). now is
// the clock (its location is the time zone days follow); speech are the speech models' names (others count as
// ModelOther).
func Open(path string, now func() time.Time, speech []string) *Store {
	s := &Store{path: path, now: now, known: map[string]bool{}}
	for _, m := range speech {
		s.known[m] = true
	}
	s.opened = now()
	s.saved = s.opened
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		Logf("usage: couldn't read the counts: %v", reason(err))
	default:
		var f File
		if err := json.Unmarshal(b, &f); err != nil || f.Version != FileVersion {
			Logf("usage: the counts file was unreadable: counting starts again")
			s.dirty = true // replaced at the next save
		} else {
			s.f = f
		}
	}
	if s.f.Days == nil {
		s.f.Days = map[string]*Day{}
	}
	s.f.Version = FileVersion
	s.prune()
	return s
}

// reason is an error without the path it may name.
func reason(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// add changes today's counts (s.mu held by it). A bug here loses the count, never the caller's work.
func (s *Store) add(f func(d *Day)) {
	if s == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			Logf("usage: a count was lost: %v", r)
		}
	}()
	closed := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		k := s.now().Format(dayKey)
		d := s.f.Days[k]
		if d == nil {
			d = &Day{}
			s.f.Days[k] = d
		}
		f(d)
		s.dirty = true
		return s.closed
	}()
	if closed { // a meeting that ends as Orbit stops
		s.Save()
	}
}

// Close writes the counts (Orbit stopping); what's counted after it is written at once.
func (s *Store) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.Save()
}

// speechName is a speech model's name as counted.
func (s *Store) speechName(m string) string {
	if s.known[m] {
		return m
	}
	return ModelOther
}

// ClaudeModel is a Claude model's name as counted: one Claude Code reports, or an alias; else ModelOther ("":
// ModelUnknown).
func ClaudeModel(m string) string {
	switch {
	case m == "":
		return ModelUnknown
	case m == ModelUnknown || m == ModelFromLog || len(m) <= 110 && claudeModelRe.MatchString(m):
		return m
	}
	return ModelOther
}

func known(set map[string]bool, k string) string {
	if set[k] {
		return k
	}
	return ModelOther
}

// speechAt is model m's counts for use (d's).
func (s *Store) speechAt(d *Day, m, use string) (*SpeechModel, *Speech) {
	if d.Speech == nil {
		d.Speech = map[string]*SpeechModel{}
	}
	m = s.speechName(m)
	sm := d.Speech[m]
	if sm == nil {
		sm = &SpeechModel{}
		d.Speech[m] = sm
	}
	if use == "" {
		return sm, nil
	}
	if sm.Uses == nil {
		sm.Uses = map[string]*Speech{}
	}
	use = known(speechUses, use)
	sp := sm.Uses[use]
	if sp == nil {
		sp = &Speech{}
		sm.Uses[use] = sp
	}
	return sm, sp
}

func claudeAt(d *Day, use, model string) *Claude {
	if d.Claude == nil {
		d.Claude = map[string]map[string]*Claude{}
	}
	use = known(claudeUses, use)
	byModel := d.Claude[use]
	if byModel == nil {
		byModel = map[string]*Claude{}
		d.Claude[use] = byModel
	}
	model = ClaudeModel(model)
	c := byModel[model]
	if c == nil {
		c = &Claude{}
		byModel[model] = c
	}
	return c
}

func secs(d time.Duration) float64 { return max(0, d.Seconds()) }

// Read counts one reading of model for use: sound of the given length, compute the time inside the recogniser.
func (s *Store) Read(model, use string, sound, compute time.Duration) {
	s.add(func(d *Day) {
		_, sp := s.speechAt(d, model, use)
		sp.Readings++
		sp.SoundSec += secs(sound)
		sp.ComputeSec += secs(compute)
	})
}

// TooSlow counts a reading of model for use that came too late: the light model's was used.
func (s *Store) TooSlow(model, use string) {
	s.add(func(d *Day) {
		_, sp := s.speechAt(d, model, use)
		sp.TooSlow++
	})
}

// Loaded counts a load of model that took took.
func (s *Store) Loaded(model string, took time.Duration) {
	s.add(func(d *Day) {
		sm, _ := s.speechAt(d, model, "")
		sm.Loads++
		sm.LoadSec += secs(took)
	})
}

// MeetingEnd is a meeting that ended.
type MeetingEnd struct {
	ByItself bool          // started by itself for a call
	Listened time.Duration // start to end, less the pauses
	Paused   time.Duration
	Recorded time.Duration // its recording's length (0: not recorded)
	Model    string        // the speech model that read it
	// the stretches it fell behind on (and their sound), those of them (and of the ones still waiting at the end)
	// left for after it, and those never read
	Behind       int
	BehindSound  time.Duration
	LeftForAfter int
	NeverRead    int
}

// Meeting counts a meeting that ended.
func (s *Store) Meeting(m MeetingEnd) {
	s.add(func(d *Day) {
		mt := &d.Meetings
		mt.Count++
		if m.ByItself {
			mt.ByItself++
		} else {
			mt.ByHand++
		}
		mt.ListenedSec += secs(m.Listened)
		mt.PausedSec += secs(m.Paused)
		if m.Recorded > 0 {
			mt.Recorded++
			mt.RecordedSec += secs(m.Recorded)
		}
		if m.Behind > 0 || m.LeftForAfter > 0 || m.NeverRead > 0 {
			_, sp := s.speechAt(d, m.Model, UseMeeting)
			sp.Behind += max(0, m.Behind)
			sp.BehindSec += secs(m.BehindSound)
			sp.LeftForAfter += max(0, m.LeftForAfter)
			sp.NeverRead += max(0, m.NeverRead)
		}
	})
}

// After counts a pass over what a meeting skipped, read with model after it: read stretches read, never left unread
// (it was stopped, ran out of time, or they weren't in the recording).
func (s *Store) After(model string, read, never int) {
	s.add(func(d *Day) {
		_, sp := s.speechAt(d, model, UseAfter)
		sp.ReadAfter += max(0, read)
		sp.NeverRead += max(0, never)
	})
}

// ClaudeCall is one call to Claude.
type ClaudeCall struct {
	Model     string // the model that answered (the one Claude Code reports most of the cost for; "": not reported)
	Wait      time.Duration
	Cancelled bool
	Fail      string // "", or how it failed: FailLimit, FailTimeout, FailOther
	// what Claude Code reported for it, by model (nil: nothing)
	Spend map[string]Tokens
}

// Tokens are one model's part of a call.
type Tokens struct {
	In, Out, CacheRead, CacheWrite int64
	CostUSD                        float64
}

// Claude counts a call to Claude for use.
func (s *Store) Claude(use string, c ClaudeCall) {
	s.add(func(d *Day) {
		e := claudeAt(d, use, c.Model)
		e.Calls++
		e.WaitSec += secs(c.Wait)
		switch {
		case c.Cancelled:
			e.Cancelled++
		case c.Fail != "":
			if e.Failures == nil {
				e.Failures = map[string]int{}
			}
			e.Failures[known(failKinds, c.Fail)]++
		}
		if c.Spend != nil {
			e.Reported++
		}
		for m, t := range c.Spend {
			x := claudeAt(d, use, m)
			x.TokensIn += max(0, t.In)
			x.TokensOut += max(0, t.Out)
			x.CacheRead += max(0, t.CacheRead)
			x.CacheWrite += max(0, t.CacheWrite)
			x.CostUSD += max(0, t.CostUSD)
		}
	})
}

// Dictated counts a dictation that was spoken for spoken.
func (s *Store) Dictated(spoken time.Duration) {
	s.add(func(d *Day) {
		d.Dictation.Count++
		d.Dictation.SpokenSec += secs(spoken)
	})
}

// Typed counts characters Dictation typed.
func (s *Store) Typed(chars int) {
	s.add(func(d *Day) { d.Dictation.Chars += max(0, chars) })
}

// prune drops the days older than KeepDays (s.mu held, or not shared yet).
func (s *Store) prune() {
	oldest := s.now().AddDate(0, 0, -KeepDays).Format(dayKey)
	for k := range s.f.Days {
		if k < oldest {
			delete(s.f.Days, k)
			s.dirty = true
		}
	}
}

// Tick saves the counts when they changed and SaveEvery passed (the caller's minute ticker).
func (s *Store) Tick() {
	if s == nil {
		return
	}
	s.mu.Lock()
	due := s.dirty && s.now().Sub(s.saved) >= SaveEvery-time.Second
	s.mu.Unlock()
	if due {
		s.Save()
	}
}

// Save writes the counts when they changed (Orbit stopping; Tick). A failure loses nothing in memory and is said
// once until a write works again.
func (s *Store) Save() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return
	}
	s.prune()
	b, err := json.Marshal(s.f)
	if err == nil {
		err = writeFile(s.path, b)
	}
	s.saved = s.now()
	if err != nil {
		if !s.failed {
			Logf("usage: couldn't save the counts: %v", reason(err))
		}
		s.failed = true
		return
	}
	s.failed, s.dirty = false, false
}

// writeFile writes b to path through a temporary file beside it, owner-only.
func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Chmod(path, 0o600)
}

// snapshot is a deep copy of the days (s.mu held).
func (s *Store) snapshot() map[string]*Day {
	b, _ := json.Marshal(s.f.Days)
	var out map[string]*Day
	json.Unmarshal(b, &out)
	return out
}
