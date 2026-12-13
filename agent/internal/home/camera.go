// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"orbit/internal/home/media"
	"orbit/internal/home/onvif"
	"orbit/internal/home/rtsp"
)

// A camera at run time: its streams (pulled from the camera only while someone needs them: a live view, the
// recorder), its motion watcher (an ONVIF PullPoint subscription while it is armed or a routine or the screen-off
// option needs it) and its recorder (while armed). Nothing about the picture is analysed on the PC.

const (
	liveLinger   = 10 * time.Second // a stream nobody watches any more is kept this long (a reload, a second viewer)
	subQueue     = 96               // pictures queued per viewer before it skips to the next key frame
	motionStuck  = 10 * time.Minute // motion "on" this long without another event is taken as ended
	retryMin     = 2 * time.Second
	retryMax     = time.Minute
	probeTimeout = 15 * time.Second
)

type camRun struct {
	m      *Manager
	ctx    context.Context
	cancel context.CancelFunc

	mu       sync.Mutex
	cfg      Camera
	pass     string
	streams  map[string]*stream
	watching bool // the motion watcher runs
	armed    bool
	rec      *recorder
	motion   bool
	motionAt time.Time // the last motion event (start or refresh)
	since    time.Time // when the watcher started (no motion seen since then counts from here)
	err      string    // the motion watcher's last error
}

func newCamRun(m *Manager, parent context.Context, c Camera, pass string) *camRun {
	ctx, cancel := context.WithCancel(parent)
	return &camRun{m: m, ctx: ctx, cancel: cancel, cfg: c, pass: pass, streams: map[string]*stream{}}
}

func (c *camRun) stop() {
	c.cancel()
	c.mu.Lock()
	rec := c.rec
	c.rec = nil
	streams := c.streams
	c.mu.Unlock()
	if rec != nil {
		rec.close()
	}
	for _, s := range streams {
		s.halt()
	}
}

// syncCamerasLocked makes the running cameras match the config (m.mu held).
func (m *Manager) syncCamerasLocked() {
	cfg := m.store.Get()
	seen := map[string]bool{}
	for _, c := range cfg.Cameras {
		seen[c.ID] = true
		pass := m.store.Secret(SecretCamera(c.ID))
		cr := m.cams[c.ID]
		if cr != nil {
			cr.mu.Lock()
			same := cr.cfg.Main.URI == c.Main.URI && cr.cfg.Sub.URI == c.Sub.URI && cr.cfg.User == c.User && cr.pass == pass &&
				cr.cfg.Device == c.Device && cr.cfg.Record == c.Record
			cr.cfg.Name, cr.cfg.Snapshot, cr.cfg.PTZ = c.Name, c.Snapshot, c.PTZ
			cr.mu.Unlock()
			if !same {
				cr.stop()
				cr = nil
			}
		}
		if cr == nil {
			cr = newCamRun(m, m.ctx, c, pass)
			m.cams[c.ID] = cr
		}
		cr.setArmed(c.Armed, cfg.Recording)
		cr.setWatching(c.Armed || len(m.wants[c.ID]) > 0)
	}
	for id, cr := range m.cams {
		if !seen[id] {
			cr.stop()
			delete(m.cams, id)
		}
	}
}

func (m *Manager) cam(id string) (*camRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return nil, ErrOff
	}
	c := m.cams[id]
	if c == nil {
		return nil, errors.New("no such camera")
	}
	return c, nil
}

// ---- streams ----

// stream is one profile of a camera pulled over RTSP and fanned out to its subscribers.
type stream struct {
	c       *camRun
	which   string // main | sub
	mu      sync.Mutex
	subs    map[*Sub]bool
	keep    bool // the recorder needs it whatever the viewers do
	running bool
	cancel  context.CancelFunc
	idle    *time.Timer
	params  media.Params
	err     string
}

// Sub is a subscriber to a stream: pictures arrive on C (closed when the stream ends for good).
type Sub struct {
	C      chan media.AU
	s      *stream
	skip   bool
	closed bool
	Params func() media.Params
}

// Close ends the subscription.
func (u *Sub) Close() {
	u.s.unsubscribe(u)
}

