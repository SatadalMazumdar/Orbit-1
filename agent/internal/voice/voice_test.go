// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestParse(t *testing.T) {
	for _, c := range []struct {
		text string
		wake bool
		cmds []string
	}{
		{"Orbit, pause.", true, []string{"pause"}},
		{"Hi orbit, play music or video", true, []string{"play music or video"}},
		{"Hey Orbit next track", true, []string{"next track"}},
		{"okay orbit", true, nil},
		{"orrbit next trck", true, []string{"next trck"}},
		{"Hi orbt play musical video", true, []string{"play musical video"}},
		{"Orbbeit prevay track", true, []string{"prevay track"}},
		{"or bit volume up", true, []string{"volume up"}},
		{"Orbit volume down, orbit mute, orbit unmute", true, []string{"volume down", "mute", "unmute"}},
		{"orbit orbit pause", true, []string{"pause"}},
		{"Orbit, Orbit.", true, nil},
		{"orbit volume down hey orbit mute", true, []string{"volume down", "mute"}},
		// not for Orbit: the word isn't at the start, or isn't the word
		{"the satellite is in orbit now", false, nil},
		{"play resume", false, nil},
		{"a robot next track", false, nil},
		{"habit pause", false, nil},
		{"Hi Albert play music", false, nil},
		{"", false, nil},
	} {
		p := Parse(c.text, nil)
		if p.Wake != c.wake || !reflect.DeepEqual(p.Commands, c.cmds) {
			t.Errorf("Parse(%q) = %v %q, want %v %q", c.text, p.Wake, p.Commands, c.wake, c.cmds)
		}
	}
	// learned ways of saying it
	if p := Parse("Hi Albert play music", []string{"albert"}); !p.Wake || !reflect.DeepEqual(p.Commands, []string{"play music"}) {
		t.Errorf("alias: %+v", p)
	}
	if p := Parse("or wait volume up", []string{"or wait"}); !p.Wake || !reflect.DeepEqual(p.Commands, []string{"volume up"}) {
		t.Errorf("two-word alias: %+v", p)
	}
	if s := Parse("orbit volume down orbit mute", nil).Show(); s != "Orbit volume down, mute" {
		t.Errorf("Show: %q", s)
	}
	if s := Parse("orbit orbit", nil).Show(); s != "Orbit" {
		t.Errorf("Show wake only: %q", s)
	}
}

func builtins() []Target {
	var ts []Target
	for _, c := range Commands {
		ts = append(ts, Target{ID: "intent|" + c.Intent, Label: c.Label, Phrases: c.Phrases})
	}
	return ts
}

// ---- a fake microphone, voice detector and model ----------------------------------------------------------

// Audio in these tests: silence is 0; an utterance is a run of samples whose value is its number / 100.
type utter struct {
	finals   []string // what the model reads when the stretch has ended: 1st reading, 2nd, … (the last repeats)
	partial  string   // what it reads while the stretch goes on, word by word (default: finals' last)
	secs     float64
	finalsAt int
	// timed: finals[0]'s words are spread evenly over secs, and a reading has those whose middle it holds, wherever
	// it starts (the samples carry where in the utterance they are: play), so a reading of the newest audio has the
	// newest words
	timed bool
	hide  string // timed: a word only a reading of the whole utterance has (the readings while it went on missed it)
}

// timedAt is where in a timed utterance a sample is, in 10 ms packets.
func timedAt(v float32, id int) int {
	return int(math.Round((float64(v) - float64(float32(id)/100)) / 1e-6))
}

type fakeEngine struct {
	us      map[int]*utter
	calls   int
	read    int // samples read in all
	longest int // the longest reading, in samples
}

func (e *fakeEngine) Transcribe(samples []float32) (string, error) {
	e.calls++
	e.read += len(samples)
	e.longest = max(e.longest, len(samples))
	id, n, tail := 0, 0, 0
	for _, v := range samples {
		if v != 0 {
			id, tail = int(v*100+0.5), 0
			n++
		} else {
			tail++
		}
	}
	u := e.us[id]
	if u == nil {
		return "", nil
	}
	if u.timed {
		from, to := -1, -1
		for _, v := range samples {
			if v != 0 && int(v*100+0.5) == id {
				if k := timedAt(v, id); from < 0 {
					from, to = k, k
				} else {
					to = k
				}
			}
		}
		w := strings.Fields(u.finals[0])
		whole := from == 0 && to == int(u.secs*100)-1
		var out []string
		for i := range w {
			if w[i] == u.hide && !whole {
				continue
			}
			if mid := (float64(i) + 0.5) * u.secs * 100 / float64(len(w)); mid >= float64(from) && mid < float64(to+1) {
				out = append(out, w[i])
			}
		}
		return strings.Join(out, " "), nil
	}
	total := int(u.secs * Rate)
	if n >= total && tail >= Rate/10 { // the whole of it and some quiet after
		t := u.finals[min(u.finalsAt, len(u.finals)-1)]
		u.finalsAt++
		return t, nil
	}
	text := u.partial
	if text == "" {
		text = u.finals[len(u.finals)-1]
	}
	w := strings.Fields(text)
	return strings.Join(w[:min(len(w), n*len(w)/total+1)], " "), nil
}

// fakeVAD: speaking after 0.1 s of sound, quiet again after 0.4 s without.
type fakeVAD struct {
	loud, quiet int
	on          bool
	resets      int
}

func (v *fakeVAD) Accept(samples []float32) {
	for _, s := range samples {
		if s != 0 {
			v.loud, v.quiet = v.loud+1, 0
		} else {
			v.quiet, v.loud = v.quiet+1, 0
		}
		if v.loud >= Rate/10 {
			v.on = true
		}
		if v.quiet >= Rate*4/10 {
			v.on = false
		}
	}
}
func (v *fakeVAD) Speaking() bool { return v.on }
func (v *fakeVAD) Reset()         { v.loud, v.quiet, v.on = 0, 0, false; v.resets++ }

type rig struct {
	s      *Session
	e      *fakeEngine
	live   []string
	said   []Said
	saidAt []int       // when each was said, in samples
	at     map[int]int // how much of each timed utterance was played, in packets
}

func newRig(us map[int]*utter) *rig {
	r := &rig{e: &fakeEngine{us: us}}
	r.s = &Session{Engine: r.e, VAD: &fakeVAD{}, Targets: builtins, Mid: true,
		Live: func(t string) {
			if len(r.live) == 0 || r.live[len(r.live)-1] != t {
				r.live = append(r.live, t)
			}
		},
		Said: func(s Said) { r.said, r.saidAt = append(r.said, s), append(r.saidAt, r.s.now) }}
	return r
}

// play feeds an utterance (0 = silence) for secs, in 10 ms packets like a microphone. A timed one goes on from where
// it was left.
func (r *rig) play(id int, secs float64) {
	pkt := make([]float32, Rate/100)
	timed := id != 0 && r.e.us[id] != nil && r.e.us[id].timed
	if r.at == nil {
		r.at = map[int]int{}
	}
	for i := 0; i < int(secs*100); i++ {
		v := float32(id) / 100
		if timed {
			v += float32(r.at[id]) * 1e-6
			r.at[id]++
		}
		for j := range pkt {
			pkt[j] = v
		}
		r.s.Feed(pkt)
	}
}

