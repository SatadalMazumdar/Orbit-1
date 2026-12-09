// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// Dictation (PROTOCOL 49.18): hold a shortcut (or press one, then again), speak, and the words are typed into the app
// that has the keyboard, like Wispr Flow does, offline and free. Settings → Voice → Dictation, off by default, a
// setting of this PC; Windows only for now (platform/dictkeys.go watches the keys and types).
//
//   - Hold to dictate: listening starts at the press; at the release the words are typed. A press shorter than
//     dictTap types nothing, and neither does one another key joins within dictJoin (Win+Ctrl+D is Windows').
//   - Hands-free: a press starts it, the next press stops it and types; the island has Stop and Cancel.
//
// It hears the microphone chosen for voice commands: the listener's audio while it runs (the listener then acts on
// nothing: no command, no "Did you mean", no question for Claude; a meeting keeps hearing it), else the microphone
// is opened from the press to the stop. Orbit's own voice is never typed (audio captured while it speaks is quiet
// here). voice.Dictation reads it at pauses with the speech model and languages of Settings → Voice; at the stop
// the rest is read and the text tidied (voice.Tidy). It's typed only once no modifier key is down (after dictModsWait
// it shows on the island with Copy instead), and shown with Copy for dictCopyFor when typing can't work there. The
// sound is never kept, the text never logged or written anywhere, and nothing leaves the PC.
//
// Two steps that stay apart: dictListen listens until the stop and returns the tidy text; dictDeliver puts text into
// the app in front. (A linked app may take the text instead one day: dictListen assumes nothing about typing.)
//
//	GET /api/voice/dictation (local) → dictView
//	PUT /api/voice/dictation (local) {on?, hold?, toggle?} → dictView (400 with the reason a choice is refused)

// The two shortcuts' roles (config.VoiceDictation.Hold and Toggle; platform.WatchDictKeys' roles).
const (
	dictHold   = "hold"
	dictToggle = "toggle"
)

const (
	dictCardID    = "dictate"
	dictTap       = 300 * time.Millisecond // a press shorter than this types nothing
	dictJoin      = 600 * time.Millisecond // another key joining within this of the press: a shortcut of Windows or an app
	dictMax       = 5 * time.Minute        // the longest dictation: then it stops as if released
	dictCopyFor   = 30 * time.Second       // the text stays on the island with Copy this long when it couldn't be typed
	dictBatch     = 64                     // characters typed at once (the modifier keys are checked before each)
	dictSaid      = 1600 * time.Millisecond
	dictMaxSample = int(dictMax/time.Second) * voice.Rate
)

// What the island says.
const (
	dictTitle      = "Dictating"
	dictNothing    = "Didn’t catch that"
	dictNoMic      = "Choose a microphone in Settings → Voice first"
	dictMicGone    = "The microphone isn’t connected"
	dictCantType   = "Couldn’t type it here"
	dictKeysHeld   = "Let go of the keys to type: copy it instead"
	dictAdminTitle = "Can’t type into a window run as administrator"
	dictIslandTill = "Click where the text should go, then dictate again"
)

// The parts tests replace.
var (
	dictWatch     = platform.WatchDictKeys
	dictTyper     = platform.TypeText
	dictMods      = platform.ModifiersDown
	dictClock     = time.Now
	dictKeys      = func() []platform.DictKey { return platform.DictKeys }
	dictKeysClash = platform.DictKeysClash
	// typing waits this long for the modifier keys to be let go, looking this often
	dictModsWait, dictModsPoll = 2 * time.Second, 20 * time.Millisecond
)

// dictSuggest are the one-click suggestions under the pickers (never defaults): what the owner asked for.
var dictSuggest = map[string]string{dictHold: "ctrl+win", dictToggle: "ctrl+space"}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/voice/dictation", s.localOnly(s.getDictation))
		s.mux.Handle("PUT /api/voice/dictation", s.localOnly(s.putDictation))
	})
}

// dictState is Dictation's part of voiceState.
type dictState struct {
	mu      sync.Mutex
	changed chan struct{}
	run     *dictRun          // the dictation under way (nil: none)
	tap     *dictRun          // … the listener's audio goes to it
	errs    map[string]string // role → why its shortcut isn't set up (another app has it)
}

