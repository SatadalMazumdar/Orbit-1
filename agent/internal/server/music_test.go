// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/auth"
	"orbit/internal/music"
	"orbit/internal/platform"
	"orbit/internal/registry"
)

type musicFakeStream struct {
	once sync.Once
	done chan struct{}
}

func (f *musicFakeStream) Stop()                 { f.once.Do(func() { close(f.done) }) }
func (f *musicFakeStream) Done() <-chan struct{} { return f.done }

// fakeMusic stands in for the loopback (a 128 BPM kick, fed as fast as it's taken), the caption source and the
// desktop clock.
type fakeMusic struct {
	mu       sync.Mutex
	captions []string // what the source shows, one per read (the last repeats)
	reads    int
	desk     *platform.DeskClockOptions
	deskURL  string
	deskHid  int
	deskRes  []string
	deskOn   bool
}

func withFakeMusic(t *testing.T) *fakeMusic {
	t.Helper()
	f := &fakeMusic{}
	lb, rc, su, sl, li, lr, ds, dh, dr, dsh, dst, dsu, we, ce, me, mn := musicLoopback, musicCaptions, musicSupported, musicStartLC,
		musicLCInstalled, musicLCRunning, deskShow, deskHide, deskReset, deskShown, deskStatus, deskSupport,
		musicWatchEvery, musicCaptionEvery, musicMoodEvery, mediaNow
	t.Cleanup(func() {
		musicLoopback, musicCaptions, musicSupported, musicStartLC, musicLCInstalled, musicLCRunning, deskShow,
			deskHide, deskReset, deskShown, deskStatus, deskSupport, musicWatchEvery, musicCaptionEvery,
			musicMoodEvery, mediaNow = lb, rc, su, sl, li, lr, ds, dh, dr, dsh, dst, dsu, we, ce, me, mn
	})
	musicLoopback = func(on func([]byte)) (audio.Stream, error) {
		st := &musicFakeStream{done: make(chan struct{})}
		go func() {
			const n = 960 // 20 ms of 48 kHz stereo
			pos := 0
			for {
				select {
				case <-st.done:
					return
				default:
				}
				b := make([]byte, n*4)
				for i := 0; i < n; i++ {
					tt := float64(pos) / 48000
					ph := math.Mod(tt, 60.0/128)
					v := 0.8*math.Exp(-ph*25)*math.Sin(2*math.Pi*55*ph) + 0.1*math.Sin(2*math.Pi*110*tt)
					x := int16(v * 32767)
					b[i*4], b[i*4+1], b[i*4+2], b[i*4+3] = byte(x), byte(x>>8), byte(x), byte(x>>8)
					pos++
				}
				on(b)
				time.Sleep(2 * time.Millisecond)
			}
		}()
		return st, nil
	}
	musicCaptions = func(string) (string, string, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.captions) == 0 {
			return "", "", platform.ErrNoCaptions
		}
		i := min(f.reads, len(f.captions)-1)
		f.reads++
		return f.captions[i], "livecaptions", nil
	}
	musicSupported = func() bool { return true }
	musicStartLC = func(bool) error { return nil }
	musicLCInstalled = func() bool { return true }
	musicLCRunning = func() bool { return true }
	deskSupport = func() bool { return true }
	deskShow = func(o platform.DeskClockOptions, launch func(string) string) {
		u := launch(`\\.\DISPLAY2`)
		f.mu.Lock()
		f.desk, f.deskURL, f.deskOn = &o, u, true
		f.mu.Unlock()
	}
	deskHide = func() { f.mu.Lock(); f.deskHid++; f.deskOn = false; f.mu.Unlock() }
	deskReset = func(key string) { f.mu.Lock(); f.deskRes = append(f.deskRes, key); f.mu.Unlock() }
	deskShown = func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.deskOn }
	deskStatus = func() platform.DeskClockStat {
		return platform.DeskClockStat{Shown: true, Monitors: []string{`\\.\DISPLAY2`, `\\.\DISPLAY1`}}
	}
	musicWatchEvery, musicCaptionEvery, musicMoodEvery = 20*time.Millisecond, 10*time.Millisecond, 50*time.Millisecond
	mediaNow = func(string) (*platform.MediaInfo, error) {
		return &platform.MediaInfo{App: "Spotify", Title: "Strobe", Artist: "deadmau5", State: "playing"}, nil
	}
	return f
}

