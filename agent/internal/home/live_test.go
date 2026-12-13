// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestLiveRecord probes a real camera (ORBIT_CAM_HOST = its ONVIF host:port, ORBIT_CAM_USER_FILE,
// ORBIT_CAM_PASS_FILE), arms it, pretends the camera reported motion for a few seconds and checks that a clip was
// saved (in ORBIT_CAM_OUT, a folder, when set: check it with ffprobe). Skipped without them.
func TestLiveRecord(t *testing.T) {
	host := os.Getenv("ORBIT_CAM_HOST")
	if host == "" {
		t.Skip("no ORBIT_CAM_HOST")
	}
	u, _ := os.ReadFile(os.Getenv("ORBIT_CAM_USER_FILE"))
	p, _ := os.ReadFile(os.Getenv("ORBIT_CAM_PASS_FILE"))
	user, pass := strings.TrimSpace(string(u)), strings.TrimSpace(string(p))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cam, err := Probe(ctx, host, user, pass)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	t.Logf("probed %s main %s %dx%d sub %s %dx%d ptz %v snapshot %v live %s", cam.Model, cam.Main.Codec, cam.Main.Width, cam.Main.Height,
		cam.Sub.Codec, cam.Sub.Width, cam.Sub.Height, cam.PTZ, cam.Snapshot != "", LiveStream(cam))
	dir := os.Getenv("ORBIT_CAM_OUT")
	if dir == "" {
		dir = t.TempDir()
	}
	s, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	cam.ID = "c00c0ffee"
	cam.Armed = true
	cam.Record = os.Getenv("ORBIT_CAM_RECORD")
	s.Update(func(c *Config) error {
		c.Cameras = []Camera{cam}
		c.Recording.PreSec, c.Recording.PostSec = 5, 5
		return nil
	})
	s.SetSecrets(map[string]string{SecretCamera(cam.ID): pass})
	m := NewManager(s, Hooks{Log: func(f string, a ...any) { t.Logf(f, a...) }, Event: func(e Event) { t.Logf("event %+v", e) }})
	m.Start()
	defer m.Stop()
	// live view on the sub stream meanwhile
	live, err := m.Live(cam.ID, LiveStream(cam))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(8 * time.Second) // the pre-roll fills
	c, _ := m.cam(cam.ID)
	c.setMotion(true, time.Now())
	time.Sleep(6 * time.Second)
	c.setMotion(false, time.Now())
	n := 0
	for len(live.C) > 0 {
		<-live.C
		n++
	}
	live.Close()
	t.Logf("live view queued %d pictures", n)
	if jpg, err := m.Snapshot(ctx, cam.ID); err == nil {
		t.Logf("snapshot %d bytes", len(jpg))
	} else {
		t.Logf("snapshot: %v", err)
	}
	time.Sleep(8 * time.Second) // post-roll
	clips := s.Clips("")
	if len(clips) == 0 {
		t.Fatal("no clip")
	}
	for _, cl := range clips {
		t.Logf("clip %s %.1f s %d bytes %s %dx%d live %v file %s", cl.ID, cl.Seconds, cl.Bytes, cl.Codec, cl.Width, cl.Height, cl.Live, s.ClipPath(cl.ID))
	}
	if clips[0].Live || clips[0].Seconds < 10 {
		t.Errorf("clip %+v", clips[0])
	}
}

// TestLiveMotion arms a real camera (as TestLiveRecord; ORBIT_CAM_MOTION=1 to run), moves it with PTZ so its own
// motion detection fires, and waits for the ONVIF motion event and the clip it records. Moving the camera changes
// where it points: it is moved back the same way.
func TestLiveMotion(t *testing.T) {
	host := os.Getenv("ORBIT_CAM_HOST")
	if host == "" || os.Getenv("ORBIT_CAM_MOTION") == "" {
		t.Skip("no ORBIT_CAM_HOST / ORBIT_CAM_MOTION")
	}
	u, _ := os.ReadFile(os.Getenv("ORBIT_CAM_USER_FILE"))
	p, _ := os.ReadFile(os.Getenv("ORBIT_CAM_PASS_FILE"))
	user, pass := strings.TrimSpace(string(u)), strings.TrimSpace(string(p))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cam, err := Probe(ctx, host, user, pass)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	dir := os.Getenv("ORBIT_CAM_OUT")
	if dir == "" {
		dir = t.TempDir()
	}
	s, err := Open(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	cam.ID, cam.Armed = "c00c0ffee", true
	s.Update(func(c *Config) error {
		c.Cameras = []Camera{cam}
		c.Recording.PreSec, c.Recording.PostSec = 5, 5
		return nil
	})
	s.SetSecrets(map[string]string{SecretCamera(cam.ID): pass})
	motion := make(chan Event, 8)
	m := NewManager(s, Hooks{Log: func(f string, a ...any) { t.Logf(f, a...) }, Event: func(e Event) {
		t.Logf("event %s %s %s", e.Type, e.State, e.Detail)
		if e.Type == "camera_motion" {
			motion <- e
		}
	}})
	m.Start()
	defer m.Stop()
	for i := 0; i < 40; i++ {
		if ms, _ := m.Motion(cam.ID); ms.Watching {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	time.Sleep(8 * time.Second) // the subscription settles, the pre-roll fills
	move := func(pan float64) {
		if err := m.Move(ctx, cam.ID, pan, 0, 0); err != nil {
			t.Fatalf("move: %v", err)
		}
		time.Sleep(1500 * time.Millisecond)
		m.StopMove(ctx, cam.ID)
	}
	move(0.6)
	time.Sleep(time.Second)
	move(-0.6)
	select {
	case e := <-motion:
		t.Logf("motion event after PTZ: %s", e.State)
	case <-time.After(40 * time.Second):
		ms, _ := m.Motion(cam.ID)
		t.Fatalf("no motion event (state %+v)", ms)
	}
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if cl := s.Clips(""); len(cl) > 0 && !cl[0].Live {
			t.Logf("clip %s %.1f s %d bytes %s %dx%d file %s", cl[0].ID, cl[0].Seconds, cl[0].Bytes, cl[0].Codec, cl[0].Width, cl[0].Height, s.ClipPath(cl[0].ID))
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("no finished clip: %+v", s.Clips(""))
}
