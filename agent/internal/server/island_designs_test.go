// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"orbit/internal/config"
	"orbit/internal/platform"
)

// The designs list (GET /api/island/designs) serves every design with the current one; "Try it" (POST
// /api/island/try) puts one sample card on the island, and refuses while the island is off.
func TestIslandDesignsAPI(t *testing.T) {
	f := newFeat(t, nil)
	for _, rt := range []struct{ method, path string }{{"GET", "/api/island/designs"}, {"POST", "/api/island/try"}} {
		if _, pat := f.srv.mux.Handler(httptest.NewRequest(rt.method, "http://127.0.0.1:47800"+rt.path, nil)); pat != rt.method+" "+rt.path {
			t.Fatalf("%s %s not routed (%q)", rt.method, rt.path, pat)
		}
	}
	f.cfg.Update(func(c *config.Config) error {
		c.Island.Design, c.Island.Layout = "ember", platform.IslandDesignLayout("ember")
		return nil
	})
	w := as(localPeer, f.srv.getIslandDesigns, "GET", "/api/island/designs", "", nil)
	var got struct {
		Designs          []platform.IslandDesign
		Default, Current string
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("designs: %d %s", w.Code, w.Body)
	}
	if len(got.Designs) != 20 || got.Current != "ember" || got.Default != platform.DefaultIslandDesign || got.Designs[0].ID != "minimal" {
		t.Fatalf("designs: %d, current %q, default %q", len(got.Designs), got.Current, got.Default)
	}

	var mu sync.Mutex
	var cur []platform.IslandCard
	old := islandCardsSet
	islandCardsSet = func(c []platform.IslandCard) { mu.Lock(); cur = c; mu.Unlock() }
	t.Cleanup(func() { f.srv.HideCard(islandTryCard); islandCardsSet = old })
	cards := func() []platform.IslandCard { mu.Lock(); defer mu.Unlock(); return cur }

	islandRunning.Store(true)
	t.Cleanup(func() { islandRunning.Store(false) })
	f.cfg.Update(func(c *config.Config) error { c.Island.Media = false; return nil })
	if w := as(localPeer, f.srv.postIslandTry, "POST", "/api/island/try", "", nil); w.Code != http.StatusConflict || len(cards()) != 0 {
		t.Fatalf("try with the island off: %d, cards %v", w.Code, cards())
	}
	f.cfg.Update(func(c *config.Config) error { c.Island.Media = true; return nil })
	if w := as(localPeer, f.srv.postIslandTry, "POST", "/api/island/try", "", nil); w.Code != http.StatusOK {
		t.Fatalf("try: %d %s", w.Code, w.Body)
	}
	if c := cards(); len(c) != 1 || c[0].ID != islandTryCard || c[0].Title != "Ember design" || c[0].Until.IsZero() {
		t.Fatalf("try card %+v", c)
	}
	f.srv.cardClicked(islandTryCard, "ok")
	if len(cards()) != 0 {
		t.Fatal("“Looks good” left the sample card up")
	}
}
