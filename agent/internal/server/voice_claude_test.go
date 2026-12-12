// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/registry"
	"orbit/internal/speak"
	"orbit/internal/voice"
)

// fakeClaude is a Claude Code conversation: it answers each question with say(question)'s lines, one per step
// (none: all at once), then the result.
type fakeClaude struct {
	mu     sync.Mutex
	asked  []string
	say    func(q string) ([]claudecode.Line, claudecode.ResultInfo, error)
	step   chan struct{} // nil: no waiting between lines
	closed bool
	died   bool // the process went away by itself
	// the session id it said ("" none yet)
	sess string
}

func (f *fakeClaude) Ask(ctx context.Context, q string, on func(claudecode.Line)) (claudecode.ResultInfo, error) {
	f.mu.Lock()
	f.asked = append(f.asked, q)
	say := f.say
	f.mu.Unlock()
	lines, res, err := say(q)
	for _, l := range lines {
		if f.step != nil {
			select {
			case <-f.step:
			case <-ctx.Done():
				f.Close()
				return claudecode.ResultInfo{}, ctx.Err()
			}
		}
		on(l)
	}
	if f.step != nil {
		select {
		case <-f.step:
		case <-ctx.Done():
			f.Close()
			return claudecode.ResultInfo{}, ctx.Err()
		}
	}
	return res, err
}

func (f *fakeClaude) Alive() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.closed && !f.died
}

// SessionID is its id once it was asked something (Claude Code says it then; a resumed one keeps its id).
func (f *fakeClaude) SessionID() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.asked) == 0 {
		return ""
	}
	return f.sess
}

func (f *fakeClaude) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeClaude) questions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// answers is a say that answers every question with text, streamed in two pieces.
func answers(text string) func(string) ([]claudecode.Line, claudecode.ResultInfo, error) {
	return func(string) ([]claudecode.Line, claudecode.ResultInfo, error) {
		h := len(text) / 2
		return []claudecode.Line{{Kind: claudecode.Message}, {Kind: claudecode.Text, Text: text[:h]}, {Kind: claudecode.Text, Text: text[h:]}},
			claudecode.ResultInfo{Text: text, Subtype: "success"}, nil
	}
}

// fakeSpeech is the speech engine: it keeps what it was asked to say. What's said is done at once, or with hold
// stays "being said" until done() (or Stop).
type fakeSpeech struct {
	mu     sync.Mutex
	said   []string
	stops  int
	hold   bool
	busy   bool
	idle   chan struct{}
	voice  string
	rate   int
	closed bool
	list   []speak.Voice // its voices (nil: fakeVoices)
}

var fakeVoices = []speak.Voice{{ID: "zira", Name: "Microsoft Zira Desktop", Lang: "en-US"}, {ID: "david", Name: "Microsoft David Desktop", Lang: "en-US"}}

func newFakeSpeech() *fakeSpeech {
	f := &fakeSpeech{idle: make(chan struct{})}
	close(f.idle)
	return f
}

func (f *fakeSpeech) Say(text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.said = append(f.said, text)
	if f.hold && !f.busy {
		f.busy, f.idle = true, make(chan struct{})
	}
}

func (f *fakeSpeech) done() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.busy {
		f.busy = false
		close(f.idle)
	}
}

func (f *fakeSpeech) Stop() {
	f.mu.Lock()
	f.stops++
	f.mu.Unlock()
	f.done()
}

func (f *fakeSpeech) Done() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.idle
}

func (f *fakeSpeech) Speaking() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.busy
}

func (f *fakeSpeech) Voices() ([]speak.Voice, error) { return fakeVoices, nil }

func (f *fakeSpeech) SetVoice(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.list
	if list == nil {
		list = fakeVoices
	}
	if id != "" && !slices.ContainsFunc(list, func(v speak.Voice) bool { return v.ID == id }) {
		return speak.ErrUnknownVoice
	}
	f.voice = id
	return nil
}

func (f *fakeSpeech) SetRate(r int) {
	f.mu.Lock()
	f.rate = r
	f.mu.Unlock()
}

func (f *fakeSpeech) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	f.done()
}

