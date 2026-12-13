// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"orbit/internal/home/media"
)

// Recording on motion: while a camera is armed its record stream is pulled all the time and the last PreSec seconds
// are kept in memory (from a key frame on). Motion starts a clip with what was kept, then everything until PostSec
// after the motion ends, at most MaxSec (a longer motion goes on in the next clip). Clips are fragmented MP4 files in
// <DataDir>/Home/clips/<camera id>/<YYYYMMDD-HHMMSS>.mp4 with a small .json beside each.

// Clip is one recording.
type Clip struct {
	ID       string    `json:"id"` // <camera id>/<file name without .mp4>
	Camera   string    `json:"camera"`
	Name     string    `json:"name"` // the camera's name when it was recorded
	Start    time.Time `json:"start"`
	Seconds  float64   `json:"seconds"`
	Bytes    int64     `json:"bytes"`
	Codec    string    `json:"codec"`
	Width    int       `json:"width,omitempty"`
	Height   int       `json:"height,omitempty"`
	Live     bool      `json:"live,omitempty"`     // still being recorded
	Uploaded bool      `json:"uploaded,omitempty"` // on Google Drive
	DriveID  string    `json:"driveId,omitempty"`
}

var clipRE = regexp.MustCompile(`^c[0-9a-f]{8}/\d{8}-\d{6}(-\d+)?$`)

// ValidClipID reports whether id names a clip (and nothing outside the clips folder).
func ValidClipID(id string) bool { return clipRE.MatchString(id) }

// ClipsDir is where clips are saved now.
func (s *Store) ClipsDir() string { return s.clipsDir() }

// clipsDir is where clips are saved: Recording.Folder, else "clips" in Home's own folder.
func (s *Store) clipsDir() string {
	s.mu.Lock()
	f := s.cfg.Recording.Folder
	s.mu.Unlock()
	if f != "" {
		return f
	}
	return filepath.Join(s.dir, "clips")
}

// ClipPath is a clip's file.
func (s *Store) ClipPath(id string) string {
	return filepath.Join(s.clipsDir(), filepath.FromSlash(id)+".mp4")
}

type recorder struct {
	c     *camRun
	which string

	mu     sync.Mutex
	rules  Recording
	sub    *Sub
	ring   []media.AU
	file   *os.File
	w      *media.Writer
	clip   Clip
	moving bool
	stopAt time.Time
	closed bool
}

func newRecorder(c *camRun, which string, r Recording) *recorder {
	return &recorder{c: c, which: which, rules: r}
}

func (r *recorder) setRules(x Recording) {
	r.mu.Lock()
	r.rules = x
	r.mu.Unlock()
}

// run subscribes to the stream and keeps it until close.
func (r *recorder) run(s *stream) {
	s.setKeep(true)
	defer s.setKeep(false)
	u := s.subscribe()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		u.Close()
		return
	}
	r.sub = u
	r.mu.Unlock()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case au, ok := <-u.C:
			if !ok {
				r.finish()
				return
			}
			r.push(au, u.Params())
		case <-tick.C:
			r.mu.Lock()
			late := r.w != nil && !r.moving && time.Now().After(r.stopAt)
			r.mu.Unlock()
			if late { // the stream stalled after the motion ended: close the clip anyway
				r.finish()
			}
		}
	}
}

func (r *recorder) close() {
	r.mu.Lock()
	r.closed = true
	u := r.sub
	r.mu.Unlock()
	if u != nil {
		u.Close() // run sees the channel close and finishes the clip
	} else {
		r.finish()
	}
}

func (r *recorder) current() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.w == nil {
		return ""
	}
	return r.clip.ID
}

// motion is told when the camera's motion starts and ends.
func (r *recorder) motion(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.moving = on
	if !on {
		r.stopAt = time.Now().Add(time.Duration(r.rules.PostSec) * time.Second)
	}
}

func (r *recorder) push(au media.AU, p media.Params) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	// the pre-roll: from the newest key frame that is at least PreSec old
	r.ring = append(r.ring, au)
	pre := time.Duration(r.rules.PreSec) * time.Second
	cut := 0
	for i, x := range r.ring {
		if x.Key && au.PTS-x.PTS >= pre {
			cut = i
		}
	}
	if cut > 0 {
		r.ring = append([]media.AU(nil), r.ring[cut:]...)
	}
	if len(r.ring) > 3000 { // a camera with no key frames for minutes: keep memory bounded
		r.ring = r.ring[len(r.ring)-3000:]
	}
	if r.w == nil {
		if r.moving && r.ring[0].Key {
			if err := r.startLocked(p); err != nil {
				r.c.m.hooks.Log("home: camera %q can't record: %v", r.c.name(), err)
				r.moving = false
				return
			}
			for _, x := range r.ring {
				r.writeLocked(x)
			}
		}
		return
	}
	r.writeLocked(au)
	long := r.w.Duration() >= time.Duration(r.rules.MaxSec)*time.Second
	if !r.moving && time.Now().After(r.stopAt) || long && au.Key {
		r.finishLocked()
		if long && r.moving { // the motion goes on: a new clip from this key frame
			r.ring = []media.AU{au}
			if r.startLocked(p) == nil {
				r.writeLocked(au)
			}
		}
	}
}

