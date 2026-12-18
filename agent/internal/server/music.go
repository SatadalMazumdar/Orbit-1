// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"orbit/internal/audio"
	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/music"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// The music screen (PROTOCOL 58, Windows, off by default): while this PC plays music, what it plays is analysed
// from the system audio (audio.StartLoopback → music.Analyzer: 16 bands 30 times a second, the beat, tempo, mood)
// and captioned (Windows Live Captions, else a browser's Live Caption, read through UI Automation; else Orbit's own
// light speech model on the same audio, marked approximate). The control screen draws it through
// GET /api/app/music/stream; the desktop clock natively (platform.SetDeskMusic). Captions and audio are shown,
// never stored, logged or sent anywhere: the last few lines live in memory until the music stops.
//
//	GET  /api/app/music (local) → musicView
//	PUT  /api/app/music (local) {enabled?, captions?, speech?, startLiveCaptions?, mood?, control?} → musicView
//	POST /api/app/music (local) {op:"livecaptions"} → {ok}: opens Windows Live Captions, minimised
//	GET  /api/app/music/stream (local) → Server-Sent Events: "f" frames {b:[16], l, p, beat} ~30 a second while
//	     music plays, "s" the state (musicState) when it changes
//	GET  /api/app/deskclock (local) → deskClockView
//	PUT  /api/app/deskclock (local) {enabled?, monitor?, place?, size?, seconds?, hour12?, music?} → deskClockView

// The parts the music screen uses, as variables so tests can fake them.
var (
	musicLoopback     = audio.StartLoopback
	musicCaptions     = platform.ReadCaptions
	musicSupported    = func() bool { return platform.CaptionsSupported() && audio.LoopbackAvailable() }
	musicStartLC      = platform.StartLiveCaptions
	musicLCInstalled  = platform.LiveCaptionsInstalled
	musicLCRunning    = platform.LiveCaptionsRunning
	musicDeskShow     = platform.ShowDeskClock
	musicDeskHide     = platform.HideDeskClock
	musicDeskStatus   = platform.DeskClockStatus
	musicDeskMusic    = platform.SetDeskMusic
	musicDeskSupport  = platform.DeskClockSupported
	musicWatchEvery   = 2 * time.Second
	musicStopAfter    = 8 * time.Second // paused or stopped this long ends the run
	musicCaptionEvery = 120 * time.Millisecond
	musicSpeechChunk  = 3 * time.Second
	musicSpeechAfter  = 4 * time.Second // no caption source this long: Orbit's own model starts
	musicMoodEvery    = 2 * time.Second
)

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/app/music", s.localOnly(s.getMusic))
		s.mux.Handle("PUT /api/app/music", s.localOnly(s.putMusic))
		s.mux.Handle("POST /api/app/music", s.localOnly(s.postMusic))
		s.mux.Handle("GET /api/app/music/stream", s.localOnly(s.musicStream))
		s.mux.Handle("GET /api/app/deskclock", s.localOnly(s.getDeskClock))
		s.mux.Handle("PUT /api/app/deskclock", s.localOnly(s.putDeskClock))
	})
}

// musicFrame is one visualizer frame on the stream.
type musicFrame struct {
	B    [music.NumBands]uint8 `json:"b"`
	L    float64               `json:"l"`
	P    float64               `json:"p"`
	Beat bool                  `json:"beat,omitempty"`
}

// musicState is what the music screen shows besides the bars.
type musicState struct {
	Playing bool                `json:"playing"`
	Title   string              `json:"title,omitempty"`
	Artist  string              `json:"artist,omitempty"`
	App     string              `json:"app,omitempty"`
	Art     string              `json:"art,omitempty"`
	Mood    string              `json:"mood,omitempty"`    // the mood shown (the user's, or guessed)
	Guess   string              `json:"guess,omitempty"`   // the guessed one
	Tempo   float64             `json:"tempo,omitempty"`   // BPM
	Source  string              `json:"source,omitempty"`  // livecaptions | browser | orbit ("" no captions)
	Approx  bool                `json:"approx,omitempty"`  // the captions are Orbit's own model's: approximate
	Lines   []music.Line        `json:"lines"`             // the last few caption lines
	Roles   map[string][]string `json:"roles,omitempty"`   // surface → its roles: "control", or a display's name
	Control []string            `json:"control,omitempty"` // the control screen's roles (nil: it isn't one)
}