func (r *rig) runs() []string {
	var out []string
	for _, s := range r.said {
		for _, c := range s.Commands {
			if run, _ := Decide(c.Rank); run != nil {
				out = append(out, run.ID)
			} else {
				out = append(out, "?"+c.Rest)
			}
		}
	}
	return out
}

func TestSessionCommand(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"Orbit, next track."}, secs: 1.4}})
	r.play(0, 1)
	r.play(1, 1.4)
	if len(r.said) != 0 {
		t.Fatal("ran before the speaker stopped")
	}
	r.play(0, 0.5)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|next"}) {
		t.Fatalf("ran %v", got)
	}
	if r.said[0].Heard != "Orbit next track" {
		t.Errorf("heard %q", r.said[0].Heard)
	}
	// the island had the words as they came, the wake word once
	if len(r.live) < 2 || r.live[0] != "Orbit" || r.live[len(r.live)-1] != "Orbit next track" {
		t.Errorf("live %q", r.live)
	}
	for _, l := range r.live {
		if strings.Count(l, "Orbit") > 1 {
			t.Errorf("wake word twice: %q", l)
		}
	}
	r.play(0, 3)
	if len(r.said) != 1 {
		t.Fatal("ran again")
	}
}

// The model wobbles on short clips: a reading that isn't a sure command is read again, cut differently, and the
// reading that matches best wins (these are readings of one recording of "Orbit, next track").
func TestSessionVotes(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"Orbit next stke", "Orbit next stke.", "Orbit next trck"}, partial: "orrbit next strike", secs: 1.3},
		2: {finals: []string{"Hi Arbt, play music", "Hi orrb, play music", "Hi orbt play music"}, partial: "Hi albit play", secs: 1.6},
	})
	r.play(1, 1.3)
	r.play(0, 1)
	r.play(2, 1.6) // "Orbit" badly heard in the first reading and in every reading while speaking
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|next", "intent|play"}) {
		t.Fatalf("ran %v (live %q)", got, r.live)
	}
}

func TestSessionWakeThenCommand(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"Orbit."}, secs: 0.5}, 2: {finals: []string{"volume up"}, secs: 0.8},
		3: {finals: []string{"pause"}, secs: 0.6}})
	r.play(1, 0.5)
	r.play(0, 1.5)
	if len(r.said) != 0 || len(r.live) == 0 || r.live[len(r.live)-1] != "Orbit" {
		t.Fatalf("after the wake word alone: said %v live %q", r.said, r.live)
	}
	r.play(2, 0.8)
	r.play(0, 0.6)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|volume_up"}) {
		t.Fatalf("ran %v (live %q)", got, r.live)
	}
	if r.said[0].Heard != "Orbit volume up" {
		t.Errorf("heard %q", r.said[0].Heard)
	}
	// the wait is over: the next thing said without "Orbit" is nobody's business
	r.play(0, 1)
	r.play(3, 0.6)
	r.play(0, 1)
	if len(r.said) != 1 {
		t.Fatalf("ran without the wake word: %v", r.runs())
	}
	// and "Orbit" alone, then nothing: the island lets go
	r.live = nil
	r.play(1, 0.5)
	r.play(0, 7)
	if len(r.live) == 0 || r.live[len(r.live)-1] != "" {
		t.Fatalf("still showing: %q", r.live)
	}
}

func TestSessionIgnoresOtherSpeech(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"the satellite is in orbit now and it will stay there for years"}, secs: 5},
		2: {finals: []string{"so"}, secs: 0.15}})
	r.play(0, 1)
	r.play(1, 5)
	r.play(0, 1)
	if len(r.said) != 0 || len(r.live) != 0 {
		t.Fatalf("said %v live %q", r.said, r.live)
	}
	// read while it could still start with "Orbit" (2.5 s), then once a second for "Orbit, <command>" in the middle of
	// it, then once at the end
	if r.e.calls > 13 {
		t.Errorf("%d readings of speech that isn't for Orbit", r.e.calls)
	}
	n := r.e.calls
	r.play(2, 0.15) // a click
	r.play(0, 1)
	if r.e.calls > n+2 || len(r.said) != 0 || len(r.live) != 0 { // a glance while it sounds, no full reading
		t.Errorf("a click: %d readings, said %v, live %q", r.e.calls-n, r.said, r.live)
	}
}

func TestSessionChainAndUnknown(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"Orbit volume down, orbit mute, orbit unmute, lock the PC, turn the screen off"}, secs: 4.5},
		2: {finals: []string{"Orbit, what's the weather"}, secs: 1.5}})
	r.play(1, 4.5)
	r.play(0, 1)
	r.play(2, 1.5)
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|volume_down", "intent|mute", "intent|unmute", "intent|lock",
		"intent|screen_off", "?what's the weather"}) {
		t.Fatalf("ran %v", got)
	}
}

func TestSplit(t *testing.T) {
	ts := builtins()
	for said, want := range map[string][]string{
		"unmute lock the pc turn the screen off ring my phone stop ringing": {"unmute", "lock the pc", "turn the screen off", "ring my phone", "stop ringing"},
		"mute and lock the computer":                                        {"mute", "lock the computer"},
		"pause then screen off":                                             {"pause", "screen off"},
		"next track":                                                        nil, // one command
		"play music or video":                                               nil, // not all of it is commands
		"what's the weather and mute":                                       nil,
	} {
		if got := Split(said, ts); !reflect.DeepEqual(got, want) {
			t.Errorf("Split(%q) = %q, want %q", said, got, want)
		}
	}
}

func TestSessionAnswer(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"Yes."}, secs: 0.3}, 2: {finals: []string{"Orbit pause"}, secs: 1}})
	asking, answers := true, []string(nil)
	r.s.Asking, r.s.Answer = func() bool { return asking }, func(t string) { answers = append(answers, t) }
	r.play(1, 0.3)
	r.play(0, 1)
	r.play(2, 1) // a new command instead of an answer still runs
	r.play(0, 1)
	if !reflect.DeepEqual(answers, []string{"Yes."}) || !reflect.DeepEqual(r.runs(), []string{"intent|pause"}) {
		t.Fatalf("answers %q, ran %v", answers, r.runs())
	}
	asking = false
	r.play(1, 0.3)
	r.play(0, 1)
	if len(answers) != 1 {
		t.Fatal("an answer to nothing")
	}
}

func TestSessionCutsLongSpeech(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"blah"}, secs: 60}})
	r.play(1, 25)
	if v := r.s.VAD.(*fakeVAD); v.resets < 1 {
		t.Fatal("a long stretch wasn't cut")
	}
	if len(r.s.buf) > maxStretch+2*idleKeep {
		t.Fatalf("kept %d samples", len(r.s.buf))
	}
}

func TestSessionHeard(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"Albert pause", "Orbit pause", "Albert, pause"}, secs: 1}})
	var got []string
	r.s.Thorough, r.s.Heard = true, func(rs []string) { got = rs }
	r.play(1, 1)
	r.play(0, 1)
	if len(got) < 3 || got[0] != "Orbit pause" {
		t.Fatalf("readings %q", got)
	}
}

// ---- asking Claude (PROTOCOL 49.7) ------------------------------------------------------------------------

