// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/config"
	"orbit/internal/voice"
)

// gameFakes replaces what gaming mode frees outside the server (the web views, the working set) with counters, and
// lets the test say whether a full-screen game runs (the auto switch on).
type gameFakes struct {
	views, trims atomic.Int32
	game         atomic.Bool
}

func newGameFakes(t *testing.T, e *env) *gameFakes {
	f := &gameFakes{}
	oldViews, oldTrim, oldEvery := gameFreeViews, gameTrim, devicesEvery
	t.Cleanup(func() { gameFreeViews, gameTrim, devicesEvery = oldViews, oldTrim, oldEvery })
	devicesEvery = time.Hour // the device feed doesn't publish the config changes after the test
	gameFreeViews = func() { f.views.Add(1) }
	gameTrim = func() { f.trims.Add(1) }
	e.srv.opt.GameRunning = f.game.Load
	e.cfg.Update(func(c *config.Config) error { c.Agents.Gaming.Auto = true; return nil })
	return f
}

// gameHand switches gaming mode on or off by hand, as Settings does, and lets gameStep see it.
func gameHand(t *testing.T, e *env, on bool) {
	t.Helper()
	if err := e.srv.setGaming(on); err != nil {
		t.Fatal(err)
	}
	e.srv.gameStep()
}

// In gaming mode no meeting starts, whichever way it is asked for: the call detector (by itself, or with its offer)
// offers and starts nothing and says why on the island once, the meeting and recording shortcuts, the API, a voice
// command and the quick launcher's hotkey are refused. When gaming mode ends, meetings start again.
func TestGamingNoMeetings(t *testing.T) {
	me := newMeetEnv(t, nil)
	f := newGameFakes(t, me.env)
	gameHand(t, me.env, true)
	if f.views.Load() != 1 || f.trims.Load() == 0 {
		t.Fatalf("web views freed %d times, trimmed %d times", f.views.Load(), f.trims.Load())
	}

	callStarts(me) // a call starts its meeting by itself …
	c := newCallClock(me)
	c.hold(20*time.Second, "Zoom")
	if me.v.meetOn() {
		t.Fatal("a call started a meeting in gaming mode")
	}
	if card, ok := me.card(voiceCardID); !ok || card.Text != gameMeetText {
		t.Fatalf("the island didn't say why: %+v", card)
	}
	if _, ok := me.card(callCardID); ok {
		t.Fatal("Meeting detected in gaming mode")
	}
	me.srv.HideCard(voiceCardID)
	me.cfg.Update(func(cf *config.Config) error { cf.Voice.Meeting.SetAuto(config.MeetAutoAsk); return nil }) // … or asks
	c.hold(20*time.Second, "Zoom", "Teams")
	if _, ok := me.card(callCardID); ok || me.v.meetOn() {
		t.Fatal("a call was offered in gaming mode")
	}
	if _, ok := me.card(voiceCardID); ok {
		t.Fatal("the island said it twice")
	}

	if err := me.v.meetToggle(); err != errGaming || me.v.meetOn() { // the meeting shortcut
		t.Fatalf("meeting shortcut: %v", err)
	}
	if card, _ := me.card(voiceCardID); card.Text != gameMeetText || card.Accent != "bad" {
		t.Fatalf("the shortcut's card %+v", card)
	}
	if err := me.v.recToggle(); err != errGaming || me.v.meetOn() { // the recording shortcut
		t.Fatalf("recording shortcut: %v", err)
	}
	if w := me.req("POST", "/api/voice/meeting/toggle", local, testKey, `{}`); w.Code != 409 || me.v.meetOn() {
		t.Fatalf("API: %d %s", w.Code, w.Body)
	}
	if w := me.req("POST", "/api/voice/meeting", local, testKey, `{"on":true}`); w.Code != 409 || me.v.meetOn() {
		t.Fatalf("Settings' switch: %d %s", w.Code, w.Body)
	}
	if _, err := me.srv.voiceRun(voice.MeetingOn); err == nil || me.v.meetOn() { // "Orbit, start meeting"
		t.Fatalf("voice command: %v", err)
	}
	if me.srv.LauncherHotkey() {
		t.Fatal("the launcher's hotkey was taken for a meeting")
	}

	gameHand(t, me.env, false)
	if err := me.v.meetStart(); err != nil || !me.v.meetOn() {
		t.Fatalf("after gaming mode: %v", err)
	}
}

