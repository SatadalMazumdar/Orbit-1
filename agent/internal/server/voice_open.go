// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"orbit/internal/auth"
	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// What a voice command can run (PROTOCOL 49.6): what follows "Orbit" is matched against the built-in commands, what
// the quick launcher can run — every device's actions, custom commands, this PC's shortcuts — and the user's own
// voice commands (config voice.custom). A sure match runs; an unsure one asks on the island ("Did you mean…?") and
// the answer is remembered as the user's own command, so it runs straight away next time.

const (
	voiceAskCard = "voice-ask"
	voiceAskFor  = 15 * time.Second
	voiceRecent  = 8
)

// voiceVerbs are the device actions open commands can run, and how they're said. Never shut down, restart, sign out
// or hibernate by voice.
var voiceVerbs = map[string][]string{
	model.ActLock: {"lock"}, model.ActSleep: {"sleep", "put to sleep"}, model.ActScreenOff: {"turn off screen", "screen off"},
	model.ActMute: {"mute"}, model.ActMuteOn: {"mute"}, model.ActMuteOff: {"unmute", "sound on"},
	model.ActVolumeUp: {"volume up", "louder"}, model.ActVolumeDown: {"volume down", "quieter"},
	model.ActPlayPause: {"play pause", "play", "resume"}, model.ActPauseMedia: {"pause", "stop music"},
	model.ActNext: {"next track", "next", "skip"}, model.ActPrevious: {"previous track", "previous"},
	model.ActRing: {"ring", "find"}, model.ActRingStop: {"stop ringing"}, model.ActWake: {"wake", "wake up", "turn on"},
	model.ActFind: {"find", "ring"}, model.ActKeepAwake: {"keep awake"}, model.ActAllowSleep: {"allow sleep"},
	model.ActSaverOn: {"power saver on", "battery saver on"}, model.ActSaverOff: {"power saver off", "battery saver off"},
}

// voiceTargets is everything an open command can run.
func (s *Server) voiceTargets() []voice.Target {
	c := s.cfg.Get()
	var out []voice.Target
	for _, cmd := range voice.Commands {
		if slices.Contains(c.Voice.Off, cmd.Intent) || cmd.Intent == voice.Sleep && !c.Voice.AllowSleep {
			continue
		}
		out = append(out, voice.Target{ID: "intent|" + cmd.Intent, Label: cmd.Label, Phrases: cmd.Phrases})
	}
	for _, d := range s.reg.Snapshot(false) {
		if d.Hidden || d.Name == "" {
			continue
		}
		self := d.Source == "self" || d.ID == c.ID
		name := strings.ToLower(d.Name)
		for _, a := range d.Actions {
			verbs, ok := voiceVerbs[a]
			if !ok || self && a == model.ActSleep && !c.Voice.AllowSleep {
				continue
			}
			var ph []string
			for _, v := range verbs {
				ph = append(ph, v+" "+name, v+" on "+name)
			}
			out = append(out, voice.Target{ID: "act|" + d.ID + "|" + a, Label: title(verbs[0]) + " " + d.Name, Phrases: ph})
		}
		for _, ca := range d.CustomActions {
			l := strings.ToLower(ca.Label)
			ph := []string{l + " on " + name, l + " " + name}
			label := ca.Label + " on " + d.Name
			if self {
				ph = append(ph, l)
				label = ca.Label
			}
			out = append(out, voice.Target{ID: "act|" + d.ID + "|custom:" + ca.ID, Label: label, Phrases: ph})
		}
	}
	for _, sc := range c.Scenes {
		if sc.Name == "" || slices.ContainsFunc(sc.Steps, func(st model.SceneStep) bool { return model.Destructive[st.Action] }) {
			continue
		}
		n := strings.ToLower(sc.Name)
		out = append(out, voice.Target{ID: "scene|" + sc.ID, Label: "Shortcut: " + sc.Name, Phrases: []string{n, "run " + n}})
	}
	out = append(out, s.xtVoiceTargets()...) // extensions' commands (docs/EXTENSIONS.md)
	// the user's own phrases point at targets above: add them as more ways of saying those
	for _, cu := range c.Voice.Custom {
		if i := slices.IndexFunc(out, func(t voice.Target) bool { return t.ID == cu.Target }); i >= 0 {
			out[i].Phrases = append(out[i].Phrases, strings.ToLower(cu.Phrase))
		}
	}
	return out
}