func (f *fakeSpeech) spoken() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.said)
}

func (f *fakeSpeech) stopped() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stops
}

// claudeEnv is a server with asking Claude on, a fake Claude Code and a fake speech engine.
type claudeEnv struct {
	*env
	v       *voiceState
	mu      sync.Mutex
	convs   []*fakeClaude
	say     func(q string) ([]claudecode.Line, claudecode.ResultInfo, error)
	step    chan struct{}
	opts    []claudecode.Options
	speech  *fakeSpeech
	findErr error
}

func newClaudeEnv(t *testing.T) *claudeEnv {
	oldOS := goos
	goos = "windows"
	vaultDir := filepath.Join(t.TempDir(), "Orbit Vault") // made when something opens the vault (never the owner's)
	ce := &claudeEnv{env: newEnv(t, func(o *Options, _ *registry.Options) { o.VaultDir = vaultDir }), say: answers("Four."),
		speech: newFakeSpeech()}
	ce.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Enabled: true, Mic: "mic1", MicName: "Desk mic", Claude: config.VoiceClaude{Enabled: true, Dir: t.TempDir()}}
		return nil
	})
	oldFind, oldStart, oldDir, oldSpeak, oldVoices := claudeFind, claudeStart, claudeDir, speakNew, speakVoices
	oldFollow, oldMin, oldMax, oldIdle := claudeFollowFor, answerMin, answerMax, claudeIdle
	oldClaudeCfg := claudeConfigFile
	claudeCfg := filepath.Join(t.TempDir(), ".claude.json") // Claude Code's own file (never the owner's)
	claudeConfigFile = func() string { return claudeCfg }
	oldNat, oldNatIn, oldNatSup, oldNatInstall, oldVoiceDir := speakNatural, naturalInstalled, naturalSupported, voiceNaturalInstall, voiceDir
	dir, vdir := t.TempDir(), t.TempDir()
	claudeDir = func() string { return dir }
	voiceDir = func() string { return vdir }
	speakNatural = func() (speak.Engine, error) { return nil, errors.New("no natural voice in this test") }
	naturalInstalled = func() bool { return false }
	claudeFind = func() (string, error) {
		ce.mu.Lock()
		defer ce.mu.Unlock()
		return `C:\claude.exe`, ce.findErr
	}
	claudeStart = func(o claudecode.Options) (claudeConv, error) {
		ce.mu.Lock()
		defer ce.mu.Unlock()
		f := &fakeClaude{say: ce.say, step: ce.step, sess: nonEmpty(o.Resume, fmt.Sprintf("00000000-0000-4000-8000-%012d", len(ce.convs)))}
		ce.convs, ce.opts = append(ce.convs, f), append(ce.opts, o)
		return f, nil
	}
	speakNew = func() (speak.Engine, error) { return ce.speech, nil }
	speakVoices = func() ([]speak.Voice, error) { return fakeVoices, nil }
	ce.v = ce.srv.voice()
	t.Cleanup(func() {
		ce.v.claudeShutdown()
		ce.v.claude.answers.Wait() // answers still ending read the timings below
		goos = oldOS
		claudeFind, claudeStart, claudeDir, speakNew, speakVoices = oldFind, oldStart, oldDir, oldSpeak, oldVoices
		claudeFollowFor, answerMin, answerMax, claudeIdle = oldFollow, oldMin, oldMax, oldIdle
		claudeConfigFile = oldClaudeCfg
		speakNatural, naturalInstalled, naturalSupported, voiceNaturalInstall, voiceDir = oldNat, oldNatIn, oldNatSup, oldNatInstall, oldVoiceDir
	})
	return ce
}

func (ce *claudeEnv) card(id string) (platform.IslandCard, bool) {
	for _, c := range ce.srv.Cards() {
		if c.ID == id {
			return c, true
		}
	}
	return platform.IslandCard{}, false
}

func (ce *claudeEnv) conv(i int) *fakeClaude {
	ce.mu.Lock()
	defer ce.mu.Unlock()
	if i >= len(ce.convs) {
		return nil
	}
	return ce.convs[i]
}

