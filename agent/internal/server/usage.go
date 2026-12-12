// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/usage"
	"orbit/internal/voice"
)

// What Orbit spends, counted per day (PROTOCOL 49.21, internal/usage): meetings' minutes, the speech models' readings
// and the compute they took, Claude's calls, dictations. Numbers and known names only, in usage.json in Orbit's
// data folder; never synced or sent. Each counting point is one line where the thing happens (voice_*.go,
// meet_session.go); this file holds the rest. Read by an AI through Orbit's MCP (GET /api/x/v1/usage: the token
// Orbit's MCP connection already has, the one presence needs, and only on this PC) and by the owner's session
// (GET /api/usage, local: Settings → AI agents → Usage shows Claude's part of it); the log gets one line a day.
//
//	GET /api/usage?days=30&by=total        (local)      the counts and derived figures (usage.Report)
//	GET /api/x/v1/usage?days=30&by=total   (Orbit's MCP connection, on this PC) the same

// The uses, as the counting points name them.
const (
	useCommands     = usage.UseCommands
	useShortcut     = usage.UseShortcut
	useDictation    = usage.UseDictation
	useMeeting      = usage.UseMeeting
	useNotes        = usage.ClaudeNotes
	useMeetingAhead = usage.ClaudeMeetingAhead
)

// usageNow is the counts while Orbit runs (nil: not counting: tests, the demo).
var usageNow atomic.Pointer[usage.Store]

// Where the counts and the log are, and the clock that times what's counted (variables for tests).
var (
	usageClock = time.Now
	usagePath  = func() string { return filepath.Join(platform.DataDir(), "usage.json") }
	usageLogs  = func() []string {
		d := platform.DataDir()
		return []string{filepath.Join(d, "orbit.log.1"), filepath.Join(d, "orbit.log")}
	}
)

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/usage", s.localOnly(s.usageHTTP))
		s.mux.Handle("GET /api/x/v1/usage", s.linkAuth(s.linkUsage))
	})
}

// usageStart opens the counts (Server.Start, not in the demo): the one-time import from the log, the daily line, and
// a save at most once a minute until ctx ends.
func (s *Server) usageStart(ctx context.Context) {
	names := make([]string, 0, len(voice.Models))
	for _, m := range voice.Models {
		names = append(names, m.ID)
	}
	st := usage.Open(usagePath(), usageClock, names)
	usageNow.Store(st)
	go func() {
		st.Import(usageLogs()...)
		st.Daily()
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				st.Tick()
				st.Daily()
			}
		}
	}()
}

// usageSave writes the counts (Orbit stopping); a meeting that ends after it (the listener stops it) is written then.
func usageSave() { usageNow.Load().Close() }

// ---- the API -------------------------------------------------------------------------------------------------------

// usageReport is the report a request asks for (days 1..400, default 30; by day, week or total, the default); false:
// a 400 was written.
func usageReport(w http.ResponseWriter, r *http.Request) (usage.Report, bool) {
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > usage.KeepDays {
			writeErr(w, http.StatusBadRequest, "days is 1 to 400")
			return usage.Report{}, false
		}
		days = n
	}
	by := usage.ByTotal
	switch v := r.URL.Query().Get("by"); v {
	case "", usage.ByTotal:
	case usage.ByDay, usage.ByWeek:
		by = v
	default:
		writeErr(w, http.StatusBadRequest, "by is day, week or total")
		return usage.Report{}, false
	}
	return usageNow.Load().Report(days, by), true
}

func (s *Server) usageHTTP(w http.ResponseWriter, r *http.Request) {
	if rep, ok := usageReport(w, r); ok {
		writeJSON(w, http.StatusOK, rep)
	}
}

// linkUsage is the report for Orbit's MCP on this PC; an agent machine (PROTOCOL 46) gets none: the counts stay here.
func (s *Server) linkUsage(w http.ResponseWriter, r *http.Request) {
	if _, remote := r.Context().Value(remoteAgentKey{}).(config.RemoteAgent); remote {
		writeErr(w, http.StatusForbidden, "usage is read on this PC only")
		return
	}
	s.usageHTTP(w, r)
}

// ---- speech --------------------------------------------------------------------------------------------------------

