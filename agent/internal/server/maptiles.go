// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// The dashboard's Map (docs/PROTOCOL.md 12, Map): OpenStreetMap tiles through this agent, so the dashboard's CSP stays
// img-src 'self' and the page never talks to another host. Local dashboard only. A tile is fetched only while the
// Map is open (the page asks for what it shows), kept 7 days on disk and served from there; OSM's tile usage policy
// asks for a real User-Agent, few parallel downloads and caching, which is what this does
// (https://operations.osmfoundation.org/policies/tiles/). docs/TRANSPARENCY.md says what leaves the PC.

// mapTileUpstream / mapTileDir: tests replace them.
var (
	mapTileUpstream = "https://tile.openstreetmap.org"
	mapTileDir      = func() string { return filepath.Join(platform.DataDir(), "map-tiles") }
)

const (
	mapMaxZoom      = 19
	mapTileMaxBytes = 1 << 20            // OSM tiles are 5–50 KB; anything bigger isn't one
	mapTileFresh    = 7 * 24 * time.Hour // served from disk without asking upstream
	mapCacheMax     = 200 << 20          // bytes on disk; over it the oldest tiles go
	mapPruneEvery   = 10 * time.Minute   // the size check walks the folder: not per request
	mapFetchers     = 4                  // upstream downloads at once (OSM: keep it low)
	mapFetchTimeout = 10 * time.Second
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

type mapTiles struct {
	sem       chan struct{}
	client    *http.Client
	mu        sync.Mutex
	inflight  map[string]*tileCall // one download per tile; the others wait for it
	lastPrune time.Time
	pruning   bool
}

type tileCall struct {
	done chan struct{}
	data []byte
	err  error
}

var mapTilesOf sync.Map // *Server → *mapTiles

func (s *Server) tiles() *mapTiles {
	v, _ := mapTilesOf.LoadOrStore(s, &mapTiles{sem: make(chan struct{}, mapFetchers), client: &http.Client{Timeout: mapFetchTimeout},
		inflight: map[string]*tileCall{}})
	return v.(*mapTiles)
}

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/map/tile/{z}/{x}/{y}", s.localOnly(s.getMapTile))
	})
}

// tileCoord parses one path number: plain decimal digits only (no sign, no spaces), at most max.
func tileCoord(v string, max uint64) (uint64, bool) {
	if v == "" || len(v) > 7 || strings.TrimLeft(v, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseUint(v, 10, 32)
	return n, err == nil && n <= max
}

// getMapTile: GET /api/map/tile/{z}/{x}/{y} → the 256 px PNG, from the cache when it is younger than 7 days, else
// from tile.openstreetmap.org (a stale cached tile when that fails). 400 out of range, 404 in demo mode, 502 when
// there is neither.
func (s *Server) getMapTile(w http.ResponseWriter, r *http.Request) {
	if s.opt.Demo { // demo mode never touches the network
		writeErr(w, http.StatusNotFound, "no map in demo mode")
		return
	}
	z, okz := tileCoord(r.PathValue("z"), mapMaxZoom)
	if !okz {
		writeErr(w, http.StatusBadRequest, "bad tile")
		return
	}
	n := uint64(1)<<z - 1
	x, okx := tileCoord(r.PathValue("x"), n)
	y, oky := tileCoord(r.PathValue("y"), n)
	if !okx || !oky {
		writeErr(w, http.StatusBadRequest, "bad tile")
		return
	}
	key := fmt.Sprintf("%d/%d/%d", z, x, y)
	path := filepath.Join(mapTileDir(), strconv.FormatUint(z, 10), strconv.FormatUint(x, 10), strconv.FormatUint(y, 10)+".png")
	t := s.tiles()
	cached, at := readTile(path)
	if cached != nil && s.now().Sub(at) < mapTileFresh {
		writeTile(w, cached)
		return
	}
	data, err := t.fetch(s, key)
	if err == nil {
		if werr := config.WriteAtomic(path, data); werr == nil {
			t.maybePrune(s.now())
		}
		writeTile(w, data)
		return
	}
	if cached != nil { // offline or OSM refusing: the old tile beats a hole in the map
		writeTile(w, cached)
		return
	}
	writeErr(w, http.StatusBadGateway, "map tile unavailable")
}

// readTile: a cached tile and when it was saved; nil when there is none (or it isn't a PNG any more).
func readTile(path string) ([]byte, time.Time) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > mapTileMaxBytes {
		return nil, time.Time{}
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, pngMagic) {
		return nil, time.Time{}
	}
	return b, fi.ModTime()
}

func writeTile(w http.ResponseWriter, b []byte) {
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=86400")
	w.Write(b)
}

// fetch downloads one tile, at most mapFetchers at once; a second request for a tile already on its way waits for
// that download instead of starting another. The download isn't tied to one request: the page cancelling an
// image (panned away) must not fail the others waiting for it, and the tile is worth caching anyway.
func (t *mapTiles) fetch(s *Server, key string) ([]byte, error) {
	t.mu.Lock()
	if c, ok := t.inflight[key]; ok {
		t.mu.Unlock()
		<-c.done
		return c.data, c.err
	}
	c := &tileCall{done: make(chan struct{})}
	t.inflight[key] = c
	t.mu.Unlock()

	t.sem <- struct{}{}
	c.data, c.err = t.download(s, key)
	<-t.sem

	t.mu.Lock()
	delete(t.inflight, key)
	t.mu.Unlock()
	close(c.done)
	return c.data, c.err
}

func (t *mapTiles) download(s *Server, key string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mapFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mapTileUpstream+"/"+key+".png", nil)
	if err != nil {
		return nil, err
	}
	v := s.opt.Version
	if v == "" {
		v = "dev"
	}
	req.Header.Set("User-Agent", "Orbit/"+v+" (+https://github.com/pyANSH/Orbit)")
	res, err := t.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tile server: %s", res.Status)
	}
	if mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")); mt != "image/png" {
		return nil, errors.New("tile server: not a PNG")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, mapTileMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > mapTileMaxBytes || !bytes.HasPrefix(b, pngMagic) {
		return nil, errors.New("tile server: not a tile")
	}
	return b, nil
}

// maybePrune starts a size check of the cache when the last one is 10 minutes old (and none is running).
func (t *mapTiles) maybePrune(now time.Time) {
	t.mu.Lock()
	if t.pruning || now.Sub(t.lastPrune) < mapPruneEvery {
		t.mu.Unlock()
		return
	}
	t.pruning, t.lastPrune = true, now
	t.mu.Unlock()
	go func() {
		pruneTiles(mapTileDir(), mapCacheMax)
		t.mu.Lock()
		t.pruning = false
		t.mu.Unlock()
	}()
}

// pruneTiles deletes the oldest files of dir until it holds at most 90% of max bytes, when it holds more than max
// (the margin: not pruning again after every few new tiles).
func pruneTiles(dir string, max int64) {
	type tile struct {
		path string
		size int64
		at   time.Time
	}
	var all []tile
	var total int64
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			all = append(all, tile{p, fi.Size(), fi.ModTime()})
			total += fi.Size()
		}
		return nil
	})
	if total <= max {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].at.Before(all[j].at) })
	for _, f := range all {
		if total <= max/10*9 {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
}