func claudeWait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 600 && !ok(); i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if !ok() {
		t.Fatalf("waiting for %s", what)
	}
}

// The whole way: "Orbit, ask Claude …" said to the listener, the question to Claude Code, the answer on the island.
func TestVoiceClaudeListen(t *testing.T) {
	ce := newClaudeEnv(t)
	oldCap := audioCapture
	t.Cleanup(func() { audioCapture = oldCap })
	var pcm []byte
	for _, u := range []struct {
		id   int
		secs float64
	}{{0, 1}, {1, 2}, {0, 0.6}, {1, 1}, {0, 2}, {2, 1}, {0, 1}} {
		pcm = append(pcm, fakePCM(u.id, u.secs)...)
	}
	eng := &fakeVoiceEngine{texts: map[int]string{1: "Orbit, ask Claude: what's two plus two?", 2: "Orbit, volume up"}}
	fed := make(chan struct{})
	audioCapture = func(id string, on func([]byte)) (audio.Stream, error) {
		st := &fakeMic{done: make(chan struct{})}
		go func() {
			defer close(fed)
			for i := 0; i < len(pcm); i += 320 {
				on(slices.Clone(pcm[i:min(i+320, len(pcm))]))
				if i%640 == 0 {
					time.Sleep(time.Millisecond)
				}
			}
		}()
		return st, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); ce.v.listenOnce(ctx, eng) }()
	<-fed
	claudeWait(t, "two things heard", func() bool { return len(ce.v.status().Recent) >= 2 })
	cancel()
	<-done
	// one question (the pause of 0.6 s kept it one stretch), then the command as usual
	if q := ce.conv(0).questions(); !slices.Equal(q, []string{"what's two plus two?"}) {
		t.Fatalf("asked %q", q)
	}
	r := ce.v.status().Recent
	if r[1].Intent != "claude" || r[1].Heard != "what's two plus two?" || r[1].Result != "Four." || !r[1].OK ||
		r[0].Intent != voice.VolumeUp {
		t.Fatalf("recent %+v", r)
	}
	c, ok := ce.card(claudeCardID)
	if !ok || c.Text != "Four." || c.Tail || c.Style != platform.CardStyleAnswer || c.Title != "Claude" {
		t.Fatalf("card %+v", c)
	}
	if ce.opts[0].Dir != ce.cfg.Get().Voice.Claude.Dir || ce.opts[0].Prompt == "" || ce.opts[0].Model != config.ClaudeModelDefault {
		t.Fatalf("started with %+v", ce.opts[0])
	}
}