func (c *camRun) stream(which string) *stream {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.streams[which]
	if s == nil {
		s = &stream{c: c, which: which, subs: map[*Sub]bool{}}
		c.streams[which] = s
	}
	return s
}

func (c *camRun) uri(which string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if which == "main" {
		return c.cfg.Main.URI
	}
	if c.cfg.Sub.URI == "" {
		return c.cfg.Main.URI
	}
	return c.cfg.Sub.URI
}

func (s *stream) subscribe() *Sub {
	u := &Sub{C: make(chan media.AU, subQueue), s: s, skip: true}
	u.Params = func() media.Params {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.params
	}
	s.mu.Lock()
	s.subs[u] = true
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	s.startLocked()
	s.mu.Unlock()
	return u
}

func (s *stream) unsubscribe(u *Sub) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.subs[u] {
		return
	}
	delete(s.subs, u)
	if !u.closed {
		u.closed = true
		close(u.C)
	}
	s.maybeIdleLocked()
}

func (s *stream) setKeep(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keep = on
	if on {
		if s.idle != nil {
			s.idle.Stop()
			s.idle = nil
		}
		s.startLocked()
	} else {
		s.maybeIdleLocked()
	}
}

func (s *stream) maybeIdleLocked() {
	if len(s.subs) > 0 || s.keep || !s.running || s.idle != nil {
		return
	}
	s.idle = time.AfterFunc(liveLinger, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.idle = nil
		if len(s.subs) == 0 && !s.keep && s.running {
			s.cancel()
			s.running = false
		}
	})
}

func (s *stream) halt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	if s.running {
		s.cancel()
		s.running = false
	}
	for u := range s.subs {
		if !u.closed {
			u.closed = true
			close(u.C)
		}
		delete(s.subs, u)
	}
}

func (s *stream) startLocked() {
	if s.running || s.c.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithCancel(s.c.ctx)
	s.running, s.cancel = true, cancel
	go s.pull(ctx)
}

// pull reads the camera until ctx ends, reconnecting with a growing wait.
func (s *stream) pull(ctx context.Context) {
	wait := retryMin
	for ctx.Err() == nil {
		start := time.Now()
		err := s.once(ctx)
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		if err != nil {
			s.err = err.Error()
		}
		s.mu.Unlock()
		if time.Since(start) > time.Minute {
			wait = retryMin
		}
		s.c.m.hooks.Log("home: camera %q %s stream: %v (again in %s)", s.c.name(), s.which, err, wait)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, retryMax)
	}
}

func (c *camRun) name() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.Name
}

func (c *camRun) creds() (string, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg.User, c.pass
}

func (s *stream) once(ctx context.Context) error {
	user, pass := s.c.creds()
	dctx, cancel := context.WithTimeout(ctx, probeTimeout)
	sess, err := rtsp.Dial(dctx, s.c.uri(s.which), user, pass)
	cancel()
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, sess.Close)
	defer stop()
	defer sess.Close()
	s.mu.Lock()
	s.params, s.err = sess.Video.Params, ""
	s.mu.Unlock()
	return sess.Read(func(au media.AU) {
		s.mu.Lock()
		s.params = sess.Video.Params
		for u := range s.subs {
			if u.skip && !au.Key {
				continue
			}
			select {
			case u.C <- au:
				u.skip = false
			default:
				u.skip = true // a slow viewer: drop until the next key frame instead of queueing delay
			}
		}
		s.mu.Unlock()
	})
}

// Live subscribes to a camera's live pictures: which = sub (the default: H.264 at a size every viewer plays) or
// main. Close the Sub when done.
func (m *Manager) Live(id, which string) (*Sub, error) {
	c, err := m.cam(id)
	if err != nil {
		return nil, err
	}
	if which != "main" {
		which = "sub"
	}
	u := c.stream(which).subscribe()
	return u, nil
}

// ---- motion ----

func (c *camRun) setWatching(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if on == c.watching {
		return
	}
	c.watching = on
	if on {
		c.since = time.Now()
		go c.watchMotion()
	}
}

func (c *camRun) watchingNow() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.watching && c.ctx.Err() == nil
}

func (c *camRun) onvifClient() (*onvif.Client, error) {
	c.mu.Lock()
	dev, user, pass := c.cfg.Device, c.cfg.User, c.pass
	c.mu.Unlock()
	return onvif.New(dev, user, pass)
}

