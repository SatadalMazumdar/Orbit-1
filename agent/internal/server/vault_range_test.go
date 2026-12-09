// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"orbit/internal/auth"
)

// GET /api/vault/file answers Range requests (docs/NOTES.md): sound and video in Notes play as a stream on the phone
// and in the browser, seeking without fetching the whole file.
func TestVaultFileRange(t *testing.T) {
	e := vaultEnv(t, nil)
	body := make([]byte, 1000)
	for i := range body {
		body[i] = byte(i * 7)
	}
	if w := e.req("PUT", "/api/vault/file?path=Meetings/m/audio-me.wav", local, testKey, string(body)); w.Code != 200 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	get := func(remote, tok, rng string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://127.0.0.1:47800/api/vault/file?path=Meetings/m/audio-me.wav", nil)
		r.RemoteAddr = remote
		switch {
		case remote == local && tok != "":
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: e.session()})
		case tok != "":
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		w := httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, r)
		return w
	}

	// the whole file, as before
	w := get(local, testKey, "")
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), body) || w.Header().Get("Accept-Ranges") != "bytes" ||
		w.Header().Get("Content-Type") != "audio/wav" || w.Header().Get("Content-Length") != "1000" {
		t.Fatalf("whole: %d %q %q %q (%d bytes)", w.Code, w.Header().Get("Accept-Ranges"), w.Header().Get("Content-Type"), w.Header().Get("Content-Length"), w.Body.Len())
	}
	for _, c := range []struct {
		rng, cr    string
		start, end int
	}{
		{"bytes=0-99", "bytes 0-99/1000", 0, 100},           // the first bytes
		{"bytes=500-599", "bytes 500-599/1000", 500, 600},   // the middle
		{"bytes=-100", "bytes 900-999/1000", 900, 1000},     // the last 100 (suffix)
		{"bytes=990-", "bytes 990-999/1000", 990, 1000},     // from there to the end
		{"bytes=950-5000", "bytes 950-999/1000", 950, 1000}, // past the end: up to the end
	} {
		w := get(local, testKey, c.rng)
		if w.Code != http.StatusPartialContent || w.Header().Get("Content-Range") != c.cr || !bytes.Equal(w.Body.Bytes(), body[c.start:c.end]) {
			t.Fatalf("%s: %d %q (%d bytes)", c.rng, w.Code, w.Header().Get("Content-Range"), w.Body.Len())
		}
	}
	for _, rng := range []string{"bytes=1000-", "bytes=2000-3000"} { // nothing there
		if w := get(local, testKey, rng); w.Code != http.StatusRequestedRangeNotSatisfiable || w.Header().Get("Content-Range") != "bytes */1000" {
			t.Fatalf("%s: %d %q", rng, w.Code, w.Header().Get("Content-Range"))
		}
	}
	if w := get(local, testKey, "bytes=abc"); w.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("malformed range: %d", w.Code)
	}

	// who may read is unchanged: no sign-in, a phone without Files, a phone with it
	if w := get(local, "", "bytes=0-9"); w.Code != http.StatusUnauthorized || w.Body.Len() > 200 || bytes.Contains(w.Body.Bytes(), body[:10]) {
		t.Fatalf("no sign-in: %d", w.Code)
	}
	tok := e.pair(t, "phone1", "phone", "100.64.1.9")
	if w := get("100.64.1.9:5000", tok, "bytes=0-9"); w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), body[:10]) {
		t.Fatalf("phone: %d", w.Code)
	}
	e.setPerm("phone1", auth.PermFiles, auth.Deny)
	if w := get("100.64.1.9:5000", tok, "bytes=0-9"); w.Code != http.StatusForbidden {
		t.Fatalf("phone without files: %d", w.Code)
	}
	if w := get("100.64.1.9:5000", "tok-wrong-0123456789abcdefghijklmnopqrstuv", "bytes=0-9"); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: %d", w.Code)
	}
}

// Sound, video and PDF have the same type on every PC (Notes plays them in place); script-capable types never.
func TestVaultFileTypes(t *testing.T) {
	for p, want := range map[string]string{
		"a.wav": "audio/wav", "a.MP3": "audio/mpeg", "a.m4a": "audio/mp4", "a.aac": "audio/aac", "a.ogg": "audio/ogg",
		"a.opus": "audio/ogg", "a.flac": "audio/flac", "a.mp4": "video/mp4", "a.webm": "video/webm",
		"a.mkv": "video/x-matroska", "a.mov": "video/quicktime", "a.pdf": "application/pdf", "a.log": "text/plain",
		"a.html": "application/octet-stream", "a.svg": "application/octet-stream", "a.xml": "application/octet-stream",
		"a.unknownext": "application/octet-stream",
	} {
		if got := fileType(p); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
		if got := fileType(p); got != "application/octet-stream" && got != "text/plain" && !inlineType(got) {
			t.Errorf("%s: %q isn't shown in place", p, got)
		}
	}
}