// A streamed answer: what Claude does on the pill, the answer's newest lines while it comes, from the start once
// done; every sentence read aloud as it comes; the follow-up window, shown as listening; then the card goes.
func TestVoiceClaudeStream(t *testing.T) {
	ce := newClaudeEnv(t)
	claudeFollowFor, answerMin, answerMax = 300*time.Millisecond, 600*time.Millisecond, 600*time.Millisecond
	ce.step = make(chan struct{})
	ce.say = func(q string) ([]claudecode.Line, claudecode.ResultInfo, error) {
		return []claudecode.Line{{Kind: claudecode.Message}, {Kind: claudecode.Text, Text: "Let me check."}, {Kind: claudecode.Tool, Tool: "WebSearch"},
				{Kind: claudecode.Message}, {Kind: claudecode.Text, Text: "It's **sunny** in Paris. "}, {Kind: claudecode.Text, Text: "About 21 degrees."}},
			claudecode.ResultInfo{Text: "It's **sunny** in Paris. About 21 degrees."}, nil
	}
	ce.v.claudeWarm() // "ask Claude" heard: Claude Code starts while the question is said
	claudeWait(t, "a warm start", func() bool { return ce.conv(0) != nil })
	ce.v.claudeAsk("what's the weather in Paris")
	if c, _ := ce.card(voiceCardID); c.Text != "Claude is thinking…" || c.Accent != "live" {
		t.Fatalf("pill %+v", c)
	}
	next := func() { t.Helper(); ce.step <- struct{}{}; time.Sleep(claudeShowEvery + 20*time.Millisecond) }
	next() // message
	next() // "Let me check."
	if c, ok := ce.card(claudeCardID); !ok || c.Text != "Let me check." || !c.Tail {
		t.Fatalf("streaming %+v", c)
	}
	next() // a web search
	if c, _ := ce.card(claudeCardID); c.Note != "Searching the web…" {
		t.Fatalf("tool %+v", c)
	}
	next() // a new message: the preamble goes
	next()
	if c, _ := ce.card(claudeCardID); c.Text != "It's sunny in Paris." || c.Note != "" {
		t.Fatalf("after the tool %+v", c)
	}
	next()
	ce.step <- struct{}{} // the result
	claudeWait(t, "the answer", func() bool { c, _ := ce.card(claudeCardID); return !c.Tail && c.Note != "" })
	c, _ := ce.card(claudeCardID)
	if c.Text != "It's sunny in Paris. About 21 degrees." || c.Accent != "live" || c.Note != "Listening…" || !ce.v.claudeFollowing() {
		t.Fatalf("done %+v", c)
	}
	if _, pill := ce.card(voiceCardID); pill {
		t.Fatal("the pill stayed")
	}
	if spoken := ce.speech.spoken(); !slices.Equal(spoken, []string{"Let me check.", "It's sunny in Paris.", "About 21 degrees."}) {
		t.Fatalf("sentences %q", spoken)
	}
	claudeWait(t, "the window to close", func() bool { c, _ := ce.card(claudeCardID); return c.Accent == "" && !ce.v.claudeFollowing() })
	claudeWait(t, "the card to go", func() bool { _, ok := ce.card(claudeCardID); return !ok })
	// a follow-up goes to the same conversation
	ce.step = nil
	ce.conv(0).mu.Lock()
	ce.conv(0).step = nil
	ce.conv(0).mu.Unlock()
	ce.v.claudeAsk("and tomorrow?")
	claudeWait(t, "the follow-up", func() bool { return len(ce.conv(0).questions()) == 2 })
	if ce.conv(1) != nil {
		t.Fatal("a second process for a follow-up")
	}
	claudeWait(t, "its answer", func() bool { c, _ := ce.card(claudeCardID); return c.Note == "Listening…" })
	ce.conv(0).mu.Lock()
	ce.conv(0).step = make(chan struct{})
	ce.conv(0).mu.Unlock()
	ce.v.claudeAsk("and the day after?") // asked in the window: the last answer goes while Claude thinks
	if _, ok := ce.card(claudeCardID); ok {
		t.Fatal("the last answer (Listening…) stayed while the next was answered")
	}
	if c, _ := ce.card(voiceCardID); c.Text != "Claude is thinking…" {
		t.Fatalf("pill %+v", c)
	}
	ce.v.claude.mu.Lock()
	r := ce.v.claude.run
	ce.v.claude.mu.Unlock()
	ce.v.claudeStop()
	<-r.done // before the cleanup puts the hooks back
}