func TestAsk(t *testing.T) {
	for _, c := range []struct {
		text, q string
		ok      bool
	}{
		{"Orbit, ask Claude what's the weather in Paris?", "what's the weather in Paris?", true},
		{"Hey Orbit ask claud how far is the Moon", "how far is the Moon", true},
		{"Orbit, Claude, what time is it in Tokyo?", "what time is it in Tokyo?", true},
		{"Orbit tell cloud I said hi.", "I said hi.", true},
		{"orrbit ask clawed why the sky is blue", "why the sky is blue", true},
		{"Orbit, ask clod. What's 2+2?", "What's 2+2?", true},
		{"Orbit ask Clawd, Klaud, whatever", "Klaud, whatever", true},
		{"Orbit, ask Clyde: is it raining?", "is it raining?", true},
		{"Orbit, ask Klaud something", "something", true},
		{"Orbit, ask Claudee about it", "about it", true}, // close enough by spelling
		{"Orbit, Orbit, ask Claude, hello", "hello", true},
		{"Orbit, ask Claude.", "", true},
		{"Hey Orbit, Claude", "", true},
		// not asking Claude
		{"Orbit, close the window", "", false},
		{"Orbit, clock", "", false},
		{"Orbit pause", "", false},
		{"Orbit, ask Bob what's up", "", false},
		{"ask Claude what's up", "", false}, // no wake word
		{"the cloud is grey", "", false},
		{"Orbit", "", false},
		{"", "", false},
	} {
		q, ok := Ask(c.text, nil)
		if q != c.q || ok != c.ok {
			t.Errorf("Ask(%q) = %q %v, want %q %v", c.text, q, ok, c.q, c.ok)
		}
	}
	if q, ok := Ask("Albert ask Claude hi", []string{"albert"}); !ok || q != "hi" {
		t.Errorf("alias: %q %v", q, ok)
	}
	for _, w := range []string{"Claude", "claud", "cloud", "clawed", "clod", "clawd", "klaud", "clyde", "claudde", "clause"} {
		if !IsClaude(w) {
			t.Errorf("%q isn't Claude", w)
		}
	}
	for _, w := range []string{"close", "clock", "loud", "glad", "cold", "crowd", "load", "claw"} {
		if IsClaude(w) {
			t.Errorf("%q is Claude", w)
		}
	}
	// a reading that lost the prefix its earlier readings had
	for text, want := range map[string]string{
		"Orbit ask Claude what's up": "what's up", "Orbit, ask a cloth what's up": "ask a cloth what's up",
		"Orbit, I asked lord, what's up": "I asked lord, what's up", "what's up": "what's up",
		"Orbit, ask, uh, Claude, what's up": "what's up",
	} {
		if got := askRest(text, nil); got != want {
			t.Errorf("askRest(%q) = %q, want %q", text, got, want)
		}
	}
}

// askRig is a rig that asks Claude: questions, AskStart calls and what the island showed of the question.
type askRig struct {
	*rig
	asked    []string
	starts   int
	dict     []string
	followUp bool
}

func newAskRig(us map[int]*utter) *askRig {
	r := &askRig{rig: newRig(us)}
	r.s.Asked = func(q string) { r.asked = append(r.asked, q) }
	r.s.AskStart = func() { r.starts++ }
	r.s.Dictating = func(q string) {
		if len(r.dict) == 0 || r.dict[len(r.dict)-1] != q {
			r.dict = append(r.dict, q)
		}
	}
	r.s.FollowUp = func() bool { return r.followUp }
	return r
}

func TestSessionAskClaude(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"Orbit, ask Claude what's the weather in Paris?"}, secs: 3},
		2: {finals: []string{"Orbit, ask cloud what time is it"}, partial: "orbit ask cloud what time is it", secs: 2.5}})
	r.play(0, 1)
	r.play(1, 3)
	if r.starts != 1 || len(r.asked) != 0 {
		t.Fatalf("while speaking: %d starts, asked %q", r.starts, r.asked)
	}
	r.play(0, 1) // 1 s of quiet: still held open
	if len(r.asked) != 0 {
		t.Fatal("ended before 1.2 s of quiet")
	}
	r.play(0, 0.4)
	if !reflect.DeepEqual(r.asked, []string{"what's the weather in Paris?"}) || len(r.said) != 0 || r.starts != 1 {
		t.Fatalf("asked %q, said %v, %d starts", r.asked, r.said, r.starts)
	}
	for _, d := range r.dict { // the island had the question, not the prefix
		if strings.Contains(strings.ToLower(d), "claude") || strings.Contains(strings.ToLower(d), "orbit") {
			t.Errorf("showed %q", d)
		}
	}
	if len(r.dict) == 0 || r.dict[len(r.dict)-1] != "what's the weather in Paris?" {
		t.Errorf("dictating %q", r.dict)
	}
	// misheard: one reading, no votes
	n := r.e.calls
	r.play(2, 2.5)
	r.play(0, 2)
	if !reflect.DeepEqual(r.asked, []string{"what's the weather in Paris?", "what time is it"}) {
		t.Fatalf("asked %q", r.asked)
	}
	if r.e.calls-n > 12 {
		t.Errorf("%d readings of a 2.5 s question", r.e.calls-n)
	}
}

// A pause of 0.8 s inside a question keeps it one stretch; 1.5 s ends it.
func TestSessionAskPauses(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"Orbit, ask Claude, what's the weather like in Paris tomorrow"}, secs: 3.5},
		2: {finals: []string{"Orbit, ask Claude what's the weather"}, secs: 2}, 3: {finals: []string{"in Paris"}, secs: 1}})
	r.play(1, 2)
	r.play(0, 0.8)
	r.play(1, 1.5)
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked, []string{"what's the weather like in Paris tomorrow"}) || r.starts != 1 {
		t.Fatalf("0.8 s pause: asked %q, %d starts", r.asked, r.starts)
	}
	r.play(2, 2)
	r.play(0, 1.5)
	r.play(3, 1)
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked[1:], []string{"what's the weather"}) || len(r.said) != 0 {
		t.Fatalf("1.5 s pause: asked %q, said %v", r.asked, r.said)
	}
}

func TestSessionAskThenQuestion(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"Orbit, ask Claude."}, secs: 1.2},
		2: {finals: []string{"What's the capital of France?"}, secs: 2}})
	r.play(1, 1.2)
	r.play(0, 1.5)
	if len(r.asked) != 0 || r.starts != 1 || len(r.dict) == 0 || r.dict[len(r.dict)-1] != "" {
		t.Fatalf("prefix alone: asked %q, %d starts, dictating %q", r.asked, r.starts, r.dict)
	}
	r.play(2, 2)
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked, []string{"What's the capital of France?"}) || r.starts != 1 {
		t.Fatalf("asked %q, %d starts", r.asked, r.starts)
	}
	// the wait is over: the next thing said without "Orbit" is nobody's business
	r.play(2, 2)
	r.play(0, 1.5)
	if len(r.asked) != 1 {
		t.Fatalf("asked again: %q", r.asked)
	}
	// the prefix alone, then nothing: the island lets go after a few seconds
	r.live = nil
	r.play(1, 1.2)
	r.play(0, 8)
	if len(r.live) == 0 || r.live[len(r.live)-1] != "" || len(r.asked) != 1 {
		t.Fatalf("still waiting: live %q asked %q", r.live, r.asked)
	}
}