// speechCount is a speech model's reader that counts each reading: the sound it's given and the time inside it.
// It reads in other languages and with word times when the model does; else as the model alone would (English; no
// word times).
type speechCount struct {
	r     voice.Transcriber
	model string
	use   string
}

// speechCounted is r counted as model for use (r counted already: counted for use instead).
func speechCounted(r voice.Transcriber, model, use string) *speechCount {
	if c, ok := r.(*speechCount); ok {
		r = c.r
	}
	return &speechCount{r: r, model: nonEmpty(model, config.SpeechLight), use: use}
}

// speechUse is the commands' reader t (heavyFinal) counted for use instead (nil stays nil).
func speechUse(t voice.Transcriber, use string) voice.Transcriber {
	if h, ok := t.(heavyCommand); ok {
		h.use = use
		return h
	}
	return t
}

// counted is c's model counted as c says.
func (c heavyCommand) counted() *speechCount {
	return speechCounted(c.eng, c.model, nonEmpty(c.use, useCommands))
}

func (c *speechCount) count(n int, t0 time.Time) {
	usageNow.Load().Read(c.model, c.use, time.Duration(n)*time.Second/voice.Rate, usageClock().Sub(t0))
}

func (c *speechCount) Transcribe(samples []float32) (string, error) {
	t0 := usageClock()
	defer c.count(len(samples), t0)
	return c.r.Transcribe(samples)
}

func (c *speechCount) TranscribeLang(samples []float32, lang string) (string, error) {
	lr, ok := c.r.(langReader)
	if !ok {
		return c.Transcribe(samples)
	}
	t0 := usageClock()
	defer c.count(len(samples), t0)
	return lr.TranscribeLang(samples, lang)
}

var errNoWordTimes = errors.New("the model gives no word times")

func (c *speechCount) TranscribeWords(samples []float32) (string, []voice.WordAt, error) {
	wr, ok := c.r.(voice.WordReader)
	if !ok {
		return "", nil, errNoWordTimes
	}
	t0 := usageClock()
	defer c.count(len(samples), t0)
	return wr.TranscribeWords(samples)
}

// Close does nothing: the model is its owner's to free (heavyRelease, ownRelease, release).
func (c *speechCount) Close() {}

// usageLoad is load() for model, its time counted when it works.
func usageLoad[T any](model string, load func() (T, error)) (T, error) {
	t0 := usageClock()
	e, err := load()
	if err == nil {
		usageNow.Load().Loaded(model, usageClock().Sub(t0))
	}
	return e, err
}

// usageKey carries a pass's model and use in its context (catchStart) to its reader (catchReader).
type usageKey struct{}

type usageTag struct{ model, use string }

// catchCtx is the base of j's context: its model and use for the count.
func catchCtx(j *catchJob) context.Context {
	use := usage.UseAfter
	if j.again {
		use = usage.UseAgain
	}
	return context.WithValue(context.Background(), usageKey{}, usageTag{nonEmpty(j.model, config.SpeechLight), use})
}

// speechCtx is eng counted as ctx says (catchCtx; else as it is).
func speechCtx(ctx context.Context, eng voice.Transcriber) voice.Transcriber {
	if t, ok := ctx.Value(usageKey{}).(usageTag); ok {
		return speechCounted(eng, t.model, t.use)
	}
	return eng
}

// catchCount counts a pass that ended (catchRun): read stretches read, left not reached; Read again isn't one.
func catchCount(j *catchJob, read, left int) {
	if !j.again {
		usageNow.Load().After(nonEmpty(j.model, config.SpeechLight), read, left+j.missing)
	}
}

// ---- meetings ------------------------------------------------------------------------------------------------------