// "Orbit, stop" while Claude answers stops the answer (not the music); otherwise it pauses as always. Close does
// the same; Copy copies and keeps the card.
func TestVoiceClaudeStop(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.step = make(chan struct{})
	stop := voice.Said{Heard: "Orbit stop", Commands: []voice.Spoken{{Rest: "stop", Rank: voice.Rank("stop", ce.srv.voiceTargets())}}}
	ce.v.claudeAsk("tell me a long story")
	claudeWait(t, "the question", func() bool { f := ce.conv(0); return f != nil && len(f.questions()) == 1 })
	ce.v.said(stop)
	claudeWait(t, "the process to end", func() bool { return !ce.conv(0).Alive() })
	if _, ok := ce.card(claudeCardID); ok {
		t.Fatal("the card stayed")
	}
	if c, _ := ce.card(voiceCardID); c.Text != "Stopped" {
		t.Fatalf("pill %+v", c)
	}
	ce.exec.mu.Lock()
	paused := slices.ContainsFunc(ce.exec.calls, func(c string) bool { return strings.HasPrefix(c, "pause_media/") })
	ce.exec.mu.Unlock()
	if paused {
		t.Fatal("the music paused")
	}
	// nothing from Claude: "stop" pauses
	ce.v.said(stop)
	claudeWait(t, "a pause", func() bool {
		ce.exec.mu.Lock()
		defer ce.exec.mu.Unlock()
		return slices.ContainsFunc(ce.exec.calls, func(c string) bool { return strings.HasPrefix(c, "pause_media/") })
	})
	// a new question starts a new process; Copy keeps the card, Close takes it away
	ce.step = nil
	ce.v.claudeAsk("what's two plus two")
	claudeWait(t, "an answer", func() bool { c, _ := ce.card(claudeCardID); return c.Text == "Four." && !c.Tail })
	if ce.conv(1) == nil {
		t.Fatal("no new process after a cancel")
	}
	ce.srv.cardClicked(claudeCardID, "copy")
	if _, ok := ce.card(claudeCardID); !ok || ce.desk.clip != "Four." {
		t.Fatalf("copy: clipboard %q", ce.desk.clip)
	}
	ce.srv.cardClicked(claudeCardID, "close")
	if _, ok := ce.card(claudeCardID); ok || ce.v.claudeFollowing() {
		t.Fatal("close kept it")
	}
	if !ce.conv(1).Alive() {
		t.Fatal("closing a finished answer ended the conversation")
	}
}

func TestVoiceClaudeErrors(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.findErr = errors.New("no")
	ce.v.claudeAsk("hi")
	claudeWait(t, "an error", func() bool { c, _ := ce.card(voiceCardID); return c.Accent == "bad" })
	if c, _ := ce.card(voiceCardID); !strings.Contains(c.Text, "isn't installed") {
		t.Fatalf("pill %+v", c)
	}
	if r := ce.v.status().Recent[0]; r.OK || r.Intent != "claude" || r.Heard != "hi" {
		t.Fatalf("recent %+v", r)
	}
	ce.findErr = nil
	ce.say = func(string) ([]claudecode.Line, claudecode.ResultInfo, error) {
		return nil, claudecode.ResultInfo{IsError: true, Text: "Not logged in · Please run /login"}, nil
	}
	ce.v.claudeAsk("hi")
	claudeWait(t, "a result error", func() bool { c, _ := ce.card(voiceCardID); return strings.Contains(c.Text, "Not logged in") })
	// a process that died: the next question starts another
	ce.say = answers("Hello.")
	ce.conv(0).mu.Lock()
	ce.conv(0).died, ce.conv(0).say = true, ce.say
	ce.conv(0).mu.Unlock()
	ce.askSync("hi again") // over before claudeIdle changes: its end reads it
	if f := ce.conv(1); f == nil || len(f.questions()) != 1 {
		t.Fatal("no new process")
	}
	// idle: the conversation ends
	claudeIdle = 50 * time.Millisecond
	ce.v.claudeIdleFrom()
	claudeWait(t, "the idle end", func() bool { return !ce.conv(1).Alive() })
	// turned off: the card and the process go
	claudeIdle = time.Hour
	ce.v.claudeHide()
	ce.v.claudeAsk("one more")
	claudeWait(t, "an answer", func() bool { c, _ := ce.card(claudeCardID); return c.Text == "Hello." && !c.Tail })
	ce.v.claudeShutdown()
	if _, ok := ce.card(claudeCardID); ok || ce.conv(2).Alive() {
		t.Fatal("shutdown left something")
	}
	// off: nothing is asked
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Enabled = false; return nil })
	ce.v.claudeAsk("ignored")
	time.Sleep(20 * time.Millisecond)
	if ce.conv(3) != nil {
		t.Fatal("asked while off")
	}
}