func TestSessionFollowUp(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"And what about Germany?"}, secs: 1.5}, 2: {finals: []string{"Orbit, pause"}, secs: 1},
		3: {finals: []string{"Orbit, ask Claude who won"}, secs: 1.6}, 4: {finals: []string{"hm"}, secs: 0.2},
		5: {finals: []string{"Orbit"}, secs: 0.6}, 6: {finals: []string{"Pause"}, secs: 0.6}})
	r.play(1, 1.5) // window closed: nobody's business
	r.play(0, 1.5)
	if len(r.asked) != 0 || len(r.said) != 0 {
		t.Fatalf("window closed: asked %q", r.asked)
	}
	r.followUp = true
	r.play(1, 1.5)
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked, []string{"And what about Germany?"}) {
		t.Fatalf("follow-up: asked %q", r.asked)
	}
	r.play(2, 1) // "Orbit, …" is a command as usual, with no dictation hold
	r.play(0, 0.5)
	if !reflect.DeepEqual(r.runs(), []string{"intent|pause"}) || len(r.asked) != 1 {
		t.Fatalf("a command in the window: ran %v, asked %q", r.runs(), r.asked)
	}
	r.play(0, 1)
	r.play(5, 0.6) // "Orbit … pause", read as two stretches: still a command
	r.play(0, 0.6)
	r.play(6, 0.6)
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.runs(), []string{"intent|pause", "intent|pause"}) || len(r.asked) != 1 {
		t.Fatalf("Orbit, then a command in the window: ran %v, asked %q", r.runs(), r.asked)
	}
	r.play(0, 1)
	r.play(3, 1.6) // or a new ask
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked[1:], []string{"who won"}) {
		t.Fatalf("a new ask in the window: %q", r.asked)
	}
	r.play(4, 0.2) // a cough isn't a question
	r.play(0, 1.5)
	if len(r.asked) != 2 {
		t.Fatalf("a cough: %q", r.asked)
	}
	r.followUp = false
	r.play(1, 1.5)
	r.play(0, 1.5)
	if len(r.asked) != 2 {
		t.Fatalf("window closed again: %q", r.asked)
	}
}

// While Orbit reads an answer aloud the microphone hears it: what doesn't start with "Orbit" is dropped (not a
// follow-up, not an answer to "Did you mean…?", not shown) during it and for echoTail after, even when the stretch
// runs on past it; "Orbit, stop" still works; after it the follow-up is taken as usual.
func TestSessionEcho(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"It's sunny in Paris, about twenty one degrees."}, secs: 3},
		2: {finals: []string{"Orbit, stop"}, secs: 1}, 3: {finals: []string{"And what about tomorrow?"}, secs: 1.5},
		4: {finals: []string{"Yes."}, secs: 0.4}})
	playing, asking, answers := true, false, []string(nil)
	r.s.Playing = func() bool { return playing }
	r.s.Asking, r.s.Answer = func() bool { return asking }, func(t string) { answers = append(answers, t) }
	r.followUp = true
	shown := func() bool {
		for _, l := range r.live {
			if l != "" {
				return true
			}
		}
		return len(r.dict) > 0
	}
	r.play(1, 3) // Orbit's own voice, in the follow-up window
	r.play(0, 1.5)
	r.play(3, 1.5) // someone talking over it
	r.play(0, 1.5)
	if len(r.asked) != 0 || len(r.said) != 0 || shown() {
		t.Fatalf("while speaking: asked %q, said %v, live %q, dictating %q", r.asked, r.said, r.live, r.dict)
	}
	asking = true // "Did you mean…?" is up: an answer without "Orbit" isn't taken either
	r.play(4, 0.4)
	r.play(0, 1.5)
	asking = false
	if len(answers) != 0 {
		t.Fatalf("answered %q", answers)
	}
	r.play(2, 1) // the wake word still works
	r.play(0, 1)
	if !reflect.DeepEqual(r.runs(), []string{"intent|pause"}) || len(r.asked) != 0 {
		t.Fatalf("Orbit, stop: ran %v, asked %q", r.runs(), r.asked)
	}
	r.play(3, 0.8) // a stretch that starts while Orbit speaks and ends after: still dropped
	playing = false
	r.play(3, 0.7)
	r.play(0, 1.5)
	if len(r.asked) != 0 {
		t.Fatalf("a stretch begun during playback: asked %q", r.asked)
	}
	r.live, r.dict = nil, nil
	playing = true // one that starts just after it stopped (within echoTail): dropped too
	r.play(0, 0.1)
	playing = false
	r.play(0, 0.1)
	r.play(3, 1.5)
	r.play(0, 1.5)
	if len(r.asked) != 0 || shown() {
		t.Fatalf("just after playback: asked %q, dictating %q", r.asked, r.dict)
	}
	r.play(3, 1.5) // after it: the follow-up as usual
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked, []string{"And what about tomorrow?"}) {
		t.Fatalf("after playback: asked %q", r.asked)
	}
	asking = true
	r.play(4, 0.4)
	r.play(0, 1.5)
	if !reflect.DeepEqual(answers, []string{"Yes."}) {
		t.Fatalf("after playback: answered %q", answers)
	}
}

// With speakers, Orbit's voice keeps the detector on: "Orbit, stop" said over it lands in the middle of a long stretch.
// It stops Orbit as soon as a reading of the stretch's newest audio has it (not when the stretch ends); the wake word
// in the answer without a stop word, or a stop word without the wake word, does nothing; a long stretch is read for it
// at a flat cost.
func TestSessionStopOverVoice(t *testing.T) {
	r := newAskRig(map[int]*utter{
		1: {finals: []string{"It's sunny in Paris, about twenty one degrees, and dry all week long."}, secs: 9},
		2: {finals: []string{"and dry all Orbit stop week long"}, secs: 1}, // the newest audio as read: voice and person
		3: {finals: []string{"you can always ask Orbit anything about the weather"}, secs: 2},
		4: {finals: []string{"please stop the music in the kitchen"}, secs: 2},
		5: {finals: []string{"Orbit, never mind."}, secs: 1},
	})
	playing, stopped, stoppedAt := true, 0, 0
	r.s.Playing = func() bool { return playing }
	r.s.Stops = []string{"stop", "cancel", "never mind", "nevermind"}
	r.s.Stop = func() bool { stopped++; stoppedAt = r.s.now; playing = false; return true }
	r.play(1, 2) // Orbit speaks …
	if stopped != 0 {
		t.Fatal("stopped by Orbit's own voice")
	}
	from := r.s.now
	r.play(2, 1) // … "Orbit, stop" over it …
	if stopped != 1 || stoppedAt-from > stopEvery+Rate/10 {
		t.Fatalf("stopped %d times, %.2f s after it began", stopped, float64(stoppedAt-from)/Rate)
	}
	r.play(1, 1) // … the stretch runs on a moment (the voice's echo), then ends
	r.play(0, 1.5)
	if stopped != 1 || len(r.said) != 0 || len(r.asked) != 0 {
		t.Fatalf("after the stop: stopped %d, said %v, asked %q", stopped, r.said, r.asked)
	}
	// the wake word in the answer, without a stop word; a stop word without the wake word: nothing
	playing = true
	r.play(3, 2)
	r.play(4, 2)
	r.play(0, 1.5)
	if stopped != 1 || len(r.said) != 0 || len(r.asked) != 0 {
		t.Fatalf("wake or stop alone: stopped %d, said %v, asked %q", stopped, r.said, r.asked)
	}
	// "Orbit, never mind" at the start of a stretch that goes on (the voice over it): as soon as it's said, not when
	// the stretch ends
	r.play(5, 1.6)
	if stopped != 2 {
		t.Fatalf("never mind: stopped %d", stopped)
	}
	r.play(0, 1.5)
	if len(r.said) != 0 {
		t.Fatalf("never mind also ran %v", r.said)
	}
	// a long stretch over the voice: read for it every stopEvery, never more than stopWindow at a time
	playing = true
	r.play(1, 4)
	calls, longest := r.e.calls, r.e.longest
	r.e.longest = 0
	r.play(1, 4)
	if n := r.e.calls - calls; n > 4*Rate/stopEvery+1 || r.e.longest > stopWindow {
		t.Fatalf("4 s of a long stretch: %d readings, the longest %.1f s (before: %.1f s)", n, float64(r.e.longest)/Rate, float64(longest)/Rate)
	}
	r.play(0, 1.5)
	if stopped != 2 {
		t.Fatalf("Orbit's voice alone stopped it: %d", stopped)
	}
}