func (r *recorder) startLocked(p media.Params) error {
	if !p.Ready() {
		return errors.New("the stream's parameter sets aren't known yet")
	}
	r.c.mu.Lock()
	camID, name := r.c.cfg.ID, r.c.cfg.Name
	r.c.mu.Unlock()
	store := r.c.m.store
	dir := filepath.Join(store.clipsDir(), camID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	now := time.Now()
	base := now.Format("20060102-150405")
	id := camID + "/" + base
	for i := 2; ; i++ {
		if _, err := os.Stat(store.ClipPath(id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = camID + "/" + base + "-" + itoa(i)
	}
	f, err := os.OpenFile(store.ClipPath(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w, err := media.NewWriter(f, p)
	if err != nil {
		f.Close()
		os.Remove(f.Name())
		return err
	}
	clip := Clip{ID: id, Camera: camID, Name: name, Start: now.UTC(), Codec: p.Codec, Live: true}
	if inf, err := media.ParseSPS(p.Codec, p.SPS); err == nil {
		clip.Width, clip.Height = inf.Width, inf.Height
	}
	r.file, r.w, r.clip = f, w, clip
	if len(r.ring) > 0 {
		r.clip.Start = now.Add(-(r.ring[len(r.ring)-1].PTS - r.ring[0].PTS)).UTC()
	}
	writeFile(store.ClipPath(id)[:len(store.ClipPath(id))-4]+".json", r.clip)
	r.c.m.hooks.Log("home: camera %q recording %s", name, id)
	r.c.m.hooks.Changed()
	return nil
}

func (r *recorder) writeLocked(au media.AU) {
	if r.w == nil {
		return
	}
	if err := r.w.Write(au); err != nil {
		r.c.m.hooks.Log("home: camera %q recording stopped: %v", r.c.name(), err)
		r.finishLocked()
	}
}

func (r *recorder) finish() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.finishLocked()
}

func (r *recorder) finishLocked() {
	if r.w == nil {
		return
	}
	r.w.Close()
	r.clip.Seconds = r.w.Duration().Seconds()
	r.clip.Bytes = r.w.Written()
	r.clip.Live = false
	r.file.Close()
	store := r.c.m.store
	writeFile(strings.TrimSuffix(store.ClipPath(r.clip.ID), ".mp4")+".json", r.clip)
	r.c.m.hooks.Log("home: clip %s saved (%.0f s)", r.clip.ID, r.clip.Seconds)
	id := r.clip.ID
	r.w, r.file = nil, nil
	r.c.m.hooks.Changed()
	go r.c.m.clipDone(id)
}

func itoa(n int) string {
	b := []byte{}
	for n > 0 || len(b) == 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// ---- the clip list ----

// Clips lists the clips, newest first (camera "" = all).
func (s *Store) Clips(camera string) []Clip {
	var out []Clip
	dirs, _ := os.ReadDir(s.clipsDir())
	for _, d := range dirs {
		if !d.IsDir() || camera != "" && d.Name() != camera {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(s.clipsDir(), d.Name()))
		for _, f := range files {
			name, ok := strings.CutSuffix(f.Name(), ".mp4")
			if !ok {
				continue
			}
			id := d.Name() + "/" + name
			if !ValidClipID(id) {
				continue
			}
			c, ok := s.clip(id)
			if ok {
				out = append(out, c)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}

// Clip reads one clip's details.
func (s *Store) Clip(id string) (Clip, bool) {
	if !ValidClipID(id) {
		return Clip{}, false
	}
	return s.clip(id)
}

func (s *Store) clip(id string) (Clip, bool) {
	p := s.ClipPath(id)
	fi, err := os.Stat(p)
	if err != nil {
		return Clip{}, false
	}
	var c Clip
	if b, err := os.ReadFile(strings.TrimSuffix(p, ".mp4") + ".json"); err == nil {
		json.Unmarshal(b, &c)
	}
	c.ID = id
	c.Camera, _, _ = strings.Cut(id, "/")
	c.Bytes = fi.Size()
	if c.Start.IsZero() {
		c.Start = fi.ModTime().UTC()
	}
	return c, true
}

func (s *Store) saveClip(c Clip) {
	writeFile(strings.TrimSuffix(s.ClipPath(c.ID), ".mp4")+".json", c)
}

// DeleteClip removes a clip from this PC (not from Drive).
func (s *Store) DeleteClip(id string) error {
	if !ValidClipID(id) {
		return errors.New("no such clip")
	}
	p := s.ClipPath(id)
	if c, ok := s.clip(id); ok && c.Live {
		return errors.New("the clip is still being recorded")
	}
	if err := os.Remove(p); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("no such clip")
		}
		return err
	}
	os.Remove(strings.TrimSuffix(p, ".mp4") + ".json")
	return nil
}

// Retention says which clips to delete: older than keepDays, then the oldest while all take more than maxGB.
func Retention(clips []Clip, keepDays, maxGB int, now time.Time) []string {
	var out []string
	sorted := append([]Clip(nil), clips...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Start.Before(sorted[j].Start) })
	var total int64
	for _, c := range sorted {
		total += c.Bytes
	}
	for _, c := range sorted {
		if c.Live {
			continue
		}
		old := keepDays > 0 && now.Sub(c.Start) > time.Duration(keepDays)*24*time.Hour
		big := maxGB > 0 && total > int64(maxGB)<<30
		if old || big {
			out = append(out, c.ID)
			total -= c.Bytes
		}
	}
	return out
}

// upkeep deletes old clips every hour and runs the Drive uploads.
func (m *Manager) upkeep(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	m.sweep(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.sweep(ctx)
		}
	}
}

func (m *Manager) sweep(ctx context.Context) {
	cfg := m.store.Get()
	for _, id := range Retention(m.store.Clips(""), cfg.Recording.KeepDays, cfg.Recording.MaxGB, m.now()) {
		if err := m.store.DeleteClip(id); err == nil {
			m.hooks.Log("home: clip %s deleted (older than %d days or over %d GB)", id, cfg.Recording.KeepDays, cfg.Recording.MaxGB)
		}
	}
	m.driveSweep(ctx)
}

// clipDone runs after a clip is saved: the Drive upload when it is on.
func (m *Manager) clipDone(id string) {
	m.driveKick()
}
