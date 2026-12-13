// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

var fakeTile = []byte("\x89PNG\r\n\x1a\nfake tile")

// mapTileRig: a server whose tile upstream is an httptest server (answering with h) and whose cache is a temp dir.
func mapTileRig(t *testing.T, h http.HandlerFunc) (*Server, string, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if ua := r.Header.Get("User-Agent"); !regexp.MustCompile(`^Orbit/[0-9][^ ]* \(\+https://github.com/pyANSH/Orbit\)$`).MatchString(ua) {
			t.Errorf("User-Agent %q", ua)
		}
		h(w, r)
	}))
	t.Cleanup(up.Close)
	dir := t.TempDir()
	oldUp, oldDir := mapTileUpstream, mapTileDir
	mapTileUpstream, mapTileDir = up.URL, func() string { return dir }
	t.Cleanup(func() { mapTileUpstream, mapTileDir = oldUp, oldDir })
	s := &Server{opt: Options{Version: "9.9.9", Now: time.Now}}
	t.Cleanup(func() { mapTilesOf.Delete(s) })
	return s, dir, &hits
}

func getTile(s *Server, z, x, y string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/api/map/tile", nil) // the mux fills the values; set here as given
	r.SetPathValue("z", z)
	r.SetPathValue("x", x)
	r.SetPathValue("y", y)
	w := httptest.NewRecorder()
	s.getMapTile(w, r)
	return w
}

func okPNG(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Write(fakeTile)
}

func TestMapTileRange(t *testing.T) {
	s, _, hits := mapTileRig(t, okPNG)
	for _, c := range [][3]string{{"20", "0", "0"}, {"-1", "0", "0"}, {"+1", "0", "0"}, {"1", "2", "0"}, {"1", "0", "2"}, {"0", "1", "0"},
		{"x", "0", "0"}, {"1", " 1", "0"}, {"19", "524288", "0"}, {"3", "0", "99999999999"}, {"", "0", "0"}} {
		if w := getTile(s, c[0], c[1], c[2]); w.Code != http.StatusBadRequest {
			t.Errorf("%v: %d, want 400", c, w.Code)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("fetched %d bad tiles", hits.Load())
	}
	for _, c := range [][3]string{{"0", "0", "0"}, {"19", "524287", "524287"}} {
		w := getTile(s, c[0], c[1], c[2])
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") != "private, max-age=86400" || w.Body.String() != string(fakeTile) {
			t.Errorf("%v: %d %v", c, w.Code, w.Header())
		}
	}
}

// A fresh cached tile is served without asking upstream; the first request saved it (0600).
func TestMapTileCacheHit(t *testing.T) {
	s, dir, hits := mapTileRig(t, okPNG)
	for range 3 {
		if w := getTile(s, "5", "10", "12"); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("upstream asked %d times, want 1", hits.Load())
	}
	fi, err := os.Stat(filepath.Join(dir, "5", "10", "12.png"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 && runtime.GOOS != "windows" {
		t.Errorf("cached tile mode %v", fi.Mode())
	}
}

// A tile older than 7 days is fetched again; when that fails the old one is served; with nothing cached it's 502.
func TestMapTileStaleOnError(t *testing.T) {
	var fail atomic.Bool
	s, dir, hits := mapTileRig(t, func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		okPNG(w, r)
	})
	p := filepath.Join(dir, "3", "1", "2.png")
	os.MkdirAll(filepath.Dir(p), 0o700)
	old := append([]byte(nil), fakeTile...)
	old = append(old, " old"...)
	os.WriteFile(p, old, 0o600)
	stale := time.Now().Add(-8 * 24 * time.Hour)
	os.Chtimes(p, stale, stale)
	fail.Store(true)
	if w := getTile(s, "3", "1", "2"); w.Code != 200 || w.Body.String() != string(old) {
		t.Fatalf("stale: %d %q", w.Code, w.Body)
	}
	if hits.Load() != 1 {
		t.Fatalf("stale tile not refreshed first (%d)", hits.Load())
	}
	if w := getTile(s, "3", "0", "0"); w.Code != http.StatusBadGateway {
		t.Fatalf("nothing cached: %d", w.Code)
	}
	fail.Store(false)
	if w := getTile(s, "3", "1", "2"); w.Code != 200 || w.Body.String() != string(fakeTile) {
		t.Fatalf("refreshed: %d %q", w.Code, w.Body)
	}
}

// Only a 200 image/png that starts like a PNG, at most 1 MB, is accepted (and never cached otherwise).
func TestMapTileRejectsNonPNG(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"html": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<script>alert(1)</script>"))
		},
		"lying type": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("<svg/>"))
		},
		"too big": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.Write(append(append([]byte(nil), fakeTile...), make([]byte, mapTileMaxBytes)...))
		},
		"not 200": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusNonAuthoritativeInfo)
			w.Write(fakeTile)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, dir, _ := mapTileRig(t, h)
			if w := getTile(s, "2", "1", "1"); w.Code != http.StatusBadGateway {
				t.Fatalf("%d", w.Code)
			}
			if _, err := os.Stat(filepath.Join(dir, "2", "1", "1.png")); err == nil {
				t.Fatal("cached a rejected tile")
			}
		})
	}
}

