// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAppOnTop(t *testing.T) {
	type call struct{ pop, on bool }
	var got []call
	native := true
	old := keepOnTop
	keepOnTop = func(pop, on bool) bool { got = append(got, call{pop, on}); return native }
	t.Cleanup(func() { keepOnTop = old })
	f := newFeat(t, nil)
	for _, body := range []string{`{"on":true}`, `{"on":false}`, `{"on":true,"pop":true}`, `{}`} {
		if w := as(localPeer, f.srv.appOnTop, "POST", "/api/app/ontop", body, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"native":true`) {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if want := []call{{false, true}, {false, false}, {true, true}, {false, false}}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("calls %+v", got)
	}
	native = false // no window, or Linux: the page hides the button
	if w := as(localPeer, f.srv.appOnTop, "POST", "/api/app/ontop", `{"on":true}`, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"native":false`) {
		t.Fatalf("not native: %d %s", w.Code, w.Body)
	}
	if w := as(localPeer, f.srv.appOnTop, "POST", "/api/app/ontop", `{"on":"yes"}`, nil); w.Code != 400 {
		t.Fatalf("bad body: %d", w.Code)
	}
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/app/ontop", nil)
	if _, pat := f.srv.mux.Handler(r); pat != "POST /api/app/ontop" {
		t.Fatalf("route %q", pat)
	}
	// only the page on this PC moves its windows
	n := len(got)
	r = httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47800/api/app/ontop", strings.NewReader(`{"on":true}`))
	r.RemoteAddr = "100.64.1.2:50000"
	w := httptest.NewRecorder()
	f.srv.mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || len(got) != n {
		t.Fatalf("remote: %d, %d calls", w.Code, len(got)-n)
	}
}
