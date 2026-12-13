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
