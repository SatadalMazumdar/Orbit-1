// SPDX-License-Identifier: GPL-3.0-or-later

package rtsp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orbit/internal/home/media"
)

// TestLiveStream reads a real camera (ORBIT_CAM_RTSP = rtsp://host:port/path without credentials,
// ORBIT_CAM_USER_FILE, ORBIT_CAM_PASS_FILE) for a few seconds and writes what came to an MP4 in ORBIT_CAM_OUT (a
// folder) for checking with ffprobe. Skipped without them; nothing secret is printed.
func TestLiveStream(t *testing.T) {
	addr := os.Getenv("ORBIT_CAM_RTSP")
	if addr == "" {
		t.Skip("no ORBIT_CAM_RTSP")
	}
	u, _ := os.ReadFile(os.Getenv("ORBIT_CAM_USER_FILE"))
	p, _ := os.ReadFile(os.Getenv("ORBIT_CAM_PASS_FILE"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, err := Dial(ctx, addr, strings.TrimSpace(string(u)), strings.TrimSpace(string(p)))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Logf("track %s pt %d clock %d params ready %v", s.Video.Codec, s.Video.Payload, s.Video.ClockRate, s.Video.Params.Ready())
	dir := os.Getenv("ORBIT_CAM_OUT")
	if dir == "" {
		dir = t.TempDir()
	}
	f, err := os.Create(filepath.Join(dir, "live-"+s.Video.Codec+".mp4"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var w *media.Writer
	n, keys := 0, 0
	var first, last time.Duration
	go func() { time.Sleep(6 * time.Second); s.Close() }()
	err = s.Read(func(au media.AU) {
		if n == 0 {
			first = au.PTS
			if inf, err := media.ParseSPS(s.Video.Codec, s.Video.Params.SPS); err == nil {
				t.Logf("sps %dx%d %s", inf.Width, inf.Height, inf.Codec)
			} else {
				t.Errorf("sps: %v", err)
			}
		}
		if w == nil && au.Key {
			w, err = media.NewWriter(f, s.Video.Params)
			if err != nil {
				t.Errorf("writer: %v", err)
			}
		}
		if w != nil {
			w.Write(au)
		}
		n++
		if au.Key {
			keys++
		}
		last = au.PTS
	})
	if w != nil {
		w.Close()
	}
	t.Logf("read end: %v; %d pictures, %d key, %.1f s", err, n, keys, (last - first).Seconds())
	if n < 20 {
		t.Errorf("only %d pictures", n)
	}
}