type musicView struct {
	Supported         bool   `json:"supported"`
	Enabled           bool   `json:"enabled"`
	Captions          string `json:"captions"`
	Speech            string `json:"speech"`
	StartLiveCaptions bool   `json:"startLiveCaptions"`
	Mood              string `json:"mood"`
	Control           string `json:"control"`
	LiveCaptions      struct {
		Installed bool `json:"installed"`
		Running   bool `json:"running"`
	} `json:"liveCaptions"`
	SpeechInstalled bool       `json:"speechInstalled"`
	State           musicState `json:"state"`
}

// musicRun is one stretch of music being analysed and captioned.
type musicRun struct {
	stop chan struct{}
	done sync.WaitGroup
	pcm  chan []byte
	cue  music.Cue // the latest, for the captions
	cueM sync.Mutex
}

type musicHub struct {
	mu      sync.Mutex
	watch   chan struct{} // closed to stop the watcher (nil: not watching)
	watched chan struct{} // closed when the last watcher has ended
	run     *musicRun
	idle    time.Time // when the music last stopped playing during a run
	state   musicState
	frame   musicFrame
	subs    map[chan any]struct{}
	mood    music.MoodTracker
	feat    music.Features
	trackID string
	desk    bool // the desktop clock shows the music (kept here: the frames don't read the config)
}

var musicOf sync.Map // *Server → *musicHub

func (s *Server) musicHub() *musicHub {
	if h, ok := musicOf.Load(s); ok {
		return h.(*musicHub)
	}
	h, _ := musicOf.LoadOrStore(s, &musicHub{subs: map[chan any]struct{}{}})
	return h.(*musicHub)
}