// The prefix only in the reading at the end (the listener fell behind, or the model only got it then): the stretch is
// held open as a question all the same, and speech within the pause carries on.
func TestSessionAskLate(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"Orbit, ask Claude what's up"}, partial: "uh", secs: 1.5},
		2: {finals: []string{"Orbit, ask Claude what's up with the weather"}, partial: "uh", secs: 1}})
	r.play(1, 1.5)
	r.play(0, 0.6)
	if len(r.asked) != 0 || r.starts != 1 {
		t.Fatalf("asked %q before 1.2 s of quiet, %d starts", r.asked, r.starts)
	}
	r.play(0, 0.8)
	if !reflect.DeepEqual(r.asked, []string{"what's up"}) || r.starts != 1 {
		t.Fatalf("asked %q, %d starts", r.asked, r.starts)
	}
	r.play(0, 1)
	r.play(1, 1.5)
	r.play(0, 0.6)
	r.play(2, 1) // more after the pause: the same question
	r.play(0, 1.5)
	if !reflect.DeepEqual(r.asked[1:], []string{"what's up with the weather"}) || r.starts != 2 {
		t.Fatalf("asked %q, %d starts", r.asked, r.starts)
	}
}

// A long question is one stretch (up to 30 s), and reading it for the island stays cheap.
func TestSessionAskLong(t *testing.T) {
	long := "Orbit, ask Claude " + strings.Repeat("and then the story goes on ", 12) + "the end"
	r := newAskRig(map[int]*utter{1: {finals: []string{long}, secs: 25}, 2: {finals: []string{"blah blah"}, secs: 40}})
	r.play(1, 25)
	r.play(0, 1.5)
	want, _ := Ask(long, nil)
	if !reflect.DeepEqual(r.asked, []string{want}) {
		t.Fatalf("asked %q", r.asked)
	}
	if secs := float64(r.e.read) / Rate; secs > 300 {
		t.Errorf("read %.0f s of audio for a 25 s question", secs)
	}
	if n := len(r.dict); n < 10 {
		t.Errorf("the island had the words %d times", n)
	}
	// longer than 30 s is cut there
	r2 := newAskRig(map[int]*utter{1: {finals: []string{"Orbit ask Claude blah"}, partial: long, secs: 40}})
	r2.play(1, 30.3)
	r2.play(0, 2)
	if len(r2.asked) != 1 {
		t.Fatalf("40 s: asked %q", r2.asked)
	}
	if v := r2.s.VAD.(*fakeVAD); v.resets < 1 {
		t.Fatal("not cut at 30 s")
	}
}

// With asking on, commands work exactly as before: same result, same moment (no dictation hold).
func TestSessionAskKeepsCommands(t *testing.T) {
	us := func() map[int]*utter {
		return map[int]*utter{1: {finals: []string{"Orbit, next track."}, secs: 1.4},
			2: {finals: []string{"Orbit next stke", "Orbit next stke.", "Orbit next trck"}, partial: "orrbit next strike", secs: 1.3},
			3: {finals: []string{"Orbit."}, secs: 0.5}, 4: {finals: []string{"volume up"}, secs: 0.8}}
	}
	plain, asks := newRig(us()), newAskRig(us())
	for _, r := range []*rig{plain, asks.rig} {
		r.play(0, 1)
		r.play(1, 1.4)
		r.play(0, 0.5)
		if len(r.said) != 1 {
			t.Fatalf("not run after 0.5 s of quiet: %v", r.runs())
		}
		r.play(0, 1)
		r.play(2, 1.3)
		r.play(0, 1)
		r.play(3, 0.5)
		r.play(0, 1.5)
		r.play(4, 0.8)
		r.play(0, 0.6)
	}
	if !reflect.DeepEqual(plain.runs(), asks.runs()) || !reflect.DeepEqual(plain.live, asks.live) || plain.e.calls != asks.e.calls {
		t.Fatalf("plain ran %v (live %q, %d readings), with asking %v (live %q, %d readings)", plain.runs(), plain.live, plain.e.calls,
			asks.runs(), asks.live, asks.e.calls)
	}
	if !reflect.DeepEqual(plain.runs(), []string{"intent|next", "intent|next", "intent|volume_up"}) || len(asks.asked) != 0 || asks.starts != 0 {
		t.Fatalf("ran %v, asked %q", plain.runs(), asks.asked)
	}
}

// ---- "Orbit, <command>" in the middle of speech ------------------------------------------------------------

// shownAny reports whether the island had anything.
func (r *rig) shownAny() bool {
	for _, l := range r.live {
		if l != "" {
			return true
		}
	}
	return false
}

// Talk, "Orbit, pause", more talk, all one stretch (dictating to another app): pause runs once, while the talk goes on.
// Ordinary talk with the word in it runs and shows nothing; two commands in one long stretch both run.
func TestSessionMidSpeech(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"so I think we should ship it on friday orbit pause and then tell the team about it and the plan"}, secs: 8.4, timed: true},
		2: {finals: []string{"the satellite is in orbit now and it will stay there for years honestly orbit is a nice app and I use it every day"}, secs: 9, timed: true},
		3: {finals: []string{"we were talking about the roadmap orbit next track and the plan is to hire two more people for the design team later orbit mute we can wrap up"}, secs: 8.7, timed: true},
	})
	r.play(0, 1)
	start := r.s.now
	r.play(1, 4.4) // … "orbit pause" said
	if len(r.said) != 0 {
		t.Fatalf("ran %v before the command was said in full", r.runs())
	}
	r.play(1, 2)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|pause"}) || r.said[0].Heard != "Orbit pause" {
		t.Fatalf("while speaking: ran %v (%+v)", got, r.said)
	}
	if d := float64(r.saidAt[0]-start)/Rate - 4.4; d > float64(midEvery+midAgain)/Rate+0.1 {
		t.Errorf("ran %.2f s after it was said", d)
	}
	r.play(1, 2)
	r.play(0, 1)
	if len(r.said) != 1 || r.shownAny() {
		t.Fatalf("after the stretch: ran %v, live %q", r.runs(), r.live)
	}
	r.play(2, 9)
	r.play(0, 1)
	if len(r.said) != 1 || r.shownAny() {
		t.Fatalf("ordinary talk: ran %v, live %q", r.runs(), r.live)
	}
	r.play(3, 8.7)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|pause", "intent|next", "intent|mute"}) {
		t.Fatalf("two commands: ran %v", got)
	}
	r.play(0, 1)
	if len(r.said) != 3 || r.shownAny() {
		t.Fatalf("two commands, after: ran %v, live %q", r.runs(), r.live)
	}
}

