// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHomeLiveCamera adds a real camera through the API (ORBIT_CAM_HOST = its ONVIF host:port, ORBIT_CAM_USER_FILE,
// ORBIT_CAM_PASS_FILE: files holding the user name and password) and watches its live view for a few seconds as a
// paired phone would. Skipped without them. The password is only ever in the request body.
func TestHomeLiveCamera(t *testing.T) {
	host := os.Getenv("ORBIT_CAM_HOST")
	if host == "" {
		t.Skip("no ORBIT_CAM_HOST")
	}
	u, _ := os.ReadFile(os.Getenv("ORBIT_CAM_USER_FILE"))
	p, _ := os.ReadFile(os.Getenv("ORBIT_CAM_PASS_FILE"))
	user, pass := strings.TrimSpace(string(u)), strings.TrimSpace(string(p))
	e := newHomeTestSrv(t)
	homeFeatureOn(t, e)
	body, _ := json.Marshal(map[string]string{"host": host, "user": user, "password": pass, "name": "Test camera"})
	w := e.req("POST", "/api/home/cameras", local, testKey, string(body))
	if w.Code != 200 {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), pass) || strings.Contains(w.Body.String(), "rtsp://") {
		t.Fatal("the answer holds the password or a stream address")
	}
	var v homeView
	json.Unmarshal(w.Body.Bytes(), &v)
	if len(v.Cameras) != 1 {
		t.Fatalf("cameras %+v", v.Cameras)
	}
	c := v.Cameras[0]
	t.Logf("added %s: live %s %dx%d, main %s %dx%d, ptz %v", c.Model, c.Live.Codec, c.Live.Width, c.Live.Height, c.Main.Codec,
		c.Main.Width, c.Main.Height, c.PTZ)

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:47800/api/home/cameras/"+c.ID+"/live", nil)
	r.RemoteAddr = tsPeer
	r.Header.Set("Authorization", "Bearer "+testKey)
	rw := httptest.NewRecorder()
	e.srv.Handler().ServeHTTP(rw, r)
	if rw.Code != http.StatusOK || rw.Header().Get("Content-Type") != "application/x-orbit-video" {
		t.Fatalf("live: %d %s", rw.Code, rw.Body)
	}
	b := rw.Body.Bytes()
	var configs, frames, keys int
	var cfg map[string]any
	for len(b) >= 8 {
		if b[0] != 'O' || b[1] != 'V' {
			t.Fatalf("bad record header % x", b[:8])
		}
		typ, flags, n := b[2], b[3], int(binary.BigEndian.Uint32(b[4:8]))
		if len(b) < 8+n {
			break
		}
		payload := b[8 : 8+n]
		switch typ {
		case 1:
			configs++
			json.Unmarshal(payload, &cfg)
		case 2:
			frames++
			if flags&1 != 0 {
				keys++
				if frames == 1 && !strings.Contains(string(payload[4:min(len(payload), 64)]), "\x00\x00\x00\x01") {
					t.Error("a key frame without Annex B start codes")
				}
			}
			if configs == 0 {
				t.Fatal("a frame before the config")
			}
		}
		b = b[8+n:]
	}
	t.Logf("config %v; %d frames, %d key", cfg, frames, keys)
	if configs == 0 || frames < 20 || keys == 0 {
		t.Errorf("configs %d frames %d keys %d", configs, frames, keys)
	}
	if strings.Contains(rw.Body.String(), pass) {
		t.Error("the stream holds the password")
	}
}