// dictRun is one dictation, from the press to the stop.
type dictRun struct {
	mode  string // dictHold or dictToggle
	at    time.Time
	end   chan bool // the stop: true types, false types nothing (the first one counts)
	mu    sync.Mutex
	q     [][]float32 // audio waiting to be read
	n     int         // samples queued in all
	wake  chan struct{}
	shown string // what the card shows
}

// finish stops r; type: the text is typed (false: nothing is). Only the first stop counts.
func (r *dictRun) finish(typeIt bool) {
	select {
	case r.end <- typeIt:
	default:
	}
}

// push queues captured audio (playing: Orbit spoke aloud then: it's heard as quiet, never typed).
func (r *dictRun) push(samples []float32, playing bool) {
	r.mu.Lock()
	if r.n < dictMaxSample+voice.Rate { // past the limit: the run stops on its own
		b := make([]float32, len(samples))
		if !playing {
			copy(b, samples)
		}
		r.q = append(r.q, b)
		r.n += len(b)
	}
	r.mu.Unlock()
	voicePoke(r.wake)
}

// take hands over what's queued.
func (r *dictRun) take() (out [][]float32, n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out, r.q = r.q, nil
	return out, r.n
}

func (d *dictState) poke() chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.changed == nil {
		d.changed = make(chan struct{}, 1)
	}
	return d.changed
}

// ---- the shortcuts ------------------------------------------------------------------------------------------------

// dictManage watches Dictation's shortcuts while it's on with one picked, following config, until ctx ends.
func (v *voiceState) dictManage(ctx context.Context) {
	changed := v.dict.poke()
	v.s.cfg.Watch(func(old, new config.Config) {
		if old.Voice.Dictation != new.Voice.Dictation {
			voicePoke(changed)
		}
		if now := v.s.opt.Now(); new.Privacy.Paused(now) && !old.Privacy.Paused(now) { // PROTOCOL 48: nothing listens then
			go v.dictCancel()
		}
	})
	cur, stop := "", func() {}
	for {
		c := v.s.cfg.Get().Voice.Dictation
		if k := c.Keys(); k != cur {
			stop()
			cur, stop = k, func() {}
			errs := map[string]string{}
			if k != "" {
				var e map[string]error
				stop, e = dictWatch(map[string]string{dictHold: c.Hold, dictToggle: c.Toggle}, v.dictKey)
				for role, err := range e {
					errs[role] = dictKeyErr(role, c, err)
					logf("dictation: the %s shortcut: %v", role, err)
				}
			}
			v.dict.mu.Lock()
			v.dict.errs = errs
			v.dict.mu.Unlock()
			if k == "" { // turned off: one under way ends without typing
				v.dictCancel()
			}
		}
		select {
		case <-ctx.Done():
			stop()
			v.dictCancel()
			return
		case <-changed:
		}
	}
}

// dictKeyErr is why role's shortcut isn't set up, as Settings shows it.
func dictKeyErr(role string, c config.VoiceDictation, err error) string {
	id := c.Hold
	if role == dictToggle {
		id = c.Toggle
	}
	name := id
	if k, ok := dictKeyOf(id); ok {
		name = k.Name
	}
	if errors.Is(err, platform.ErrHotkeyTaken) {
		return name + " is used by another app"
	}
	return "Couldn’t set up " + name
}

func dictKeyOf(id string) (platform.DictKey, bool) {
	i := slices.IndexFunc(dictKeys(), func(k platform.DictKey) bool { return k.ID == id })
	if i < 0 {
		return platform.DictKey{}, false
	}
	return dictKeys()[i], true
}

// dictCancel ends the dictation under way without typing.
func (v *voiceState) dictCancel() {
	v.dict.mu.Lock()
	r := v.dict.run
	v.dict.mu.Unlock()
	if r != nil {
		r.finish(false)
	}
}