// StartMusic starts watching for music when the music screen or the desktop clock is on (cmd/orbit, after Start;
// and whenever their settings change).
func (s *Server) StartMusic() {
	c := s.cfg.Get()
	h := s.musicHub()
	if c.DeskClock.Enabled && musicDeskSupport() {
		musicDeskShow(s.deskOptions(c))
	} else {
		musicDeskHide()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.desk = c.DeskClock.Enabled && !c.DeskClock.NoMusic && c.Music.Enabled
	want := c.Music.Enabled && musicSupported() && !s.opt.Demo // the demo's player plays nothing to hear
	switch {
	case want && h.watch == nil:
		h.watch, h.watched = make(chan struct{}), make(chan struct{})
		go func(quit, done chan struct{}) {
			defer close(done)
			s.musicWatch(quit)
		}(h.watch, h.watched)
	case !want && h.watch != nil:
		close(h.watch)
		h.watch = nil
	}
}

// musicStopped stops watching and waits until the run (if any) has ended.
func (s *Server) musicStopped() {
	h := s.musicHub()
	h.mu.Lock()
	if h.watch != nil {
		close(h.watch)
		h.watch = nil
	}
	done := h.watched
	h.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (s *Server) deskOptions(c config.Config) platform.DeskClockOptions {
	d := c.DeskClock
	return platform.DeskClockOptions{Monitor: d.Monitor, Place: d.PlaceOr(), Size: d.SizeOr(), Seconds: d.Seconds,
		Hour12: d.Hour12, Music: c.Music.Enabled && !d.NoMusic}
}

// musicWatch follows now playing every 2 s: music that plays starts a run, music paused or stopped for 8 s ends it.
func (s *Server) musicWatch(quit chan struct{}) {
	h := s.musicHub()
	t := time.NewTicker(musicWatchEvery)
	defer t.Stop()
	defer s.musicEnd()
	for {
		np := s.nowPlaying()
		// Orbit power saver pauses the captions and the bars (no loopback, no speech model); they come back when it ends
		saver := s.saverOn()
		playing := np != nil && np.State == model.MediaPlaying && !saver
		now := s.opt.Now()
		h.mu.Lock()
		running := h.run != nil
		if playing {
			h.idle = time.Time{}
		} else if running && h.idle.IsZero() {
			h.idle = now
		}
		ending := running && (saver || !playing && now.Sub(h.idle) >= musicStopAfter)
		h.mu.Unlock()
		switch {
		case playing && !running:
			s.musicBegin(np)
		case ending:
			s.musicEnd()
		}
		if playing {
			s.musicTrack(np)
		}
		select {
		case <-quit:
			return
		case <-t.C:
		}
	}
}

// musicTrack takes the track's details into the state; a new track forgets the captions' repeats and the mood.
func (s *Server) musicTrack(np *model.Media) {
	h := s.musicHub()
	id := np.App + "\x00" + np.Title + "\x00" + np.Artist
	h.mu.Lock()
	changed := id != h.trackID || h.state.Art != np.Art || !h.state.Playing
	if id != h.trackID {
		h.trackID = id
		h.mood.Reset()
		h.state.Guess = ""
	}
	h.state.Playing, h.state.Title, h.state.Artist, h.state.App, h.state.Art = true, np.Title, np.Artist, np.App, np.Art
	h.mu.Unlock()
	if changed {
		s.musicPublish()
	}
}

func (s *Server) musicBegin(np *model.Media) {
	h := s.musicHub()
	c := s.cfg.Get().Music
	if c.StartLiveCaptions && c.Captions != "off" && c.Captions != "browser" && musicLCInstalled() && !musicLCRunning() {
		if err := musicStartLC(true); err != nil {
			logf("music: couldn't open Live Captions: %v", err)
		}
	}
	r := &musicRun{stop: make(chan struct{}), pcm: make(chan []byte, 64)}
	st, err := musicLoopback(func(b []byte) {
		select {
		case r.pcm <- b:
		default: // behind: drop, never block the capture thread
		}
	})
	if err != nil {
		logf("music: can't hear what this PC plays: %v", err)
		return
	}
	h.mu.Lock()
	h.run = r
	h.mu.Unlock()
	r.done.Add(2)
	go s.musicAnalyse(r)
	go s.musicCaption(r, c)
	go func() {
		<-r.stop
		st.Stop()
	}()
	logf("music: started (%s)", np.App) // the app's name only: never the track or the words
}

// musicEnd stops the run and forgets its captions.
func (s *Server) musicEnd() {
	h := s.musicHub()
	h.mu.Lock()
	r := h.run
	h.run = nil
	h.mu.Unlock()
	if r == nil {
		return
	}
	close(r.stop)
	r.done.Wait() // its goroutines write the state: they finish first
	h.mu.Lock()
	h.state = musicState{}
	h.trackID = ""
	h.mood.Reset()
	h.mu.Unlock()
	musicDeskMusic(nil)
	s.musicPublish()
}

// musicAnalyse turns the audio into frames (to the stream and the desktop clock) and the mood every 2 s.
func (s *Server) musicAnalyse(r *musicRun) {
	defer r.done.Done()
	h := s.musicHub()
	a := music.NewAnalyzer()
	moodAt := time.Now()
	emit := func(f music.Frame) {
		fr := musicFrame{B: f.Bands, L: round2(f.Level), P: round2(f.Pulse), Beat: f.Beat}
		h.mu.Lock()
		h.frame = fr
		for ch := range h.subs {
			select {
			case ch <- fr:
			default:
			}
		}
		h.mu.Unlock()
		s.musicDesk(fr)
	}
	for {
		select {
		case <-r.stop:
			return
		case b := <-r.pcm:
			a.PushPCM16(b, emit)
			r.cueM.Lock()
			r.cue = a.Cue()
			r.cueM.Unlock()
			if time.Since(moodAt) >= musicMoodEvery {
				moodAt = time.Now()
				s.musicMood(a.Features())
			}
		}
	}
}

func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }

func (s *Server) musicMood(f music.Features) {
	h := s.musicHub()
	pick := s.cfg.Get().Music.Mood
	h.mu.Lock()
	hint := h.state.Title + " " + h.state.Artist + " " + h.state.App
	guess := h.mood.Update(f, hint)
	h.feat = f
	mood := guess
	if pick != "" {
		mood = pick
	}
	changed := guess != h.state.Guess || mood != h.state.Mood || f.Tempo != h.state.Tempo
	h.state.Guess, h.state.Mood, h.state.Tempo = guess, mood, f.Tempo
	h.mu.Unlock()
	if changed {
		s.musicPublish()
	}
}

// musicCaption reads the caption source four times a second into lines; with no source for a while it reads the
// audio with Orbit's own model instead (when it's installed and allowed).
// captionPrefer is the source ReadCaptions takes for the Captions setting: "" any (a browser's first).
func captionPrefer(v string) string {
	switch v {
	case "browser":
		return "browser"
	case "windows":
		return "livecaptions"
	}
	return ""
}

func (s *Server) musicCaption(r *musicRun, c config.Music) {
	defer r.done.Done()
	h := s.musicHub()
	if c.Captions == "off" {
		<-r.stop
		return
	}
	var caps music.Captions
	t := time.NewTicker(musicCaptionEvery)
	defer t.Stop()
	lastSource := time.Now()
	var sp *musicSpeech
	defer func() {
		if sp != nil {
			sp.close()
		}
	}()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
		}
		r.cueM.Lock()
		cue := r.cue
		r.cueM.Unlock()
		now := time.Now()
		text, source, err := musicCaptions(captionPrefer(c.Captions))
		changed := false
		switch {
		case err == nil:
			lastSource = now
			if sp != nil { // a real caption source is back: Orbit's model steps aside
				sp.close()
				sp = nil
				caps.Reset()
			}
			caps.Approx = false
			changed = caps.Update(text, now, cue)
		case sp != nil:
			if t, ok := sp.text(); ok {
				changed = caps.Update(t, now, cue)
			} else {
				changed = caps.Tick(now)
			}
			source = "orbit"
		default:
			changed = caps.Tick(now)
			source = ""
			if c.Speech != "off" && now.Sub(lastSource) >= musicSpeechAfter && voiceSupported() && voice.Installed(voiceDir()) {
				if sp = s.newMusicSpeech(); sp != nil {
					caps.Reset()
					caps.Approx = true
					source = "orbit"
				}
			}
		}
		h.mu.Lock()
		if source != h.state.Source {
			h.state.Source, changed = source, true
		}
		h.state.Approx = caps.Approx && source == "orbit"
		if changed {
			h.state.Lines = caps.Lines()
		}
		h.mu.Unlock()
		if changed {
			s.musicPublish()
		}
	}
}

