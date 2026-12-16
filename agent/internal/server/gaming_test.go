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
	gameAutoInstant(t)
	oldViews, oldTrim, oldEvery := gameFreeViews, gameTrim, devicesEvery
	t.Cleanup(func() { gameFreeViews, gameTrim, devicesEvery = oldViews, oldTrim, oldEvery })
	devicesEvery = time.Hour // the device feed doesn't publish the config changes after the test
	gameFreeViews = func() { f.views.Add(1) }
	gameTrim = func() { f.trims.Add(1) }
	e.srv.opt.GameRunning = f.game.Load
	e.cfg.Update(func(c *config.Config) error { c.Agents.Gaming.Auto = true; return nil })
	return f
}

// gameAutoInstant lets the automatic switch follow the full-screen signal at the next gameStep (no hold), for the
// tests that aren't about the hold.
func gameAutoInstant(t *testing.T) {
	oldOn, oldOff := gameAutoOn, gameAutoOff
	t.Cleanup(func() { gameAutoOn, gameAutoOff = oldOn, oldOff })
	gameAutoOn, gameAutoOff = 0, 0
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

// A meeting that is on keeps a full-screen window from turning gaming mode on (a full-screen call is not a game), so
// the meeting and the voice it needs carry on. Switched on by hand, gaming mode ends a meeting the normal way: a
// recording is saved, and the island says why.
func TestGamingRunningMeeting(t *testing.T) {
	re := newRecEnv(t)
	f := newGameFakes(t, re.env)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.AskOff = true; return nil }) // records at once
	if err := re.v.meetStart(); err != nil {
		t.Fatal(err)
	}
	r := re.v.meetNow()
	meetSpeak(r, 1, 0.5)

	f.game.Store(true) // something goes full screen
	re.srv.gameStep()
	if re.srv.gameOn() {
		t.Fatal("full screen during a meeting turned gaming mode on")
	}
	if re.v.meetNow() != r || !r.rec.recording() {
		t.Fatal("full screen stopped the meeting")
	}
	if re.v.gameRest() {
		t.Fatal("voice rests while the meeting needs it")
	}
	if c := re.conv(0); c != nil && !c.Alive() {
		t.Fatal("Claude Code ended while the meeting may ask it")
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

// gameClock steps the server's clock for the automatic switch's hold, running gameStep every gameTick as
// watchGaming does.
type gameClock struct {
	e   *env
	now atomic.Pointer[time.Time]
}

func newGameClock(t *testing.T, e *env) *gameClock {
	c := &gameClock{e: e}
	t0 := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)
	c.now.Store(&t0)
	old := e.srv.opt.Now
	t.Cleanup(func() { e.srv.opt.Now = old })
	e.srv.opt.Now = func() time.Time { return *c.now.Load() }
	return c
}

// run moves the clock on by d, a gameTick at a time, with full screen or not; it says whether gaming mode was on at
// every step (all) and at any step (any).
func (c *gameClock) run(f *gameFakes, d time.Duration, full bool) (all, any bool) {
	f.game.Store(full)
	all = true
	for end := c.now.Load().Add(d); c.now.Load().Before(end); {
		n := c.now.Load().Add(gameTick)
		c.now.Store(&n)
		c.e.srv.gameStep()
		on := c.e.srv.gameOn()
		all, any = all && on, any || on
	}
	return all, any
}

// The automatic switch holds: something full screen on and off (a video, a call window, F11) never flips gaming
// mode; it turns on only after a minute of full screen without a break, and off only after 30 s without. By hand it
// is at once.
func TestGamingAutoHold(t *testing.T) {
	me := newMeetEnv(t, nil)
	f := newGameFakes(t, me.env)
	gameAutoOn, gameAutoOff = time.Minute, 30*time.Second
	c := newGameClock(t, me.env)

	for range 10 { // flapping: 50 s on, 20 s off
		if _, any := c.run(f, 50*time.Second, true); any {
			t.Fatal("50 s of full screen turned gaming mode on")
		}
		if _, any := c.run(f, 20*time.Second, false); any {
			t.Fatal("on while nothing was full screen")
		}
	}
	if _, any := c.run(f, 50*time.Second, true); any {
		t.Fatal("on too early")
	}
	c.run(f, 20*time.Second, true) // 70 s in a row: a minute since it was first seen
	if !me.srv.gameOn() {
		t.Fatal("a minute of full screen didn't turn gaming mode on")
	}
	for range 10 { // short breaks (a game's loading screen, alt-tab) don't turn it off
		if all, _ := c.run(f, 20*time.Second, false); !all {
			t.Fatal("a 20 s break turned gaming mode off")
		}
		if all, _ := c.run(f, 30*time.Second, true); !all {
			t.Fatal("off while full screen")
		}
	}
	if _, any := c.run(f, 40*time.Second, false); !any || me.srv.gameOn() {
		t.Fatal("40 s without full screen didn't turn it off")
	}

	gameHand(t, me.env, true) // by hand: at once
	if !me.srv.gameOn() {
		t.Fatal("by hand isn't at once")
	}
	gameHand(t, me.env, false)
	if me.srv.gameOn() {
		t.Fatal("off by hand isn't at once")
	}
}

// A call or a meeting on keeps the automatic switch off however long something is full screen (a full-screen Teams
// or Meet call is not a game), and the call is offered as usual; it turns it off at once when it starts during a
// game. By hand gaming mode still comes on.
func TestGamingAutoNotInCall(t *testing.T) {
	me := newMeetEnv(t, nil)
	f := newGameFakes(t, me.env)
	gameAutoOn, gameAutoOff = time.Minute, 30*time.Second
	c := newGameClock(t, me.env)
	me.cfg.Update(func(cf *config.Config) error { cf.Voice.Meeting.SetAuto(config.MeetAutoAsk); return nil })

	cc := newCallClock(me)
	cc.hold(20*time.Second, "Teams") // a call is on …
	if _, ok := me.card(callCardID); !ok {
		t.Fatal("the call wasn't offered")
	}
	if _, any := c.run(f, 5*time.Minute, true); any { // … in full screen
		t.Fatal("a full-screen call turned gaming mode on")
	}
	cc.hold(40 * time.Second) // the call ended
	if c.run(f, 2*time.Minute, true); !me.srv.gameOn() {
		t.Fatal("a game after the call didn't turn gaming mode on")
	}
	cc.hold(20*time.Second, "Teams") // a call during a game: gaming mode is off at once
	if me.srv.gameOn() {
		t.Fatal("gaming mode stayed on during a call")
	}
	if _, any := c.run(f, time.Minute, true); any {
		t.Fatal("on again during the call")
	}
	cc.hold(40 * time.Second) // the call ended: the game must hold a minute again
	if me.srv.gameOn() {
		t.Fatal("on at once after the call")
	}

	if err := me.v.meetStart(); err != nil { // a meeting is on (started before the game was full screen)
		t.Fatal(err)
	}
	me.srv.gameStep()
	if _, any := c.run(f, 5*time.Minute, true); any || !me.v.meetOn() {
		t.Fatal("full screen during a meeting turned gaming mode on")
	}
	gameHand(t, me.env, true) // by hand it still comes on, and ends the meeting
	if !me.srv.gameOn() || me.v.meetOn() {
		t.Fatal("by hand during a meeting")
	}
}