// dictKey is what a shortcut did (platform.WatchDictKeys' goroutine, in order).
func (v *voiceState) dictKey(role string, ev platform.DictEvent) {
	now := dictClock()
	v.dict.mu.Lock()
	r := v.dict.run
	v.dict.mu.Unlock()
	switch {
	case ev == platform.DictDown && r == nil:
		v.dictStart(role, now)
	case ev == platform.DictDown && r.mode == dictToggle && role == dictToggle: // the second press
		r.finish(true)
	case r == nil || r.mode != role: // the other shortcut's keys while one runs: nothing
	case ev == platform.DictOther && now.Sub(r.at) < dictJoin: // a shortcut of Windows' or an app's: not dictation
		r.finish(false)
	case ev == platform.DictUp && role == dictHold:
		r.finish(now.Sub(r.at) >= dictTap)
	}
}

// dictWhyNot is why a dictation can't start now ("" when it can).
func (v *voiceState) dictWhyNot() string {
	c := v.s.cfg.Get().Voice
	v.mu.Lock()
	training, installing := v.training > 0, v.st.Installing
	v.mu.Unlock()
	switch {
	case !c.Dictation.On:
		return "Dictation is off"
	case v.s.paused():
		return "Orbit is paused"
	case v.gameRest():
		return "Gaming mode: voice is off"
	case training:
		return "Dictate again once voice training is done"
	case c.Mic == "":
		return dictNoMic
	case installing:
		return "The speech model is still downloading"
	case !voice.Installed(voiceDir()):
		return "Download the speech model in Settings → Voice first"
	}
	return ""
}

// dictStart starts a dictation (mode: the shortcut's role) pressed at at.
func (v *voiceState) dictStart(mode string, at time.Time) {
	if why := v.dictWhyNot(); why != "" {
		v.dictSay(why, "bad")
		return
	}
	r := &dictRun{mode: mode, at: at, end: make(chan bool, 1), wake: make(chan struct{}, 1)}
	v.dict.mu.Lock()
	if v.dict.run != nil {
		v.dict.mu.Unlock()
		return
	}
	v.dict.run = r
	v.dict.mu.Unlock()
	go v.dictGo(r)
}

// dictGo runs a dictation: listen until the stop, then type.
func (v *voiceState) dictGo(r *dictRun) {
	defer func() { // presses while it's typed start nothing
		v.dict.mu.Lock()
		v.dict.run = nil
		v.dict.mu.Unlock()
	}()
	text, ok := v.dictListen(r)
	switch {
	case !ok:
		v.s.HideCard(dictCardID)
	case text == "":
		v.dictSay(dictNothing, "")
	default:
		v.dictDeliver(v.dictClean(text)) // Claude's cleanup first, when it's on (voice_clean.go)
	}
}

// ---- listening ------------------------------------------------------------------------------------------------------

// dictListen listens to r until it's stopped and returns the tidy text; false when it was cancelled (or couldn't
// listen: the island says why). It knows nothing of where the text goes.
func (v *voiceState) dictListen(r *dictRun) (string, bool) {
	c := v.s.cfg.Get().Voice
	v.dictShow(r, "")
	// the audio first, so nothing said while the models load is lost: the listener's, else the microphone's own
	var micDone <-chan struct{}
	if v.status().Listening {
		v.dict.mu.Lock()
		v.dict.tap = r
		v.dict.mu.Unlock()
		defer func() {
			v.dict.mu.Lock()
			v.dict.tap = nil
			v.dict.mu.Unlock()
		}()
	} else {
		st, err := audioCapture(c.Mic, func(b []byte) { r.push(voiceSamples(nil, b), v.talkPlaying()) })
		if err != nil {
			v.dictSay(dictMicGone, "bad")
			return "", false
		}
		defer st.Stop()
		micDone = st.Done()
	}
	eng, err := v.acquire()
	if err != nil {
		logf("dictation: %v", err)
		v.dictSay("Couldn’t load the speech model", "bad")
		return "", false
	}
	defer v.release()
	if c.Heavy() { // the chosen model reads it, as it reads a command (already loaded while voice commands are on)
		if _, why := v.heavyAcquire(c.Speech()); why == "" {
			defer v.heavyRelease()
		} else {
			logf("dictation: %s", why)
		}
	}
	vad, err := eng.Detector()
	if err != nil {
		logf("dictation: %v", err)
		v.dictSay("Couldn’t load the speech model", "bad")
		return "", false
	}
	defer vad.Close()
	final := v.heavyFinal()
	if q := v.heavyQuestion(); q != nil { // Hindi and English chosen: read in both (PROTOCOL 49.15)
		final = q
	}
	d := &voice.Dictation{Engine: eng, VAD: vad, Final: final, Live: func(t string) { v.dictShow(r, t) }}
	limit := time.NewTimer(dictMax + 5*time.Second) // the audio's own count stops it first; this if the audio stops coming
	defer limit.Stop()
	feed := func() bool { // false: the longest dictation is reached
		pieces, n := r.take()
		for _, p := range pieces {
			d.Feed(p)
		}
		return n < dictMaxSample
	}
	for {
		select {
		case typeIt := <-r.end:
			if !typeIt {
				return "", false
			}
			feed()
			v.dictShow(r, d.So())
			return d.Text(), true
		case <-r.wake:
			if !feed() {
				return d.Text(), true
			}
		case <-micDone:
			micDone = nil
			feed()
			return d.Text(), true
		case <-limit.C:
			feed()
			return d.Text(), true
		}
	}
}