func TestMapTileDemo(t *testing.T) {
	s, _, hits := mapTileRig(t, okPNG)
	s.opt.Demo = true
	if w := getTile(s, "0", "0", "0"); w.Code != http.StatusNotFound || hits.Load() != 0 {
		t.Fatalf("demo: %d, %d fetches", w.Code, hits.Load())
	}
}

// Concurrent requests for one tile share a download.
func TestMapTileDedupe(t *testing.T) {
	release := make(chan struct{})
	s, _, hits := mapTileRig(t, func(w http.ResponseWriter, r *http.Request) {
		<-release
		okPNG(w, r)
	})
	done := make(chan int, 5)
	for range 5 {
		go func() { done <- getTile(s, "4", "3", "3").Code }()
	}
	time.Sleep(100 * time.Millisecond)
	close(release)
	for range 5 {
		if c := <-done; c != 200 {
			t.Errorf("code %d", c)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("%d downloads, want 1", hits.Load())
	}
}

func TestPruneTiles(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	for i := range 10 {
		p := filepath.Join(dir, "1", "0", string(rune('a'+i))+".png")
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, make([]byte, 100), 0o600)
		at := base.Add(time.Duration(i) * time.Minute)
		os.Chtimes(p, at, at)
	}
	pruneTiles(dir, 1000) // at the cap: nothing goes
	if n, _ := filepath.Glob(filepath.Join(dir, "1", "0", "*")); len(n) != 10 {
		t.Fatalf("%d left, want 10", len(n))
	}
	pruneTiles(dir, 500) // over: down to 450 bytes, oldest first
	left, _ := filepath.Glob(filepath.Join(dir, "1", "0", "*"))
	if len(left) != 4 || filepath.Base(left[0]) != "g.png" {
		t.Fatalf("left %v", left)
	}
}

// Through the router: this PC's dashboard only; a paired PC is refused before anything is fetched.
func TestMapTileLocalOnly(t *testing.T) {
	_, _, hits := mapTileRig(t, okPNG)
	e := newEnv(t, nil)
	if w := e.req("GET", "/api/map/tile/0/0/0", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("a paired PC got a tile: %d", w.Code)
	}
	if w := e.req("GET", "/api/map/tile/0/0/0", local, "session", ""); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("local: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/map/tile/1/2/0", local, "session", ""); w.Code != 400 {
		t.Fatalf("out of range: %d", w.Code)
	}
	if hits.Load() != 1 {
		t.Fatalf("%d fetches, want 1", hits.Load())
	}
}