func title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// voiceRunTarget runs a target and says what happened.
func (s *Server) voiceRunTarget(id string) (string, error) {
	if s.paused() {
		return "", errors.New("Orbit is paused")
	}
	if text, mine, err := s.xtVoiceRun(id); mine { // an extension's command
		return text, err
	}
	f := strings.Split(id, "|")
	switch {
	case len(f) == 2 && f[0] == "intent":
		return s.voiceRun(f[1])
	case len(f) == 3 && f[0] == "act":
		if _, ok := voiceVerbs[f[2]]; !ok && !strings.HasPrefix(f[2], "custom:") {
			return "", errors.New("That can't be done by voice")
		}
		c := s.cfg.Get()
		if f[1] == c.ID && f[2] == model.ActSleep && !c.Voice.AllowSleep {
			return "", errors.New("Sleep by voice is off")
		}
		msg, err := s.voiceAction(f[1], f[2])
		if err != nil {
			return "", err
		}
		return nonEmpty(msg, "Done"), nil
	case len(f) == 2 && f[0] == "scene":
		return s.voiceScene(f[1])
	}
	return "", errors.New("unknown command")
}

// voiceScene runs one of this PC's shortcuts through POST /api/scenes/{id}/run's handler as voicePeer.
func (s *Server) voiceScene(id string) (string, error) {
	ctx, cancel := context.WithTimeout(auth.WithPeer(context.Background(), voicePeer()), voiceActWait)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "/api/scenes/"+id+"/run", bytes.NewReader([]byte("{}")))
	if err != nil {
		return "", err
	}
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = "voice"
	r.SetPathValue("id", id)
	w := &bufferWriter{h: http.Header{}}
	s.runScene(w, r)
	var res struct{ Message, Error string }
	_ = json.Unmarshal(w.body.Bytes(), &res)
	if w.code >= 400 {
		return "", errors.New(nonEmpty(res.Error, http.StatusText(w.code)))
	}
	return nonEmpty(res.Message, "Shortcut started"), nil
}

// command runs one command said to Orbit: its words (c.Rest) and what they match.
func (v *voiceState) command(heard string, c voice.Spoken) {
	s := v.s
	cfg := s.cfg.Get()
	key := voice.Key(c.Rest)
	// a phrase the user taught (typed, or answered when asked) runs as is
	for _, cu := range cfg.Voice.Custom {
		if voice.Key(cu.Phrase) == key && slices.ContainsFunc(c.Rank, func(t voice.Scored) bool { return t.ID == cu.Target }) {
			msg, err := s.voiceRunTarget(cu.Target)
			v.result(heard, cu.Target, msg, err, "")
			return
		}
	}
	run, ask := voice.Decide(c.Rank)
	if target, msg, ok, err := s.voiceSentence(c.Rest, run != nil); ok { // a plain sentence (PROTOCOL 49.11)
		v.result(heard, target, msg, err, "")
		return
	}
	switch {
	case run != nil:
		msg, err := s.voiceRunTarget(run.ID)
		v.result(heard, run.ID, msg, err, "")
	case v.fallback(heard, c): // Claude takes what Orbit isn't sure of (PROTOCOL 49.20, voice_fallback.go)
	case len(ask) > 0:
		v.ask(heard, c.Rest, ask)
	default:
		v.result(heard, "", "", errors.New("Didn't catch “"+voiceClip(c.Rest)+"”"), "warn")
	}
}

// voiceAsked is a "Did you mean…?" waiting for its answer (a tap on the island, or "yes" / "no" / "the second").
type voiceAsked struct {
	heard, rest string
	cands       []voice.Scored
	until       time.Time
	confirm     bool // a command Claude picked that asks first (voice_fallback.go): never learned, logged without words
}

// ask shows "Did you mean…?" on the island with the best guesses; the answer runs and is remembered.
func (v *voiceState) ask(heard, rest string, cands []voice.Scored) {
	s := v.s
	cands = cands[:min(len(cands), 2)]
	var btns []platform.IslandButton
	for i, c := range cands {
		btns = append(btns, platform.IslandButton{ID: c.ID, Label: c.Label, Primary: i == 0})
	}
	btns = append(btns, platform.IslandButton{ID: "", Label: "No"})
	a := &voiceAsked{heard: heard, rest: rest, cands: cands, until: time.Now().Add(voiceAskFor)}
	v.mu.Lock()
	v.shown, v.asked = "", a
	v.mu.Unlock()
	s.HideCard(voiceCardID)
	v.remember(voiceHeard{Heard: heard, Result: "Asked: did you mean " + cands[0].Label + "?", At: s.now()})
	s.ShowCard(platform.IslandCard{ID: voiceAskCard, Kind: "info", Icon: "mic", Title: "Did you mean…?", Text: "“" + voiceClip(rest) + "”",
		Buttons: btns, Sticky: true, Until: a.until}, func(id string) { v.choose(a, id) })
}