// A meeting that is on when a full-screen game turns gaming mode on is left alone (and keeps the voice it needs),
// while no new one starts; the launcher's hotkey doesn't answer in it. Switched on by hand, gaming mode ends a meeting
// the normal way: a recording is saved, and the island says why.
func TestGamingRunningMeeting(t *testing.T) {
	re := newRecEnv(t)
	f := newGameFakes(t, re.env)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.AskOff = true; return nil }) // records at once
	if err := re.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	r := re.v.meetNow()
	meetSpeak(r, 1, 0.5)

	f.game.Store(true) // a game starts
	re.srv.gameStep()
	if re.v.meetNow() != r || !r.rec.recording() {
		t.Fatal("a game starting stopped the meeting")
	}
	if re.v.gameRest() {
		t.Fatal("voice rests while the meeting needs it")
	}
	if c := re.conv(0); c != nil && !c.Alive() {
		t.Fatal("Claude Code ended while the meeting may ask it")
	}
	if re.srv.LauncherHotkey() {
		t.Fatal("the launcher's hotkey answered in gaming mode")
	}
	if err := re.v.meetStart(); err != nil || re.v.meetNow() != r { // one is on: nothing happens
		t.Fatalf("start again: %v", err)
	}

	gameHand(t, re.env, true) // now on by hand too
	if re.v.meetOn() || r.rec.now() != recEnded {
		t.Fatalf("still on, or the recording didn't end: %d", r.rec.now())
	}
	if list := re.meetings(t); len(list) != 1 {
		t.Fatalf("recordings %q", list)
	} else if _, err := os.Stat(filepath.Join(re.srv.vaultDir(), recMeetings, list[0], recMeFile)); err != nil {
		t.Fatalf("the recording wasn't kept: %v", err)
	}
	if card, ok := re.card(voiceCardID); !ok || card.Text != gameMeetEnded {
		t.Fatalf("card %+v", card)
	}
	if !re.v.gameRest() {
		t.Fatal("voice doesn't rest once the meeting ended")
	}

	// on by hand from the start: the meeting stops at once
	gameHand(t, re.env, false)
	f.game.Store(false)
	re.srv.gameStep()
	if err := re.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	gameHand(t, re.env, true)
	if re.v.meetOn() {
		t.Fatal("switched on by hand, the meeting went on")
	}
}

// countEngine is the light model, counting loads and closes.
type countEngine struct {
	*fakeVoiceEngine
	closed *atomic.Int32
}

func (e countEngine) Close() { e.closed.Add(1) }

// gameVoiceEnv runs the real listener (voiceState.manage) on a silent fake microphone with the heavy model chosen, counting
// what is loaded and freed.
type gameVoiceEnv struct {
	*meetEnv
	f                   *gameFakes
	loads, closes, mics atomic.Int32
	open                atomic.Int32 // microphones open now
}

func newGameVoiceEnv(t *testing.T, gaming *time.Time) *gameVoiceEnv {
	me := newMeetEnv(t, nil)
	ge := &gameVoiceEnv{meetEnv: me}
	ge.f = newGameFakes(t, me.env)
	oldCap := audioCapture
	t.Cleanup(func() { audioCapture = oldCap })
	vdir := voiceDir() // the models "installed"
	for _, d := range []string{filepath.Base(voice.PathsIn("").Runtime), "parakeet-tdt-ctc-110m-en-int8", "silero-vad-5"} {
		os.MkdirAll(filepath.Join(vdir, d), 0o700)
		os.WriteFile(filepath.Join(vdir, d, ".installed"), nil, 0o600)
	}
	me.set(func() { me.heavyThere = true })
	voiceLoad = func() (voiceEngine, error) {
		ge.loads.Add(1)
		return countEngine{me.eng, &ge.closes}, nil
	}
	audioCapture = func(string, func([]byte)) (audio.Stream, error) {
		ge.mics.Add(1)
		ge.open.Add(1)
		m := &fakeMic{done: make(chan struct{})}
		var once sync.Once
		go func() { <-m.done; once.Do(func() { ge.open.Add(-1) }) }()
		return m, nil
	}
	me.cfg.Update(func(c *config.Config) error {
		c.Voice.Model = config.SpeechHeavy
		c.Agents.Gaming.Until = gaming
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); me.v.manage(ctx) }() // the listener's manager, as startVoice runs it
	t.Cleanup(func() { cancel(); wg.Wait() })
	return ge
}