func TestVoiceClaudeAPI(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Mic: "mic1", Enabled: voice.Supported()}
		return nil
	})
	w := ce.req("GET", "/api/voice", local, testKey, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"claude":{"enabled":false,"dir":""`) || !strings.Contains(w.Body.String(), `"followUp":true`) {
		t.Fatalf("GET: %d %s", w.Code, w.Body)
	}
	if w := ce.req("PUT", "/api/voice", tsPeer, testKey, `{"claude":{"enabled":true}}`); w.Code != 403 {
		t.Fatalf("remote PUT: %d", w.Code)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"dir":"/no/such/folder"}}`); w.Code != 400 {
		t.Fatalf("a missing folder: %d", w.Code)
	}
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"model":"haiku & calc"}}`); w.Code != 400 {
		t.Fatalf("a bad model: %d", w.Code)
	}
	dir := t.TempDir()
	if w := ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"dir":`+strconv.Quote(dir)+`,"followUp":false,"model":"haiku"}}`); w.Code != 200 {
		t.Fatalf("PUT: %d %s", w.Code, w.Body)
	}
	c := ce.cfg.Get().Voice.Claude
	if c.Dir != dir || c.FollowUpOn() || c.Model != "haiku" || c.Enabled {
		t.Fatalf("saved %+v", c)
	}
	w = ce.req("PUT", "/api/voice", local, testKey, `{"claude":{"enabled":true}}`)
	if voice.Supported() != (w.Code == 200) {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	if voice.Supported() && !ce.cfg.Get().Voice.Claude.Enabled {
		t.Fatal("not enabled")
	}
	// the listener restarts when asking is turned on or off (it hears "ask Claude" only then); other changes don't
	a := config.Voice{Enabled: true, Mic: "m"}
	b := a
	b.Claude.Enabled = true
	if a.Key() == b.Key() {
		t.Fatal("same key")
	}
	cc := b
	cc.Claude.Dir = "x"
	if cc.Key() != b.Key() || claudeKey(cc) == claudeKey(b) || claudeKey(a) != "" {
		t.Fatal("claude keys")
	}
}

func TestClaudeClean(t *testing.T) {
	for in, want := range map[string]string{
		"It's **sunny** in `Paris`.":          "It's sunny in Paris.",
		"# Weather\n- Sunny\n- 21 °C\n\nDone": "Weather Sunny 21 °C Done",
		"1. One\n2) Two":                      "One Two",
		"3.8 cm, plus 2 * 3":                  "3.8 cm, plus 2 * 3",
	} {
		if got := claudeClean(in); got != want {
			t.Errorf("claudeClean(%q) = %q, want %q", in, got, want)
		}
	}
	var got []string
	s := sentences{emit: func(x string) { got = append(got, x) }}
	for _, p := range []string{"The Moon is 3", ".8 cm away? No", ". It drifts", " 3.8 cm a year!\nWow", ". Really"} {
		s.add(p)
	}
	s.flush()
	if want := []string{"The Moon is 3.8 cm away?", "No.", "It drifts 3.8 cm a year!", "Wow.", "Really"}; !slices.Equal(got, want) {
		t.Fatalf("sentences %q", got)
	}
}

// With no folder chosen Claude Code works in an empty folder of Orbit's, never the home folder; a folder that holds
// the home folder gets no web fetch; Orbit's own folders are always denied (audit 5.1.0, ai-agents 1).
func TestClaudeFolderDefault(t *testing.T) {
	ce := newClaudeEnv(t)
	ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Dir = ""; return nil })
	o, err := ce.v.claudeOptions()
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(o.Dir); o.Dir != claudeWorkDir() || err != nil || !st.IsDir() || o.NoFetch || len(o.Deny) != 2 {
		t.Fatalf("default: %+v", o)
	}
	if p := ce.v.claudePlaceNow(); p.Dir != claudeWorkDir() {
		t.Fatalf("place %+v", p)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	for d, want := range map[string]bool{home: true, filepath.Dir(home): true, t.TempDir(): false} {
		ce.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Dir = d; return nil })
		o, err := ce.v.claudeOptions()
		if err != nil || o.Dir != d || o.NoFetch != want {
			t.Errorf("%s: %+v %v", d, o, err)
		}
		a, _ := claudecode.Args(o)
		if line := strings.Join(a, " "); strings.Contains(line, "WebFetch") == want || !strings.Contains(line, "Read(~/.ssh/**)") {
			t.Errorf("%s: %s", d, line)
		}
	}
}
