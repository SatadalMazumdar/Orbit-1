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

// fakeMusic stands in for the loopback (a 128 BPM kick, fed as fast as it's taken) and the desktop clock.
type fakeMusic struct {
	mu       sync.Mutex
	desk     *platform.DeskClockOptions
	deskHid  int
	deskSeen int
}

func withFakeMusic(t *testing.T) *fakeMusic {
	t.Helper()
	f := &fakeMusic{}
	lb, su, ds, dh, dst, dm, dsu, we, me, mn := musicLoopback, musicSupported, musicDeskShow, musicDeskHide,
		musicDeskStatus, musicDeskMusic, musicDeskSupport, musicWatchEvery, musicMoodEvery, mediaNow
	t.Cleanup(func() {
		musicLoopback, musicSupported, musicDeskShow, musicDeskHide, musicDeskStatus, musicDeskMusic, musicDeskSupport,
			musicWatchEvery, musicMoodEvery, mediaNow = lb, su, ds, dh, dst, dm, dsu, we, me, mn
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
	musicSupported = func() bool { return true }
	musicDeskSupport = func() bool { return true }
	musicDeskShow = func(o platform.DeskClockOptions) { f.mu.Lock(); f.desk = &o; f.mu.Unlock() }
	musicDeskHide = func() { f.mu.Lock(); f.deskHid++; f.mu.Unlock() }
	musicDeskStatus = func() platform.DeskClockStat {
		return platform.DeskClockStat{Shown: true, Monitors: []string{`\\.\DISPLAY2`, `\\.\DISPLAY1`}}
	}
	musicDeskMusic = func(m *platform.DeskMusic) {
		if m != nil {
			f.mu.Lock()
			f.deskSeen++
			f.mu.Unlock()
		}
	}
	musicWatchEvery, musicMoodEvery = 20*time.Millisecond, 50*time.Millisecond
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
	if !v.Supported || v.Enabled || v.Mood != "auto" || v.Control != "on" {
		t.Fatalf("defaults: %+v", v)
	}
	for _, bad := range []string{`{"mood":"happy"}`, `{"control":"yes"}`} {
		if w := e.req("PUT", "/api/app/music", local, testKey, bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	w := e.req("PUT", "/api/app/music", local, testKey, `{"mood":"sad","control":"off"}`)
	if v = musicViewOf(t, w.Body.String()); w.Code != 200 || v.Mood != "sad" || v.Control != "off" {
		t.Fatalf("put: %d %+v", w.Code, v)
	}
	w = e.req("PUT", "/api/app/music", local, testKey, `{"mood":"auto","control":"on"}`)
	if c := e.cfg.Get().Music; w.Code != 200 || c.Mood != "" || c.Control != "" {
		t.Fatalf("auto: %d %+v", w.Code, c)
	}
	// the captions this screen once had are gone: their op and their settings' keys are ignored
	if w := e.req("POST", "/api/app/music", local, testKey, `{"op":"livecaptions"}`); w.Code == 200 {
		t.Fatalf("livecaptions op still there: %d", w.Code)
	}
	if w := e.req("PUT", "/api/app/music", local, testKey, `{"captions":"off","speech":"off"}`); w.Code != 200 {
		t.Fatalf("old keys: %d %s", w.Code, w.Body)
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
	if !v.Supported || v.Enabled || v.Place != "top-right" || v.Size != "medium" || !v.Music || len(v.Displays) != 2 {
		t.Fatalf("defaults: %+v", v)
	}
	for _, bad := range []string{`{"place":"middle"}`, `{"size":"huge"}`, `{"hour12":"yes"}`} {
		if w := e.req("PUT", "/api/app/deskclock", local, testKey, bad); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	w := e.req("PUT", "/api/app/deskclock", local, testKey, `{"enabled":true,"place":"full","monitor":"all","seconds":true,"hour12":true}`)
	if w.Code != 200 {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	f.mu.Lock()
	d := f.desk
	f.mu.Unlock()
	if d == nil || d.Place != "full" || d.Monitor != "all" || !d.Seconds || d.Hour12 == nil || !*d.Hour12 || d.Music {
		t.Fatalf("shown with %+v (music stays off while the music screen is)", d)
	}
	w = e.req("PUT", "/api/app/deskclock", local, testKey, `{"hour12":null,"enabled":false}`)
	if c := e.cfg.Get().DeskClock; w.Code != 200 || c.Hour12 != nil || c.Enabled {
		t.Fatalf("off: %d %+v", w.Code, c)
	}
	if f.deskHid == 0 {
		t.Fatal("not hidden")
	}
}

func TestMusicRun(t *testing.T) {
	withFakeControl(t)
	f := withFakeMusic(t)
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
		if v.State.Mood != "" && len(v.State.Roles) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	st := v.State
	if !st.Playing || st.Title != "Strobe" {
		t.Fatalf("state %+v", st)
	}
	if st.Mood != music.Energetic {
		t.Errorf("mood %q (tempo %v), want energetic", st.Mood, st.Tempo)
	}
	// roles: no control screen open, two desktop displays: left gets what's playing, right the visualizer
	if r := st.Roles[`\\.\DISPLAY1`]; len(r) == 0 || r[0] != music.RoleNowPlaying {
		t.Errorf("roles %v", st.Roles)
	}
	f.mu.Lock()
	seen := f.deskSeen
	f.mu.Unlock()
	if seen == 0 {
		t.Error("the desktop clock got no music")
	}
	cancel()
	<-streamed
	body := rec.Body.String()
	if !strings.Contains(body, "event: f\ndata: {\"b\":[") || !strings.Contains(body, "event: s\n") {
		t.Errorf("stream: %.300s", body)
	}
	// turning it off ends the run and forgets what played
	e.req("PUT", "/api/app/music", local, testKey, `{"enabled":false}`)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v = musicViewOf(t, e.req("GET", "/api/app/music", local, testKey, "").Body.String()); !v.State.Playing {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v.State.Playing || v.State.Title != "" {
		t.Fatalf("after off: %+v", v.State)
	}
}