// musicSpeech is Orbit's own light model reading the loopback in 3 s pieces (its own capture: the analyser's
// packets aren't shared across goroutines). The text is a rolling window of the last 40 words, never kept.
type musicSpeech struct {
	v     *voiceState
	eng   voiceEngine
	st    audio.Stream
	q     meetSound
	mu    sync.Mutex
	roll  []string
	fresh bool
	stop  chan struct{}
	done  chan struct{}
}

func (s *Server) newMusicSpeech() *musicSpeech {
	v := s.voice()
	eng, err := v.acquire()
	if err != nil {
		logf("music: Orbit's speech model didn't load: %v", err)
		return nil
	}
	sp := &musicSpeech{v: v, eng: eng, stop: make(chan struct{}), done: make(chan struct{})}
	st, err := musicLoopback(func(b []byte) { sp.q.push(b, false) })
	if err != nil {
		v.release()
		return nil
	}
	sp.st = st
	go sp.loop()
	return sp
}

func (sp *musicSpeech) loop() {
	defer close(sp.done)
	t := time.NewTicker(musicSpeechChunk)
	defer t.Stop()
	for {
		select {
		case <-sp.stop:
			return
		case <-t.C:
		}
		samples, _ := sp.q.take(int(musicSpeechChunk.Seconds() * voice.Rate))
		text, err := sp.eng.Transcribe(samples)
		if err != nil || strings.TrimSpace(text) == "" {
			continue
		}
		sp.mu.Lock()
		sp.roll = append(sp.roll, strings.Fields(text)...)
		if len(sp.roll) > 40 {
			sp.roll = sp.roll[len(sp.roll)-40:]
		}
		sp.fresh = true
		sp.mu.Unlock()
	}
}

// text is the rolling transcript when it has new words.
func (sp *musicSpeech) text() (string, bool) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if !sp.fresh {
		return "", false
	}
	sp.fresh = false
	return strings.Join(sp.roll, " "), true
}

func (sp *musicSpeech) close() {
	close(sp.stop)
	<-sp.done
	sp.st.Stop()
	sp.v.release()
}

// ---- roles across the screens and the desktop clock -------------------------------------------------------------

// musicSurfaces are the screens that show the music, in the order roles go to them: the control screen (when it's
// open and its music mode is on) first, then the desktop clock's displays left to right (not the control screen's).
func (s *Server) musicSurfaces() []string {
	c := s.cfg.Get()
	var out []string
	ctl := ""
	if c.Music.Control != "off" && controlShown() {
		ctl = c.ControlScreen.Monitor
		out = append(out, "control")
	}
	if c.DeskClock.Enabled && !c.DeskClock.NoMusic {
		st := musicDeskStatus()
		ds := controlDisplays()
		x := map[string]int{}
		for _, d := range ds {
			x[d.ID] = d.X
		}
		mons := slices.Clone(st.Monitors)
		sort.SliceStable(mons, func(i, j int) bool { return x[mons[i]] < x[mons[j]] })
		for _, m := range mons {
			if m != ctl {
				out = append(out, m)
			}
		}
	}
	return out
}