// loaded: the light model is in memory (loads minus closes), the heavy one, and the microphones open.
func (ge *gameVoiceEnv) loaded() (light, heavy, mics int) {
	l, c := ge.heavy.counts()
	return int(ge.loads.Load() - ge.closes.Load()), l - c, int(ge.open.Load())
}

func (ge *gameVoiceEnv) wait(t *testing.T, what string, light, heavy, mics int) {
	t.Helper()
	meetWait(t, what, func() bool {
		l, h, m := ge.loaded()
		return l == light && h == heavy && m == mics && ge.v.status().Listening == (mics == 1)
	})
	if l, h, m := ge.loaded(); l != light || h != heavy || m != mics {
		t.Fatalf("%s: light %d, heavy %d, microphones %d", what, l, h, m)
	}
}

// Gaming mode unloads the speech models and lets the microphone go, ends Claude Code and the voice, and frees
// memory; when it ends the same models load again by themselves. Quick on and off loads nothing twice and leaks
// nothing.
func TestGamingVoiceRests(t *testing.T) {
	ge := newGameVoiceEnv(t, nil)
	ge.wait(t, "voice on", 1, 1, 1)
	ge.v.claudeAsk("what time is it")
	claudeWait(t, "an answer", func() bool { return ge.conv(0) != nil })
	ge.v.talkWarm()
	trims := ge.f.trims.Load()

	gameHand(t, ge.env, true)
	ge.wait(t, "gaming mode", 0, 0, 0)
	if st := ge.v.status(); !st.Gaming || st.Listening {
		t.Fatalf("status %+v", st)
	}
	claudeWait(t, "Claude Code ended", func() bool { return !ge.conv(0).Alive() })
	ge.v.talk.mu.Lock()
	talking := ge.v.talk.eng != nil
	ge.v.talk.mu.Unlock()
	if talking {
		t.Fatal("the voice stayed loaded")
	}
	meetWait(t, "memory given back by gameStep and the listener's end", func() bool { return ge.f.trims.Load() >= trims+2 })
	if ge.f.trims.Load() < trims+2 {
		t.Fatalf("memory given back %d times", ge.f.trims.Load()-trims)
	}

	gameHand(t, ge.env, false)
	ge.wait(t, "after gaming mode", 1, 1, 1)
	ge.heavy.mu.Lock()
	ids := append([]string(nil), ge.heavy.ids...)
	ge.heavy.mu.Unlock()
	if len(ids) != 2 || ids[1] != config.SpeechHeavy {
		t.Fatalf("models %q", ids)
	}
	if st := ge.v.status(); st.Gaming {
		t.Fatalf("status %+v", st)
	}

	for range 5 { // quickly on and off
		gameHand(t, ge.env, true)
		gameHand(t, ge.env, false)
	}
	ge.wait(t, "after quick switches", 1, 1, 1)

	ge.f.game.Store(true) // a game turns it on
	ge.srv.gameStep()
	ge.wait(t, "a game", 0, 0, 0)
	ge.f.game.Store(false)
	ge.srv.gameStep()
	ge.wait(t, "the game closed", 1, 1, 1)
}

// Started (a restart, a crash) while gaming mode is on, Orbit loads nothing, and loads voice once it ends.
func TestGamingRestart(t *testing.T) {
	until := time.Now().Add(time.Hour).UTC()
	ge := newGameVoiceEnv(t, &until)
	ge.srv.gameStep()
	time.Sleep(100 * time.Millisecond)
	ge.wait(t, "started in gaming mode", 0, 0, 0)
	if ge.loads.Load() != 0 || ge.mics.Load() != 0 {
		t.Fatalf("loaded %d, microphones %d", ge.loads.Load(), ge.mics.Load())
	}
	gameHand(t, ge.env, false)
	ge.wait(t, "gaming mode ended", 1, 1, 1)
}