// A command is run once it's said in full: "orbit volume" runs nothing while "up" is still coming, "orbit stop" isn't
// pause when "ringing" follows. Words after the wake word that aren't a sure command do nothing, and nothing is asked.
func TestSessionMidFinished(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"we were talking about it and orbit volume up then the rest of it was fine"}, secs: 6, timed: true},
		2: {finals: []string{"my phone keeps orbit stop ringing so we can talk now"}, secs: 4.8, timed: true}, // "stop" alone in a few readings
		3: {finals: []string{"so I told him orbit volume is way too loud in here honestly"}, secs: 4.8, timed: true},
	})
	r.play(0, 1)
	start := r.s.now
	r.play(1, 6)
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|volume_up"}) {
		t.Fatalf("ran %v", got)
	}
	if up := start + Rate*34/10; r.saidAt[0] < up { // the middle of "up"
		t.Fatalf("ran %.2f s before \"up\" was said", float64(up-r.saidAt[0])/Rate)
	}
	r.play(2, 4.8)
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|volume_up", "intent|stop_ring"}) {
		t.Fatalf("ran %v", got)
	}
	r.play(3, 4.8)
	r.play(0, 1)
	if len(r.said) != 2 || r.shownAny() {
		t.Fatalf("unsure: ran %v, live %q", r.runs(), r.live)
	}
}

// In the middle of speech only commands count: no question for Claude, no answer to "Did you mean…?"; a stop word
// stops Claude's answer. Over Orbit's own voice only the stop words count, as before.
func TestSessionMidOnlyCommands(t *testing.T) {
	r := newAskRig(map[int]*utter{
		1: {finals: []string{"and then I said orbit ask claude what time is it right now okay"}, secs: 5.2, timed: true},
		2: {finals: []string{"so I was saying orbit yes that is right and more"}, secs: 4, timed: true},
		3: {finals: []string{"that is enough for now orbit cancel and let us move on"}, secs: 4.8, timed: true},
		4: {finals: []string{"its sunny in paris today orbit pause and it stays dry all week"}, secs: 5.2, timed: true},
	})
	asking, answers, stopped, playing := false, []string(nil), 0, false
	r.s.Asking, r.s.Answer = func() bool { return asking }, func(t string) { answers = append(answers, t) }
	r.s.Stops, r.s.Stop = []string{"stop", "cancel", "never mind", "nevermind"}, func() bool { stopped++; return true }
	r.s.Playing = func() bool { return playing }
	r.play(0, 1)
	r.play(1, 5.2)
	r.play(0, 1.5)
	if len(r.asked) != 0 || r.starts != 0 || len(r.dict) != 0 || len(r.said) != 0 || r.shownAny() {
		t.Fatalf("ask Claude: asked %q, %d starts, dictating %q, ran %v", r.asked, r.starts, r.dict, r.runs())
	}
	asking = true
	r.play(2, 4)
	r.play(0, 1.5)
	asking = false
	if len(answers) != 0 || len(r.said) != 0 {
		t.Fatalf("a question up: answered %q, ran %v", answers, r.runs())
	}
	r.play(3, 4.8)
	if stopped != 1 {
		t.Fatalf("cancel: stopped %d", stopped)
	}
	r.play(0, 1.5)
	if stopped != 1 || len(r.said) != 0 {
		t.Fatalf("cancel, after: stopped %d, ran %v", stopped, r.runs())
	}
	playing = true // Orbit's voice: "Orbit, pause" in it is no command
	r.play(4, 5.2)
	playing = false
	r.play(0, 1.5)
	if len(r.said) != 0 || stopped != 1 {
		t.Fatalf("over Orbit's voice: ran %v, stopped %d", r.runs(), stopped)
	}
}

// A command said just before a long stretch is cut (maxStretch) runs once, not lost between the two stretches.
func TestSessionMidAtCut(t *testing.T) {
	talk := strings.TrimSpace(strings.Repeat("and the story goes on ", 6))
	r := newRig(map[int]*utter{1: {finals: []string{talk + " orbit mute and then we went home after that"}, secs: 12, timed: true}})
	r.play(0, 1)
	r.play(1, 12) // 0.3 s a word: "mute" ends 9.6 s in, the stretch is cut about 0.15 s later
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|mute"}) {
		t.Fatalf("ran %v", got)
	}
}

// A long stretch of other speech is read once a second for a command, its newest few seconds only.
func TestSessionMidCost(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{strings.TrimSpace(strings.Repeat("and the story goes on ", 6))}, secs: 9.5, timed: true}})
	r.play(1, 4)
	calls := r.e.calls
	r.e.longest = 0
	r.play(1, 4)
	if n := r.e.calls - calls; n > 4*Rate/midEvery+1 || r.e.longest > midWindow {
		t.Fatalf("4 s of other speech: %d readings, the longest %.1f s", n, float64(r.e.longest)/Rate)
	}
}

// Turned off (Mid false), the same talk with "Orbit, pause" in it runs nothing, shows nothing, and isn't read after
// its first few seconds: only a stretch that starts with the wake word is a command, as before.
func TestSessionMidOff(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"so I think we should ship it on friday orbit pause and then tell the team about it and the plan"}, secs: 8.4, timed: true},
		2: {finals: []string{"Orbit, pause."}, secs: 1.2},
	})
	r.s.Mid = false
	r.play(0, 1)
	r.play(1, 3)
	calls := r.e.calls
	r.play(1, 5.4)
	if r.e.calls != calls {
		t.Fatalf("read %d times after the first seconds", r.e.calls-calls)
	}
	r.play(0, 1)
	if len(r.said) != 0 || r.shownAny() {
		t.Fatalf("ran %v, live %q", r.runs(), r.live)
	}
	r.play(2, 1.2)
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|pause"}) {
		t.Fatalf("at the start: ran %v", got)
	}
}

// In the middle of speech a learned alias is the wake word only when it's one word: "or wait, play it again" is talk.
// At the start of a stretch the two-word one still works.
func TestSessionMidAliases(t *testing.T) {
	r := newRig(map[int]*utter{
		1: {finals: []string{"we could ship it on friday or wait play it again and then tell the team about the plan"}, secs: 6.4, timed: true},
		2: {finals: []string{"or wait play"}, secs: 1.2},
		3: {finals: []string{"so we went there and albert pause and then we came back home after that"}, secs: 6, timed: true},
	})
	r.s.Aliases = []string{"or wait", "albert"}
	r.play(0, 1)
	r.play(1, 6.4)
	r.play(0, 1)
	if len(r.said) != 0 {
		t.Fatalf("two-word alias mid-speech: ran %v", r.runs())
	}
	r.play(2, 1.2)
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|play"}) {
		t.Fatalf("two-word alias at the start: ran %v", got)
	}
	r.play(3, 6)
	r.play(0, 1)
	if got := r.runs(); !reflect.DeepEqual(got, []string{"intent|play", "intent|pause"}) {
		t.Fatalf("one-word alias mid-speech: ran %v", got)
	}
}