func musicRolesFor(surfaces []string) map[string][]string {
	out := map[string][]string{}
	for i, r := range music.Roles(len(surfaces)) {
		out[surfaces[i]] = r
	}
	return out
}

// musicDesk hands the desktop clock the frame with the state.
func (s *Server) musicDesk(fr musicFrame) {
	h := s.musicHub()
	h.mu.Lock()
	st, desk := h.state, h.desk
	h.mu.Unlock()
	if !desk {
		return
	}
	if !st.Playing {
		musicDeskMusic(nil)
		return
	}
	musicDeskMusic(&platform.DeskMusic{Title: st.Title, Artist: st.Artist, Mood: st.Mood, Lines: st.Lines,
		Approx: st.Approx, Bands: fr.B, Pulse: fr.P, Roles: st.Roles})
}

// musicPublish sends the state to the streams (with the roles worked out again).
func (s *Server) musicPublish() {
	h := s.musicHub()
	roles := musicRolesFor(s.musicSurfaces())
	h.mu.Lock()
	h.state.Roles = roles
	h.state.Control = roles["control"]
	st := h.state
	st.Lines = slices.Clone(st.Lines)
	for ch := range h.subs {
		select {
		case ch <- st:
		default:
		}
	}
	h.mu.Unlock()
}

// ---- endpoints -------------------------------------------------------------------------------------------------

func (s *Server) musicView() musicView {
	c := s.cfg.Get().Music
	v := musicView{Supported: musicSupported(), Enabled: c.Enabled, Captions: nonEmpty(c.Captions, "auto"),
		Speech: nonEmpty(c.Speech, "auto"), StartLiveCaptions: c.StartLiveCaptions, Mood: nonEmpty(c.Mood, "auto"),
		Control: nonEmpty(c.Control, "on")}
	v.LiveCaptions.Installed = musicLCInstalled()
	v.LiveCaptions.Running = musicLCRunning()
	v.SpeechInstalled = voiceSupported() && voice.Installed(voiceDir())
	h := s.musicHub()
	h.mu.Lock()
	v.State = h.state
	v.State.Lines = slices.Clone(h.state.Lines)
	h.mu.Unlock()
	if v.State.Lines == nil {
		v.State.Lines = []music.Line{}
	}
	return v
}

func (s *Server) getMusic(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.musicView())
}

func (s *Server) putMusic(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled           *bool   `json:"enabled"`
		Captions          *string `json:"captions"`
		Speech            *string `json:"speech"`
		StartLiveCaptions *bool   `json:"startLiveCaptions"`
		Mood              *string `json:"mood"`
		Control           *string `json:"control"`
	}
	if !decode(w, r, &in) {
		return
	}
	pick := func(p *string, ok func(string) bool, auto string) (string, error) {
		v := strings.TrimSpace(*p)
		if v == auto {
			return "", nil
		}
		if !ok(v) {
			return "", errors.New("bad value " + v)
		}
		return v, nil
	}
	var err error
	_, uerr := s.cfg.Update(func(c *config.Config) error {
		m := &c.Music
		if in.Enabled != nil {
			if *in.Enabled && !musicSupported() {
				return errors.New("The music screen needs Windows")
			}
			m.Enabled = *in.Enabled
		}
		if in.Captions != nil {
			if m.Captions, err = pick(in.Captions, func(v string) bool { return v == "off" || v == "browser" || v == "windows" }, "auto"); err != nil {
				return errors.New("captions: auto or off")
			}
		}
		if in.Speech != nil {
			if m.Speech, err = pick(in.Speech, func(v string) bool { return v == "off" }, "auto"); err != nil {
				return errors.New("speech: auto or off")
			}
		}
		if in.Control != nil {
			if m.Control, err = pick(in.Control, func(v string) bool { return v == "off" }, "on"); err != nil {
				return errors.New("control: on or off")
			}
		}
		if in.Mood != nil {
			if m.Mood, err = pick(in.Mood, music.ValidMood, "auto"); err != nil {
				return errors.New("mood: auto, calm, sad, upbeat or energetic")
			}
		}
		if in.StartLiveCaptions != nil {
			m.StartLiveCaptions = *in.StartLiveCaptions
		}
		return nil
	})
	if uerr != nil {
		writeErr(w, http.StatusBadRequest, uerr.Error())
		return
	}
	s.StartMusic()
	if in.Mood != nil { // the user's mood shows at once
		h := s.musicHub()
		h.mu.Lock()
		f := h.feat
		h.mu.Unlock()
		s.musicMood(f)
	}
	writeJSON(w, http.StatusOK, s.musicView())
}