// dictTapped is the dictation the listener's audio goes to (nil: none). The listener's goroutine.
func (v *voiceState) dictTapped() *dictRun {
	v.dict.mu.Lock()
	defer v.dict.mu.Unlock()
	return v.dict.tap
}

// ---- the island ----------------------------------------------------------------------------------------------------

// dictShow shows a dictation's card with the words so far: held, the mic pill ("Dictating" until the first word);
// hands-free, a card titled "Dictating" with Stop and Cancel.
func (v *voiceState) dictShow(r *dictRun, text string) {
	r.mu.Lock()
	same := r.shown == text && text != ""
	r.shown = text
	r.mu.Unlock()
	if same {
		return
	}
	until := time.Now().Add(dictMax + time.Minute) // taken away when it ends
	if r.mode == dictHold {
		t := dictTitle
		if text != "" {
			t = dictTail(text)
		}
		v.s.ShowCard(platform.IslandCard{ID: dictCardID, Kind: "info", Icon: "mic", Style: voiceCardStyle, Text: t,
			Accent: "live", Until: until}, nil)
		return
	}
	if text == "" {
		text = "Listening…"
	}
	v.s.ShowCard(platform.IslandCard{ID: dictCardID, Kind: "info", Icon: "mic", Style: platform.CardStyleAnswer,
		Title: dictTitle, Text: text, Tail: true, Accent: "live", Until: until,
		Buttons: []platform.IslandButton{{ID: "stop", Label: "Stop", Primary: true}, {ID: "cancel", Label: "Cancel"}}},
		func(b string) {
			switch b {
			case "stop":
				r.finish(true)
			case "cancel", "": // Cancel, or the card dismissed
				r.finish(false)
			}
		})
}

// dictTail is the end of a long text, as much as the pill shows ("… and then we left").
func dictTail(text string) string {
	r := []rune(text)
	if len(r) <= voiceShowMax {
		return text
	}
	tail := string(r[len(r)-(voiceShowMax-2):])
	if i := strings.IndexByte(tail, ' '); i >= 0 && i < len(tail)-1 {
		tail = tail[i+1:]
	}
	return "… " + tail
}

// dictSay shows a short line on the dictation's card (accent "bad": in red, a little longer).
func (v *voiceState) dictSay(text, accent string) {
	d := dictSaid
	if accent == "bad" {
		d = claudeErrShow
	}
	v.s.ShowCard(platform.IslandCard{ID: dictCardID, Kind: "info", Icon: "mic", Style: voiceCardStyle, Text: text,
		Accent: accent, Until: time.Now().Add(d)}, nil)
}