// A command early in a long stretch that the readings while it went on missed doesn't run when the stretch ends, many
// seconds after it was said: the end only reads the newest midWindow for one.
func TestSessionMidNotLate(t *testing.T) {
	r := newRig(map[int]*utter{1: {finals: []string{"so I said orbit pause and then we went to the shop and bought some bread and milk and eggs for the week"}, secs: 8, timed: true, hide: "orbit"}})
	r.play(0, 1)
	r.play(1, 8)
	r.play(0, 1)
	if len(r.said) != 0 || r.shownAny() {
		t.Fatalf("ran %v, live %q", r.runs(), r.live)
	}
}

// ---- learning, matching, installing -------------------------------------------------------------------

func TestLearn(t *testing.T) {
	if w := WakePart("Hey Orbit, next track", "Hey a bit, next track."); w != "a bit" {
		t.Errorf("wake part %q", w)
	}
	if w := WakePart("Hey Orbit, next track", "a bit next track"); w != "a bit" {
		t.Errorf("lead dropped: %q", w)
	}
	if w := WakePart("Orbit, pause", "pause"); w != "" {
		t.Errorf("nothing before: %q", w)
	}
	got := Learn([]Sample{
		{"Orbit, pause", []string{"albert pause", "orbit pause"}},
		{"Orbit, play", []string{"albert play", "the play"}},
		{"Orbit, volume up", []string{"orbits volume up", "the volume up", "or wait volume up"}},
		{"Orbit, play", []string{"orrbit play", "or wait play"}},
		{"Orbit, mute", []string{"pause mute"}},
	})
	// "orbits" and "orrbit" already count as the wake word
	if want := []string{"albert", "or wait"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("learned %v, want %v", got, want)
	}
}

func TestRank(t *testing.T) {
	targets := []Target{
		{ID: "act:pc1:lock", Label: "Lock Desk", Phrases: []string{"lock desk", "lock desk pc"}},
		{ID: "act:pc1:custom:steam", Label: "Open Steam", Phrases: []string{"open steam"}},
		{ID: "act:pc2:lock", Label: "Lock Laptop", Phrases: []string{"lock laptop"}},
		{ID: "scene:movie", Label: "Movie night", Phrases: []string{"movie night"}},
	}
	for said, want := range map[string]string{
		"open steam":             "act:pc1:custom:steam",
		"launch the steam":       "act:pc1:custom:steam",
		"open steem please":      "act:pc1:custom:steam",
		"movie night":            "scene:movie",
		"log the desk":           "act:pc1:lock",
		"start the movie nights": "scene:movie",
	} {
		r := Rank(said, targets)
		if len(r) == 0 || r[0].ID != want {
			t.Errorf("Rank(%q) = %v, want %s first", said, r, want)
		}
	}
	if r := Rank("what's the weather", targets); len(r) != 0 {
		t.Errorf("unrelated matched %v", r)
	}
	run, ask := Decide(Rank("open steam", targets))
	if run == nil || run.ID != "act:pc1:custom:steam" || ask != nil {
		t.Errorf("sure: %v %v", run, ask)
	}
	run, ask = Decide(Rank("lock", targets)) // desk or laptop?
	if run != nil || len(ask) < 2 {
		t.Errorf("unsure: %v %v", run, ask)
	}
	if Key("Open the Steam, please") != "open steam" {
		t.Error(Key("Open the Steam, please"))
	}
	// the built-in commands as the model wrote them from a real voice
	for said, want := range map[string]string{
		"next trck": Next, "previous track": Previous, "volume up": VolumeUp, "volume down": VolumeDown, "mute": Mute,
		"unmute": Unmute, "lock the PC": Lock, "turn the screen off": ScreenOff, "ring my phone": FindPhone,
		"stop ringing": StopRing, "start focus": FocusOn, "pause": Pause, "play music": Play,
	} {
		run, _ := Decide(Rank(said, builtins()))
		if run == nil || run.ID != "intent|"+want {
			t.Errorf("%q ran %v, want %s", said, run, want)
		}
	}
}

// Test archives (tar.bz2; Go can't write bzip2): rt has lib/onnxruntime.dll "x", lib/sherpa-onnx-c-api.dll "y" and
// lib/onnxruntime.lib; sp has m/model.int8.onnx "m", m/tokens.txt "t" and m/test_wavs/tokens.txt "w".
const (
	rtArchive = "QlpoOTFBWSZTWddu7+AAAIn/hMGAAkBAA++AAggAEX5n3nAAAIAIMAD4Aw0MmQMjEGJk0NMGGhkyBkYgxMmhpgRSJkEmI0xAbTQE8pp+Jy+o9D2NjRKoOeeczAFHdvI42F4ljgSTaVZJaJuSFAkkDJPCSTHVjv0oR16nH7SHU7RNybBXExyy1q0EhIEt9+aTlfyZ0hqkCSSh8GSTsm2SsbE1kFwl5VIqk1uYmNtBLC5KyE8wmSdM04JLeeDpmpf3S4gr3DyYGbzE0NHZad6Dl2KiUtTaky00TtNg4KB/i7kinChIa7d38AA="
	spArchive = "QlpoOTFBWSZTWcuC2pYAAJL/hMGACEBAAf/AAEIQBeZvn8AAAIAIMAD4AwAyaaDIYIaYjRgwAyaaDIYIaYjRgRRIJpNoajRkNqeo0Y01NOY9fEeTg3tY2KlfTxQuQF32+s3cLCsGWjI7WtkbQcBgQJGFkewyOGhMR1983fxGGYufjaDgN4IY445ZVbhDK0GYh4QSDQYLsWRyrGJB5WheO0aBQloO5sluBrG0ZZgdTBrHVUDU3DZT5qGCAchkeZn/dyo4g8qztz6DSh2B75/WsurGo0IBtNBzNlV4F4XGg6yzQt2HAQP8XckU4UJDLgtqWA=="
)

