// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"orbit/internal/adb"
)

// A phone's screen from a real phone or emulator, measured: each second the pictures that arrived, the bitrate, the
// queueing delay and the capture → arrival delay. Skipped unless ORBIT_MIRROR_LIVE names the device's adb serial:
//
//	ORBIT_MIRROR_LIVE=<serial> ORBIT_MIRROR_ADB=<adb> [ORBIT_MIRROR_ADB_PORT=5037] [ORBIT_MIRROR_SECS=60]
//	[ORBIT_MIRROR_CLOCK_MS=<the phone's wall clock minus this PC's>] [ORBIT_MIRROR_FIXED=1] [ORBIT_MIRROR_CSV=<file>]
//	go test ./internal/server -run TestMirrorLive -v
//
// ORBIT_MIRROR_FIXED=1 measures without adaptation (the bitrate stays as asked, as before v4.9.2).
func TestMirrorLive(t *testing.T) {
	serial := os.Getenv("ORBIT_MIRROR_LIVE")
	if serial == "" {
		t.Skip("set ORBIT_MIRROR_LIVE to a device's adb serial")
	}
	secs, _ := strconv.Atoi(os.Getenv("ORBIT_MIRROR_SECS"))
	if secs <= 0 {
		secs = 60
	}
	clock, _ := strconv.ParseInt(os.Getenv("ORBIT_MIRROR_CLOCK_MS"), 10, 64)
	port, _ := strconv.Atoi(os.Getenv("ORBIT_MIRROR_ADB_PORT"))
	mirrorFixedRate = os.Getenv("ORBIT_MIRROR_FIXED") == "1"
	t.Cleanup(func() { mirrorFixedRate = false })
	c := adb.Client{Path: os.Getenv("ORBIT_MIRROR_ADB"), Exec: exec.CommandContext, Port: port}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(secs)*time.Second)
	defer cancel()
	m := &mirror{dev: "live", serial: serial, ctx: ctx, cancel: cancel, done: make(chan struct{}), events: make(chan injEvent, 32),
		inWhy: "starting", replies: make(chan string, 256)}
	var csv io.Writer = io.Discard
	if p := os.Getenv("ORBIT_MIRROR_CSV"); p != "" {
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		csv = f
	}
	fmt.Fprintln(csv, "t,fps,kbps,rate,queue_ms,e2e_ms,phone_out,phone_lag_ms,phone_block_ms,phone_drop,phone_made_kbps,phone_kbps,phone_h,stall")
	w := &liveSink{t: t, csv: csv, clock: clock, t0: time.Now(), h: http.Header{}}
	run := &mirrorRun{m: m, c: c, w: w, rc: http.NewResponseController(w), kbps: 6000, maxSide: 1600, fps: 60, why: "starting", link: linkKind(serial)}
	m.wg.Add(1)
	go m.runInjector(c)
	run.run(ctx)
	m.cancel()
	m.setInput(nil, "the mirror ended")
	m.wg.Wait()
	t.Logf("%d frames, %d configs", w.frames, w.configs)
	if w.frames == 0 {
		t.Error("no pictures")
	}
}

// liveSink reads the stream's records as the viewer would and logs the info records.
type liveSink struct {
	t               *testing.T
	csv             io.Writer
	clock           int64
	t0              time.Time
	h               http.Header
	buf             []byte
	frames, configs int
}

func (s *liveSink) Header() http.Header { return s.h }
func (s *liveSink) WriteHeader(int)     {}
func (s *liveSink) Flush()              {}

func (s *liveSink) Write(b []byte) (int, error) {
	s.buf = append(s.buf, b...)
	for len(s.buf) >= 8 {
		n := int(binary.BigEndian.Uint32(s.buf[4:8]))
		if len(s.buf) < 8+n {
			break
		}
		typ, body := s.buf[2], s.buf[8:8+n]
		switch typ {
		case recFrame:
			s.frames++
		case recConfig:
			s.configs++
			s.t.Logf("config %s", body)
		case recInfo:
			var v map[string]any
			json.Unmarshal(body, &v)
			if _, ok := v["fps"]; ok {
				ph, _ := v["phone"].(map[string]any)
				e2e := ""
				if x, ok := v["e2e"].(float64); ok {
					e2e = strconv.FormatInt(int64(x)+s.clock, 10)
				}
				fmt.Fprintf(s.csv, "%.1f,%v,%v,%v,%v,%s,%v,%v,%v,%v,%v,%v,%v,\n", time.Since(s.t0).Seconds(), v["fps"], v["kbps"], v["rate"], v["queue"], e2e,
					ph["out"], ph["lag"], ph["block"], ph["drop"], ph["made"], ph["kbps"], ph["h"])
			} else {
				if _, ok := v["stall"]; ok {
					fmt.Fprintf(s.csv, "%.1f,,,,,,,,,,,,,%v\n", time.Since(s.t0).Seconds(), v["stall"])
				}
				s.t.Logf("%.1fs info %s", time.Since(s.t0).Seconds(), body)
			}
		}
		s.buf = s.buf[8+n:]
	}
	return len(b), nil
}