// watchMotion keeps a PullPoint subscription while the camera is watched.
func (c *camRun) watchMotion() {
	wait := retryMin
	for c.watchingNow() {
		err := c.motionOnce()
		if !c.watchingNow() {
			break
		}
		c.mu.Lock()
		if err != nil {
			c.err = err.Error()
		}
		c.mu.Unlock()
		c.m.hooks.Log("home: camera %q motion events: %v (again in %s)", c.name(), err, wait)
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, retryMax)
	}
	c.setMotion(false, time.Now())
}

func (c *camRun) motionOnce() error {
	cl, err := c.onvifClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()
	sub, err := cl.Subscribe(ctx)
	if err != nil {
		return err
	}
	defer func() {
		cctx, cc := context.WithTimeout(context.Background(), 3*time.Second)
		sub.Close(cctx)
		cc()
	}()
	c.mu.Lock()
	c.err = ""
	c.mu.Unlock()
	for c.watchingNow() {
		evs, err := sub.Pull(ctx, 10*time.Second)
		if err != nil {
			return err
		}
		for _, e := range evs {
			if e.Motion != nil {
				c.setMotion(*e.Motion, time.Now())
			}
		}
		c.mu.Lock()
		stuck := c.motion && time.Since(c.motionAt) > motionStuck
		c.mu.Unlock()
		if stuck {
			c.setMotion(false, time.Now())
		}
	}
	return nil
}

// setMotion records the camera's motion state; a start raises a routine event and starts a recording.
func (c *camRun) setMotion(on bool, at time.Time) {
	c.mu.Lock()
	was := c.motion
	c.motion = on
	if on {
		c.motionAt = at
	}
	rec, name, id := c.rec, c.cfg.Name, c.cfg.ID
	c.mu.Unlock()
	if rec != nil {
		rec.motion(on)
	}
	if on == was {
		return
	}
	c.m.hooks.Changed()
	if on {
		clip := ""
		if rec != nil {
			clip = rec.current()
		}
		c.m.event(Event{Type: "camera_motion", ID: id, Name: name, State: "motion", Clip: clip, At: at, Detail: "Motion at " + name})
	} else {
		c.m.event(Event{Type: "camera_motion", ID: id, Name: name, State: "still", At: at, Detail: "No more motion at " + name})
	}
}

// MotionState is a camera's motion as last reported: whether it sees motion now, when it last did (zero = not
// since watching began, then Since is when watching began).
type MotionState struct {
	Watching bool      `json:"watching"`
	Motion   bool      `json:"motion"`
	Last     time.Time `json:"last,omitzero"`
	Since    time.Time `json:"since,omitzero"`
	Error    string    `json:"error,omitempty"`
}