// choose answers a: the candidate id, or "" for none of them.
func (v *voiceState) choose(a *voiceAsked, id string) {
	v.mu.Lock()
	open := v.asked == a
	if open {
		v.asked = nil
	}
	v.mu.Unlock()
	i := slices.IndexFunc(a.cands, func(c voice.Scored) bool { return c.ID == id })
	if !open || id == "" || i < 0 {
		return
	}
	if a.confirm {
		v.fallbackRun(a.heard, id)
		return
	}
	msg, err := v.s.voiceRunTarget(id)
	if err == nil {
		v.s.voiceTeach(a.rest, id, a.cands[i].Label)
	}
	v.result(a.heard, id, msg, err, "")
}

// asking reports whether a question is up (the listener then takes the next thing said as its answer).
func (v *voiceState) asking() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.asked != nil && time.Now().After(v.asked.until) {
		v.asked = nil
	}
	return v.asked != nil
}

// Words that answer "Did you mean…?".
var (
	voiceYes    = []string{"yes", "yeah", "yep", "yup", "correct", "right", "sure", "okay", "ok", "first", "one"}
	voiceSecond = []string{"second", "two", "other", "latter"}
	voiceNo     = []string{"no", "nope", "neither", "none", "cancel", "nothing", "stop", "never"}
)

// answer takes what was said while a question is up: "yes" / "the first one", "the second", "no", or one of the
// choices by name. Anything else leaves the question up.
func (v *voiceState) answer(text string) {
	v.mu.Lock()
	a := v.asked
	v.mu.Unlock()
	if a == nil {
		return
	}
	w := voice.Words(text)
	has := func(set []string) bool {
		return slices.ContainsFunc(w, func(x string) bool { return slices.Contains(set, x) })
	}
	id, ok := "", true
	switch {
	case has(voiceNo):
	case len(a.cands) > 1 && has(voiceSecond):
		id = a.cands[1].ID
	case has(voiceYes):
		id = a.cands[0].ID
	default:
		ts := make([]voice.Target, len(a.cands))
		for i, c := range a.cands {
			ts[i] = c.Target
		}
		run, _ := voice.Decide(voice.Rank(text, ts))
		if ok = run != nil; ok {
			id = run.ID
		}
	}
	if !ok {
		return
	}
	v.s.HideCard(voiceAskCard)
	if id == "" {
		v.choose(a, "")
		return
	}
	go v.choose(a, id) // off the listening loop: an action can take seconds
}

// voiceClip shortens what was said for a card.
func voiceClip(s string) string {
	if r := []rune(s); len(r) > 40 {
		return string(r[:39]) + "…"
	}
	return s
}

// voiceTeach remembers that rest means target (an answer to "Did you mean…?").
func (s *Server) voiceTeach(rest, target, label string) {
	key := voice.Key(rest)
	_, err := s.cfg.Update(func(c *config.Config) error {
		c.Voice.Custom = slices.DeleteFunc(c.Voice.Custom, func(cu config.VoiceCommand) bool { return voice.Key(cu.Phrase) == key })
		if len(c.Voice.Custom) >= config.MaxVoiceCustom {
			c.Voice.Custom = c.Voice.Custom[1:] // the oldest goes
		}
		c.Voice.Custom = append(c.Voice.Custom, config.VoiceCommand{Phrase: rest, Target: target, Label: label, Learned: true})
		return nil
	})
	if err != nil {
		logf("voice: remember %q: %v", rest, err)
	}
}

// result shows how a command went on the island and keeps it in the recent list.
func (v *voiceState) result(heard, target, msg string, err error, accent string) {
	s := v.s
	text := msg
	if err != nil {
		text = err.Error()
		if accent == "" {
			accent = "bad"
		}
	}
	logf("voice: %q → %s: %s", heard, nonEmpty(target, "?"), text)
	v.mu.Lock()
	v.shown = ""
	v.mu.Unlock()
	v.remember(voiceHeard{Heard: heard, Intent: strings.TrimPrefix(target, "intent|"), Result: text, OK: err == nil, At: s.now()})
	if err == nil && target == "intent|"+voice.MeetingAnswer { // Claude's pill says what happens
		return
	}
	s.ShowCard(platform.IslandCard{ID: voiceCardID, Kind: "info", Icon: "mic", Style: voiceCardStyle, Text: text,
		Accent: accent, Until: time.Now().Add(voiceShowDone)}, nil)
}

// remember keeps h as the last heard and in the recent list.
func (v *voiceState) remember(h voiceHeard) {
	v.set(func(st *voiceStatus) {
		st.Last = &h
		st.Recent = append([]voiceHeard{h}, st.Recent...)
		if len(st.Recent) > voiceRecent {
			st.Recent = st.Recent[:voiceRecent]
		}
	})
}