// dictCopyCard shows text that couldn't be typed with Copy, for dictCopyFor. Copy puts it on this PC's clipboard
// only (marked private: never synced to other devices or kept in the history); Orbit never does that by itself.
func (v *voiceState) dictCopyCard(title, text string) {
	c := platform.IslandCard{ID: dictCardID, Kind: "info", Icon: "mic", Style: platform.CardStyleAnswer, Title: title,
		Text: text, Accent: "warn", Until: time.Now().Add(dictCopyFor),
		Buttons: []platform.IslandButton{{ID: "copy", Label: "Copy", Primary: true}, {ID: "close", Label: "Close"}}}
	v.s.ShowCard(c, func(b string) {
		if b != "copy" || v.s.opt.Demo {
			return
		}
		v.s.clip.remember(clipHash(text)) // clipboard sync takes it for Orbit's own write
		if err := v.s.setPrivateClip(text); err != nil {
			logf("dictation: couldn't set the clipboard: %v", err)
		}
	})
}

// ---- typing --------------------------------------------------------------------------------------------------------

// dictDeliver types text into the app in front, a batch at a time, each only once no modifier key is down (with Ctrl
// or Win held, letters would be shortcuts there). What can't be typed shows on the island with Copy.
func (v *voiceState) dictDeliver(text string) {
	rs := []rune(text)
	for i := 0; i < len(rs); i += dictBatch {
		if !dictModsUp() {
			v.dictCopyCard(dictKeysHeld, string(rs[i:]))
			return
		}
		if err := dictTyper(string(rs[i:min(i+dictBatch, len(rs))])); err != nil {
			logf("dictation: couldn't type: %v", err) // never the text
			title := dictCantType
			switch {
			case errors.Is(err, platform.ErrTypeAdmin):
				title = dictAdminTitle
			case errors.Is(err, platform.ErrTypeIsland):
				title = dictIslandTill
			}
			v.dictCopyCard(title, string(rs[i:]))
			return
		}
	}
	v.s.HideCard(dictCardID)
}

// dictModsUp waits up to dictModsWait for every modifier key to be up; false if one still is.
func dictModsUp() bool {
	for deadline := time.Now().Add(dictModsWait); dictMods(); {
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(dictModsPoll)
	}
	return true
}

// ---- settings (local) ----------------------------------------------------------------------------------------------

// dictView is Dictation's settings and what they need here.
type dictView struct {
	Supported  bool               `json:"supported"` // this OS has Dictation (Windows)
	On         bool               `json:"on"`
	Hold       string             `json:"hold"`   // the preset id ("" = none)
	Toggle     string             `json:"toggle"` // the same
	Keys       []platform.DictKey `json:"keys"`   // this OS's presets
	Suggest    map[string]string  `json:"suggest"`
	HoldErr    string             `json:"holdError,omitempty"`   // why hold's shortcut isn't set up
	ToggleErr  string             `json:"toggleError,omitempty"` // … toggle's
	Mic        bool               `json:"mic"`                   // a microphone is chosen in Settings → Voice
	Installed  bool               `json:"installed"`             // the speech model is on this PC
	Installing bool               `json:"installing"`            // … being downloaded (voice commands' download)
	Download   int64              `json:"downloadBytes"`         // … its size
	Progress   float64            `json:"progress,omitempty"`
	Error      string             `json:"error,omitempty"` // the download failed
	// Claude's cleanup (voice_clean.go): on, its model ("" = fastModel), Claude Code there
	Clean      bool   `json:"clean"`
	CleanModel string `json:"cleanModel"`
	FastModel  string `json:"fastModel"`
	Found      bool   `json:"found"`
}

func (s *Server) dictView() dictView {
	v := s.voice()
	c := s.cfg.Get().Voice
	st := v.status()
	keys := dictKeys()
	if keys == nil {
		keys = []platform.DictKey{}
	}
	dv := dictView{Supported: voiceSupported() && len(keys) > 0, On: c.Dictation.On, Hold: c.Dictation.Hold, Toggle: c.Dictation.Toggle,
		Keys: keys, Suggest: dictSuggest, Mic: c.Mic != "", Installed: st.Installed, Installing: st.Installing,
		Download: voice.DownloadSize(), Progress: st.Progress}
	if !st.Installing && !st.Installed {
		dv.Error = st.Error
	}
	dv.Clean, dv.CleanModel, dv.FastModel = c.Dictation.Clean, c.Dictation.CleanModel, config.ClaudeModelFast
	if dv.Supported {
		dv.Found, _ = v.claudeStatus()
	}
	v.dict.mu.Lock()
	dv.HoldErr, dv.ToggleErr = v.dict.errs[dictHold], v.dict.errs[dictToggle]
	v.dict.mu.Unlock()
	if _, ok := dictKeyOf(dv.Hold); !ok { // a preset another OS (or an older Orbit) had
		dv.Hold = ""
	}
	if _, ok := dictKeyOf(dv.Toggle); !ok {
		dv.Toggle = ""
	}
	return dv
}