// Motion reports a camera's motion state.
func (m *Manager) Motion(id string) (MotionState, bool) {
	c, err := m.cam(id)
	if err != nil {
		return MotionState{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return MotionState{Watching: c.watching, Motion: c.motion, Last: c.motionAt, Since: c.since, Error: c.err}, true
}

// ---- arming and recording ----

func (c *camRun) setArmed(on bool, r Recording) {
	c.mu.Lock()
	if on == c.armed {
		if c.rec != nil {
			c.rec.setRules(r)
		}
		c.mu.Unlock()
		return
	}
	c.armed = on
	which := c.cfg.Record
	var old *recorder
	if on {
		c.rec = newRecorder(c, which, r)
	} else {
		old, c.rec = c.rec, nil
	}
	rec := c.rec
	c.mu.Unlock()
	if which != "sub" {
		which = "main"
	}
	if on {
		go rec.run(c.stream(which))
	} else if old != nil {
		old.close()
	}
}

// ---- PTZ and snapshots ----

// Move pans / tilts / zooms the camera (each -1..1) until Stop; the camera stops by itself after a second if no
// Stop comes (a lost connection can't leave it turning).
func (m *Manager) Move(ctx context.Context, id string, pan, tilt, zoom float64) error {
	c, err := m.cam(id)
	if err != nil {
		return err
	}
	cl, err := c.onvifClient()
	if err != nil {
		return err
	}
	tok := c.profileToken()
	if err := cl.Move(ctx, tok, pan, tilt, zoom); err != nil {
		return err
	}
	return nil
}

// StopMove stops a pan / tilt / zoom.
func (m *Manager) StopMove(ctx context.Context, id string) error {
	c, err := m.cam(id)
	if err != nil {
		return err
	}
	cl, err := c.onvifClient()
	if err != nil {
		return err
	}
	return cl.Stop(ctx, c.profileToken())
}

func (c *camRun) profileToken() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Main.Token != "" {
		return c.cfg.Main.Token
	}
	return c.cfg.Sub.Token
}

// Snapshot is a JPEG from the camera's snapshot address.
func (m *Manager) Snapshot(ctx context.Context, id string) ([]byte, error) {
	c, err := m.cam(id)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	uri := c.cfg.Snapshot
	c.mu.Unlock()
	if uri == "" {
		return nil, errors.New("this camera has no snapshot address")
	}
	cl, err := c.onvifClient()
	if err != nil {
		return nil, err
	}
	return cl.Snapshot(ctx, uri)
}

// ---- adding a camera ----

// Probe connects to a camera by its ONVIF address and fills in a Camera: who it is, its biggest profile as the main
// stream and its smallest as the sub stream (each checked over RTSP for its real codec and size), its snapshot
// address and whether it pans and tilts. host must be on the home network.
func Probe(ctx context.Context, host, user, pass string) (Camera, error) {
	h, err := LANHost(host)
	if err != nil {
		return Camera{}, err
	}
	dev, err := onvif.DeviceURL(h)
	if err != nil {
		return Camera{}, err
	}
	cl, err := onvif.New(dev, user, pass)
	if err != nil {
		return Camera{}, err
	}
	info, err := cl.Info(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "can't reach") && !strings.Contains(h, ":") {
			return Camera{}, fmt.Errorf("%w (many cameras use port 8000 or 8080 for ONVIF: try %s:8000)", err, h)
		}
		return Camera{}, err
	}
	profs, err := cl.Profiles(ctx)
	if err != nil {
		return Camera{}, err
	}
	sort.SliceStable(profs, func(i, j int) bool { return profs[i].Width*profs[i].Height > profs[j].Width*profs[j].Height })
	c := Camera{Host: h, Device: dev, User: user, Model: strings.TrimSpace(info.Manufacturer + " " + info.Model), PTZ: cl.HasPTZ(ctx) && profs[0].HasPTZ}
	fill := func(p onvif.Profile) (Stream, error) {
		uri, err := cl.StreamURI(ctx, p.Token)
		if err != nil {
			return Stream{}, err
		}
		st := Stream{Token: p.Token, URI: uri, Codec: p.Codec, Width: p.Width, Height: p.Height}
		dctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		sess, err := rtsp.Dial(dctx, uri, user, pass)
		if err != nil {
			return st, err
		}
		defer sess.Close()
		st.Codec = sess.Video.Codec
		if inf, err := media.ParseSPS(sess.Video.Codec, sess.Video.Params.SPS); err == nil {
			st.Width, st.Height = inf.Width, inf.Height
		}
		return st, nil
	}
	if c.Main, err = fill(profs[0]); err != nil {
		return Camera{}, fmt.Errorf("the camera's video: %w", err)
	}
	if len(profs) > 1 {
		if sub, err := fill(profs[len(profs)-1]); err == nil {
			c.Sub = sub
		}
	}
	if snap, err := cl.SnapshotURI(ctx, profs[len(profs)-1].Token); err == nil {
		c.Snapshot = snap
	}
	c.Name = "Camera"
	if info.Model != "" {
		c.Name = strings.TrimSpace(info.Manufacturer + " camera")
	}
	return c, nil
}

// LiveStream says which stream live view uses: the sub stream when it is H.264 (every WebView2 and Android phone
// plays it), else the main stream when that is H.264, else the sub stream anyway.
func LiveStream(c Camera) string {
	switch {
	case c.Sub.URI != "" && c.Sub.Codec == media.H264:
		return "sub"
	case c.Main.Codec == media.H264:
		return "main"
	case c.Sub.URI != "":
		return "sub"
	}
	return "main"
}