// meetCount counts a meeting that ended (meetStop, after its recording was finished): left is how many stretches it
// skipped are read after it (recFinish; -1 or 0: none).
func meetCount(r *meetRun, left int) {
	st := usageNow.Load()
	if st == nil {
		return
	}
	r.hold.mu.Lock()
	paused := r.hold.paused
	r.hold.mu.Unlock()
	now := usageClock()
	end := int(now.Sub(r.start).Seconds() * voice.Rate) // the meeting's clock (meetRun.pos)
	r.mu.Lock()
	behind, behindN := r.wait.Dropped, r.wait.DropN
	waiting := len(r.wait.Rest()) // the meeting is over: what still waited is read after (catchAfter took it) or never
	r.mu.Unlock()
	m := usage.MeetingEnd{ByItself: r.call != "", Listened: now.Sub(r.start) - paused, Paused: paused, Model: r.model,
		Behind: behind, BehindSound: time.Duration(behindN) * time.Second / voice.Rate}
	if left > 0 {
		m.LeftForAfter = left
	} else {
		m.NeverRead = behind + waiting
	}
	if rec := r.rec; rec != nil {
		rec.mu.Lock()
		if rec.state == recEnded {
			m.Recorded = time.Duration(max(0, end-rec.from-rec.skip)) * time.Second / voice.Rate
		}
		rec.mu.Unlock()
	}
	st.Meeting(m)
}

// ---- dictation -----------------------------------------------------------------------------------------------------

// dictCount counts a dictation that was read (dictGo; ok false: cancelled, not counted).
func dictCount(r *dictRun, ok bool) {
	if !ok {
		return
	}
	r.mu.Lock()
	n := r.n
	r.mu.Unlock()
	usageNow.Load().Dictated(time.Duration(n) * time.Second / voice.Rate)
}

// typedCount counts the characters of a text Dictation typed.
func typedCount(text string) { usageNow.Load().Typed(utf8.RuneCountInString(text)) }

// ---- Claude --------------------------------------------------------------------------------------------------------

// claudeCount is a conversation whose answers are counted for use: the time waited, how it failed, and the tokens
// and price Claude Code reported (claudecode.Spend).
type claudeCount struct {
	claudeConv
	use string
}

func (c claudeCount) Ask(ctx context.Context, q string, on func(claudecode.Line)) (claudecode.ResultInfo, error) {
	t0 := usageClock()
	res, err := c.claudeConv.Ask(ctx, q, on)
	if st := usageNow.Load(); st != nil {
		st.Claude(c.use, claudeCall(ctx, usageClock().Sub(t0), res, err))
	}
	return res, err
}

// claudeCall is an answer as counted.
func claudeCall(ctx context.Context, wait time.Duration, res claudecode.ResultInfo, err error) usage.ClaudeCall {
	c := usage.ClaudeCall{Wait: wait}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		c.Fail = usage.FailTimeout
	case ctx.Err() != nil:
		c.Cancelled = true
	case err != nil && (strings.Contains(err.Error(), "in time") || strings.Contains(err.Error(), "too long")):
		c.Fail = usage.FailTimeout // claudecode: no answer started within FirstWait, or past RunMax
	case err != nil:
		c.Fail = usage.FailOther
	case res.IsError && strings.Contains(strings.ToLower(res.Text), "limit"):
		c.Fail = usage.FailLimit // "Claude AI usage limit reached", "You've hit your limit", a rate limit
	case res.IsError:
		c.Fail = usage.FailOther
	}
	if sp := res.Spend; sp.Known {
		c.Spend = map[string]usage.Tokens{}
		best := -1.0
		for m, t := range sp.Models {
			name := usage.ClaudeModel(m)
			x := c.Spend[name]
			x.In, x.Out, x.CacheRead, x.CacheWrite = x.In+t.In, x.Out+t.Out, x.CacheRead+t.CacheRead, x.CacheWrite+t.CacheWrite
			x.CostUSD += t.CostUSD
			c.Spend[name] = x
			if w := t.CostUSD*1e6 + float64(t.Out); w > best { // the model most of it was spent on answered
				best, c.Model = w, name
			}
		}
	}
	return c
}

// claudeUse is what r is counted as.
func claudeUse(r *claudeRun) string {
	switch {
	case r.quiet:
		return usage.ClaudeFallbackAnswer
	case r.meeting:
		return usage.ClaudeMeeting
	case !r.voice:
		return usage.ClaudeChat
	}
	return usage.ClaudeAsk
}

// quickUse is what a quick call with prompt file is counted as (voice_quick.go).
func quickUse(file string) string {
	if file == "clean-prompt.txt" {
		return usage.ClaudeCleanup
	}
	return usage.ClaudeFallback
}