func (s *Server) getDictation(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.dictView())
}

func (s *Server) putDictation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On     *bool   `json:"on"`
		Hold   *string `json:"hold"`
		Toggle *string `json:"toggle"`
		// Claude's cleanup (voice_clean.go)
		Clean      *bool   `json:"clean"`
		CleanModel *string `json:"cleanModel"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !s.dictView().Supported {
		writeErr(w, http.StatusBadRequest, "Dictation needs Windows for now")
		return
	}
	for _, id := range []*string{in.Hold, in.Toggle} {
		if id != nil && *id != "" {
			if _, ok := dictKeyOf(*id); !ok {
				writeErr(w, http.StatusBadRequest, "unknown shortcut")
				return
			}
		}
	}
	cur := s.cfg.Get().Voice
	d := cur.Dictation
	if in.On != nil {
		d.On = *in.On
	}
	if in.Hold != nil {
		d.Hold = *in.Hold
	}
	if in.Toggle != nil {
		d.Toggle = *in.Toggle
	}
	if in.Clean != nil {
		d.Clean = *in.Clean
	}
	if m := in.CleanModel; m != nil {
		if len(*m) > config.MaxClaudeModel || !claudecode.ValidModel(*m) {
			writeErr(w, http.StatusBadRequest, "not a model name")
			return
		}
		d.CleanModel = *m
	}
	if why := dictClash(d, in.Hold != nil); why != "" {
		writeErr(w, http.StatusBadRequest, why)
		return
	}
	if d.On && !cur.Dictation.On && cur.Mic == "" {
		writeErr(w, http.StatusBadRequest, "Choose a microphone above first")
		return
	}
	if _, err := s.cfg.Update(func(c *config.Config) error { c.Voice.Dictation = d; return nil }); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if d.On && !cur.Dictation.On {
		s.voice().dictInstall() // the speech model, as voice commands download it (nothing when it's there)
	}
	writeJSON(w, http.StatusOK, s.dictView())
}

// dictClash is why the two shortcuts can't be these ("" when they can); holdNew: hold was the one just picked.
func dictClash(d config.VoiceDictation, holdNew bool) string {
	if d.Hold == "" || d.Toggle == "" || !dictKeysClash(d.Hold, d.Toggle) {
		return ""
	}
	mine, other, otherRole := d.Toggle, d.Hold, "Hold to dictate"
	if holdNew {
		mine, other, otherRole = d.Hold, d.Toggle, "Hands-free"
	}
	km, _ := dictKeyOf(mine)
	ko, _ := dictKeyOf(other)
	if mine == other {
		return otherRole + " already uses " + ko.Name
	}
	return otherRole + " uses " + ko.Name + ": " + km.Name + " would start both"
}

// dictInstall downloads the speech model, with voice commands' progress (GET /api/voice's status), unless it's there
// or already coming.
func (v *voiceState) dictInstall() {
	v.mu.Lock()
	if v.st.Installing || voice.Installed(voiceDir()) {
		v.mu.Unlock()
		return
	}
	v.st.Installing, v.st.Progress, v.st.Error = true, 0, ""
	v.mu.Unlock()
	go func() {
		client := &http.Client{Timeout: 15 * time.Minute}
		err := voiceInstall(context.Background(), voiceDir(), client, func(done, total int64) {
			v.set(func(st *voiceStatus) { st.Progress = min(float64(done)/float64(max(total, 1)), 1) })
		})
		v.set(func(st *voiceStatus) {
			st.Installing, st.Progress = false, 0
			if err != nil {
				st.Error = "Couldn't download the speech model: " + err.Error()
			}
		})
		if err != nil {
			logf("voice: install: %v", err)
			return
		}
		logf("voice: speech model installed")
		voicePoke(v.changed)
	}()
}