func (s *Server) postMusic(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Op string `json:"op"`
	}
	if !decode(w, r, &in) {
		return
	}
	switch in.Op {
	case "livecaptions":
		if err := musicStartLC(true); err != nil {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeErr(w, http.StatusBadRequest, "op: livecaptions")
	}
}

// musicStream is the frames and the state as Server-Sent Events, for the control screen.
func (s *Server) musicStream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	_ = rc.SetReadDeadline(time.Time{})
	h := s.musicHub()
	ch := make(chan any, 8)
	h.mu.Lock()
	if len(h.subs) >= 8 {
		h.mu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "too many music streams")
		return
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}()
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	send := func(typ string, v any) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(eventWriteWait))
		b, err := json.Marshal(v)
		if err != nil {
			return true
		}
		if _, err := w.Write([]byte("event: " + typ + "\ndata: " + string(b) + "\n\n")); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !send("s", s.musicView().State) {
		return
	}
	tick := time.NewTicker(eventKeepAlive)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case v := <-ch:
			typ := "s"
			if _, ok := v.(musicFrame); ok {
				typ = "f"
			}
			if !send(typ, v) {
				return
			}
		case <-tick.C:
			if _, err := w.Write([]byte(": keep-alive\n\n")); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

type deskClockView struct {
	Supported bool                      `json:"supported"`
	Enabled   bool                      `json:"enabled"`
	Monitor   string                    `json:"monitor"`
	Place     string                    `json:"place"`
	Size      string                    `json:"size"`
	Seconds   bool                      `json:"seconds"`
	Hour12    *bool                     `json:"hour12"`
	Music     bool                      `json:"music"`
	Displays  []platform.ControlDisplay `json:"displays"`
	Status    platform.DeskClockStat    `json:"status"`
}

func (s *Server) deskClockView() deskClockView {
	d := s.cfg.Get().DeskClock
	ds := controlDisplays()
	if ds == nil {
		ds = []platform.ControlDisplay{}
	}
	st := musicDeskStatus()
	if st.Monitors == nil {
		st.Monitors = []string{}
	}
	return deskClockView{Supported: musicDeskSupport(), Enabled: d.Enabled, Monitor: d.Monitor, Place: d.PlaceOr(),
		Size: d.SizeOr(), Seconds: d.Seconds, Hour12: d.Hour12, Music: !d.NoMusic, Displays: ds, Status: st}
}

func (s *Server) getDeskClock(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.deskClockView())
}

func (s *Server) putDeskClock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool           `json:"enabled"`
		Monitor *string         `json:"monitor"`
		Place   *string         `json:"place"`
		Size    *string         `json:"size"`
		Seconds *bool           `json:"seconds"`
		Hour12  json.RawMessage `json:"hour12"` // absent: unchanged; null: as the region has it
		Music   *bool           `json:"music"`
	}
	if !decode(w, r, &in) {
		return
	}
	var h12 *bool
	if len(in.Hour12) > 0 && string(in.Hour12) != "null" {
		var b bool
		if json.Unmarshal(in.Hour12, &b) != nil {
			writeErr(w, http.StatusBadRequest, "hour12: true, false or null")
			return
		}
		h12 = &b
	}
	_, err := s.cfg.Update(func(c *config.Config) error {
		d := &c.DeskClock
		if in.Enabled != nil {
			if *in.Enabled && !musicDeskSupport() {
				return errors.New("The desktop clock needs Windows")
			}
			d.Enabled = *in.Enabled
		}
		if in.Monitor != nil {
			if !config.ValidControlMonitor(*in.Monitor) {
				return errors.New("monitor: a display's name, \"all\" or \"\"")
			}
			d.Monitor = *in.Monitor
		}
		if in.Place != nil {
			if !slices.Contains(config.DeskPlaces, *in.Place) {
				return errors.New("place: full, top-left, top-right, bottom-left or bottom-right")
			}
			d.Place = *in.Place
		}
		if in.Size != nil {
			if !slices.Contains(config.DeskSizes, *in.Size) {
				return errors.New("size: small, medium or large")
			}
			d.Size = *in.Size
		}
		if in.Seconds != nil {
			d.Seconds = *in.Seconds
		}
		if len(in.Hour12) > 0 {
			d.Hour12 = h12
		}
		if in.Music != nil {
			d.NoMusic = !*in.Music
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.StartMusic()
	writeJSON(w, http.StatusOK, s.deskClockView())
}