func TestInstall(t *testing.T) {
	rt, _ := base64.StdEncoding.DecodeString(rtArchive)
	sp, _ := base64.StdEncoding.DecodeString(spArchive)
	vad := []byte("vad")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rt":
			w.Write(rt)
		case "/sp":
			w.Write(sp)
		default:
			w.Write(vad)
		}
	}))
	defer srv.Close()
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	old := pkgs
	defer func() { pkgs = old }()
	a, b, c := runtimePkg, speechPkg, vadPkg
	a.url, a.sha256 = srv.URL+"/rt", sum(rt)
	b.url, b.sha256 = srv.URL+"/sp", "bad"
	c.url, c.sha256 = srv.URL+"/vad", sum(vad)
	pkgs = []pkg{a, b, c}

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, legacy[0]), 0o755)
	if err := Install(context.Background(), dir, srv.Client(), nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("bad hash: %v", err)
	}
	if Installed(dir) {
		t.Fatal("installed with a bad model")
	}
	pkgs[1].sha256 = sum(sp)
	var last int64
	if err := Install(context.Background(), dir, srv.Client(), func(d, tot int64) { last = d }); err != nil {
		t.Fatal(err)
	}
	if !Installed(dir) || last != DownloadSize() {
		t.Fatal("not installed", last)
	}
	p := PathsIn(dir)
	for file, want := range map[string]string{filepath.Join(p.Runtime, "onnxruntime.dll"): "x",
		filepath.Join(p.Runtime, "sherpa-onnx-c-api.dll"): "y", p.Model: "m", p.Tokens: "t", p.VAD: "vad"} {
		if got, _ := os.ReadFile(file); string(got) != want {
			t.Errorf("%s = %q, want %q", file, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(p.Runtime, "onnxruntime.lib")); err == nil {
		t.Error("kept a file the engine doesn't load")
	}
	if _, err := os.Stat(filepath.Join(dir, legacy[0])); err == nil {
		t.Error("the old engine's folder is still there")
	}
	if err := Remove(dir); err != nil || Installed(dir) {
		t.Fatal("remove", err)
	}
}

// natArchive is a natural voice: its files in one folder ("du", "te", … each), a README that isn't kept, and a file
// of the right name in the wrong place.
const natArchive = "QlpoOTFBWSZTWWLFeW8AAqR/gMmAAKJQH//ALiccAP5330AImDABmDIDAaAAAaAAAAAAMqbSaekgAAA0ADTEBoBFIQTKn4hMUeo0bU3qj1ADZQ8oep1fKO0vpHhGwEo/X4SATy59Y61lta+ZBU4cL/CJTPbFS9BPETuBItq8V3CXCWoCQAkAlELkM0OSHVDkhvQvQx1kBV6LQ4tIHnwEyEw1SEHSJAIOeedmeefu+1lwg3od8cUNKkISxnKQcV01ITSnq9c0J77K0LNFghrlBD3h6sIETYVic5iKwgOjBEAWBFSQg4enKe1PLMnWvN8qNoq1pNnOMEUkBIQRDTN3PsAvoYrkLUls5V3/38H7xnHTlQ/gmtCl9NBzQyQ0kUvq5NvyQ2BSNhFkjRG2W2ckJwjJG9G91sGFLkLgvQk/7uQvQx3CY4kMU1a6CGgTp2/Mh7WiV+nJC3ajv2CYV4zy1IbpRoEsuQt89tJyQn2EpTCRJwRmd4oH/F3JFOFCQYsV5bw="

// The natural voice is an install of its own: it fetches the runtime only when it's missing, never the listening
// models, and installing or removing it leaves them alone; the runtime stays while either needs it.
func TestInstallNatural(t *testing.T) {
	rt, _ := base64.StdEncoding.DecodeString(rtArchive)
	sp, _ := base64.StdEncoding.DecodeString(spArchive)
	nat, _ := base64.StdEncoding.DecodeString(natArchive)
	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		w.Write(map[string][]byte{"/rt": rt, "/sp": sp, "/nat": nat}[r.URL.Path])
	}))
	defer srv.Close()
	got := func(p string) int { mu.Lock(); defer mu.Unlock(); return hits[p] }
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	oldPkgs, oldNat := pkgs, naturalPkgs
	defer func() { pkgs, naturalPkgs = oldPkgs, oldNat }()
	a, b, c, n := runtimePkg, speechPkg, vadPkg, naturalPkg
	a.url, a.sha256 = srv.URL+"/rt", sum(rt)
	b.url, b.sha256 = srv.URL+"/sp", sum(sp)
	c.url, c.sha256 = srv.URL+"/vad", sum(nil)
	n.url, n.sha256 = srv.URL+"/nat", "bad"
	pkgs, naturalPkgs = []pkg{a, b, c}, []pkg{a, n}

	// listening installed first: the voice fetches only itself
	dir := t.TempDir()
	if err := Install(context.Background(), dir, srv.Client(), nil); err != nil || !Installed(dir) || NaturalInstalled(dir) {
		t.Fatal("listening install", err)
	}
	if NaturalDownloadSize(dir) != naturalPkg.size {
		t.Fatalf("download with the runtime there: %d", NaturalDownloadSize(dir))
	}
	if err := InstallNatural(context.Background(), dir, srv.Client(), nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("bad hash: %v", err)
	}
	if NaturalInstalled(dir) || !Installed(dir) {
		t.Fatal("a bad voice: installed, or listening gone")
	}
	naturalPkgs[1].sha256 = sum(nat)
	var last, total int64
	if err := InstallNatural(context.Background(), dir, srv.Client(), func(d, tot int64) { last, total = d, tot }); err != nil {
		t.Fatal(err)
	}
	if !NaturalInstalled(dir) || !Installed(dir) || last != total {
		t.Fatal("not installed", last, total)
	}
	if got("/rt") != 1 || got("/sp") != 1 || got("/vad") != 1 {
		t.Fatalf("fetched again: %v", hits)
	}
	p := PathsIn(dir)
	for _, f := range NaturalFiles {
		if b, _ := os.ReadFile(filepath.Join(p.Natural, f)); string(b) != f[:2] {
			t.Errorf("%s = %q", f, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(p.Natural, "LICENSE")); string(b) != "MIT" {
		t.Error("the licence isn't kept with the model")
	}
	if _, err := os.Stat(filepath.Join(p.Natural, "README.md")); err == nil {
		t.Error("kept a file the voice doesn't load")
	}
	if b, _ := os.ReadFile(p.Model); string(b) != "m" {
		t.Error("the listening model changed")
	}
	if err := RemoveNatural(dir); err != nil || NaturalInstalled(dir) || !Installed(dir) {
		t.Fatal("remove the voice", err)
	}
	if _, err := os.Stat(p.Natural); err == nil {
		t.Error("the voice is still there")
	}

	// nothing installed: the voice fetches the runtime too, and keeps it while it's there
	dir = t.TempDir()
	if NaturalDownloadSize(dir) != runtimePkg.size+naturalPkg.size {
		t.Fatalf("download without the runtime: %d", NaturalDownloadSize(dir))
	}
	if err := InstallNatural(context.Background(), dir, srv.Client(), nil); err != nil || !NaturalInstalled(dir) || Installed(dir) {
		t.Fatal("voice alone", err)
	}
	if got("/rt") != 2 || got("/sp") != 1 {
		t.Fatalf("fetches: %v", hits)
	}
	if err := Remove(dir); err != nil || !NaturalInstalled(dir) {
		t.Fatal("removing listening took the runtime the voice needs", err)
	}
	if err := RemoveNatural(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(PathsIn(dir).Runtime); err == nil {
		t.Error("the runtime stayed with nothing needing it")
	}
}

// Only base names of known files are ever written, so an archive can't place a file outside its folder.
func TestKeepIsFlat(t *testing.T) {
	for _, p := range []pkg{runtimePkg, speechPkg, naturalPkg} {
		for _, n := range []string{"../../lib/onnxruntime.dll", "a/../../model.int8.onnx", "/abs/tokens.txt", "lib/evil.dll", "x/test_wavs/tokens.txt",
			"../voice.bin", "/voice.bin", "a/b/voice.bin"} {
			if rel := p.keep(n); rel != "" && rel != filepath.Base(rel) {
				t.Errorf("%s keeps %q as %q", p.name, n, rel)
			}
		}
	}
	if naturalPkg.keep("x/voice.bin") != "voice.bin" || naturalPkg.keep("a/b/voice.bin") != "" || naturalPkg.keep("x/README.md") != "" {
		t.Error("the natural voice keeps the wrong files")
	}
	if runtimePkg.keep("lib/evil.dll") != "" || speechPkg.keep("x/test_wavs/tokens.txt") != "" {
		t.Error("kept a file that isn't the engine's")
	}
}