func musicViewOf(t *testing.T, body string) musicView {
	t.Helper()
	var v musicView
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return v
}

func TestMusicRoutes(t *testing.T) {
	withFakeControl(t)
	withFakeMusic(t)
	e := newEnv(t, func(*Options, *registry.Options) {})
	v := musicViewOf(t, e.req("GET", "/api/app/music", local, testKey, "").Body.String())
	if !v.Supported || v.Enabled || v.Mood != "auto" || v.Captions != "auto" || v.Control != "on" || v.State.Lines == nil {
		t.Fatalf("defaults: %+v", v)
	}
	for _, bad := range []string{`{"mood":"happy"}`, `{"captions":"on"}`, `{"speech":"maybe"}`, `{"control":"yes"}`} {
		if w := e.req("PUT", "/api/app/music", local, testKey, bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	w := e.req("PUT", "/api/app/music", local, testKey, `{"mood":"sad","captions":"off","startLiveCaptions":true}`)
	if v = musicViewOf(t, w.Body.String()); w.Code != 200 || v.Mood != "sad" || v.Captions != "off" || !v.StartLiveCaptions {
		t.Fatalf("put: %d %+v", w.Code, v)
	}
	w = e.req("PUT", "/api/app/music", local, testKey, `{"mood":"auto","captions":"auto"}`)
	if c := e.cfg.Get().Music; w.Code != 200 || c.Mood != "" || c.Captions != "" {
		t.Fatalf("auto: %d %+v", w.Code, c)
	}
	if w := e.req("POST", "/api/app/music", local, testKey, `{"op":"livecaptions"}`); w.Code != 200 {
		t.Fatalf("livecaptions: %d %s", w.Code, w.Body)
	}
	if w := e.req("POST", "/api/app/music", local, testKey, `{"op":"nope"}`); w.Code != 400 {
		t.Fatalf("bad op: %d", w.Code)
	}
	// not from another device
	if w := e.req("GET", "/api/app/music", "100.64.1.2:1234", testKey, ""); w.Code != 403 {
		t.Fatalf("remote: %d", w.Code)
	}
}

func TestDeskClockRoutes(t *testing.T) {
	withFakeControl(t)
	f := withFakeMusic(t)
	e := newEnv(t, func(*Options, *registry.Options) {})
	var v deskClockView
	json.Unmarshal(e.req("GET", "/api/app/deskclock", local, testKey, "").Body.Bytes(), &v)
	if !v.Supported || v.Enabled || v.Place != "top-right" || v.Size != "medium" || len(v.Displays) != 2 {
		t.Fatalf("defaults: %+v", v)
	}
	for _, bad := range []string{`{"place":"middle"}`, `{"size":"huge"}`} {
		if w := e.req("PUT", "/api/app/deskclock", local, testKey, bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	w := e.req("PUT", "/api/app/deskclock", local, testKey, `{"enabled":true,"place":"full","monitor":"all"}`)
	if w.Code != 200 {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	f.mu.Lock()
	d, u := f.desk, f.deskURL
	f.mu.Unlock()
	if d == nil || d.Place != "full" || d.Monitor != "all" {
		t.Fatalf("shown with %+v", d)
	}
	// the page: the control page, with a launch token of its own and the display it's on
	if !strings.Contains(u, "#launch=") || !strings.HasSuffix(u, "&control=1&desk=%5C%5C.%5CDISPLAY2") {
		t.Fatalf("url %q", u)
	}
	w = e.req("PUT", "/api/app/deskclock", local, testKey, `{"enabled":false}`)
	if c := e.cfg.Get().DeskClock; w.Code != 200 || c.Enabled {
		t.Fatalf("off: %d %+v", w.Code, c)
	}
	if f.deskHid == 0 {
		t.Fatal("not hidden")
	}
}

// The desktop clock's pages and the control screen each keep a session of their own: one page's launch never ends
// another's session.
func TestDeskClockSessions(t *testing.T) {
	withFakeControl(t)
	withFakeMusic(t)
	e := newEnv(t, func(*Options, *registry.Options) {})
	open := func(u string) string { _, ck := exchangeLaunch(t, e, u); return ck }
	ctl := open(e.srv.ControlURL())
	d1 := open(e.srv.DeskClockURL(`\\.\DISPLAY1`))
	d2 := open(e.srv.DeskClockURL(`\\.\DISPLAY2`))
	d1b := open(e.srv.DeskClockURL(`\\.\DISPLAY1`)) // that page loaded again: it replaces only its own
	e.srv.authMu.Lock()
	defer e.srv.authMu.Unlock()
	for i, c := range []string{ctl, d2, d1b} {
		if e.srv.sessions[auth.HashToken(c)] == nil {
			t.Errorf("session %d gone", i)
		}
	}
	if e.srv.sessions[auth.HashToken(d1)] != nil {
		t.Error("the display's earlier page kept its session")
	}
}

func TestDeskClockWindowOps(t *testing.T) {
	withFakeControl(t)
	f := withFakeMusic(t)
	e := newEnv(t, func(*Options, *registry.Options) {})
	e.req("PUT", "/api/app/deskclock", local, testKey, `{"enabled":true}`)
	if w := e.req("POST", "/api/app/control/window", local, testKey, `{"op":"reset","desk":"\\\\.\\DISPLAY2"}`); w.Code != 200 {
		t.Fatalf("reset: %d %s", w.Code, w.Body)
	}
	if w := e.req("POST", "/api/app/control/window", local, testKey, `{"op":"close","desk":"\\\\.\\DISPLAY2"}`); w.Code != 200 {
		t.Fatalf("close: %d %s", w.Code, w.Body)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.deskRes) != 1 || f.deskRes[0] != `\\.\DISPLAY2` {
		t.Errorf("reset %v", f.deskRes)
	}
	if e.cfg.Get().DeskClock.Enabled || f.deskOn {
		t.Error("close left the desktop clock on")
	}
}

func TestMusicRun(t *testing.T) {
	withFakeControl(t)
	f := withFakeMusic(t)
	f.captions = []string{"we will", "we will run away together.", "we will run away together. under the lights.",
		"we will run away together. under the lights. we will run away together."}
	e := newEnv(t, func(*Options, *registry.Options) {})
	t.Cleanup(e.srv.musicStopped)
	e.req("PUT", "/api/app/deskclock", local, testKey, `{"enabled":true,"monitor":"all"}`)
	if w := e.req("PUT", "/api/app/music", local, testKey, `{"enabled":true}`); w.Code != 200 {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	// the stream: frames and the state
	ctx, cancel := context.WithCancel(context.Background())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/app/music/stream", nil).WithContext(ctx)
	streamed := make(chan struct{})
	go func() { e.srv.musicStream(rec, req); close(streamed) }()

	var v musicView
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		v = musicViewOf(t, e.req("GET", "/api/app/music", local, testKey, "").Body.String())
		if v.State.Mood != "" && len(v.State.Lines) >= 3 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	st := v.State
	if !st.Playing || st.Title != "Strobe" || st.Source != "livecaptions" || st.Approx {
		t.Fatalf("state %+v", st)
	}
	if st.Mood != music.Energetic {
		t.Errorf("mood %q (tempo %v), want energetic", st.Mood, st.Tempo)
	}
	last := st.Lines[len(st.Lines)-1]
	if len(st.Lines) < 3 || !last.Featured || len(last.Why) == 0 || last.Why[0] != music.WhyHook {
		t.Errorf("lines %+v: the repeated line should be featured as the hook", st.Lines)
	}
	// roles: no control screen open, the desktop clock shows the control page: it has them all
	if r := st.Roles["control"]; len(r) != 3 {
		t.Errorf("roles %v", st.Roles)
	}
	cancel()
	<-streamed
	body := rec.Body.String()
	if !strings.Contains(body, "event: f\ndata: {\"b\":[") || !strings.Contains(body, "event: s\n") {
		t.Errorf("stream: %.300s", body)
	}
	// turning it off ends the run and forgets the captions
	e.req("PUT", "/api/app/music", local, testKey, `{"enabled":false}`)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v = musicViewOf(t, e.req("GET", "/api/app/music", local, testKey, "").Body.String()); !v.State.Playing {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v.State.Playing || len(v.State.Lines) != 0 {
		t.Fatalf("after off: %+v", v.State)
	}
}
