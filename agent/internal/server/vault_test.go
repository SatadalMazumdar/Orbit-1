// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/auth"
	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/registry"
	"orbit/internal/vault"
)

func vaultEnv(t *testing.T, mod func(*Options)) *env {
	t.Helper()
	dir := t.TempDir()
	return newEnv(t, func(o *Options, _ *registry.Options) {
		o.VaultDir = dir
		if mod != nil {
			mod(o)
		}
	})
}

func TestVaultDashboard(t *testing.T) {
	e := vaultEnv(t, nil)
	w := e.req("GET", "/api/vault/tree", local, testKey, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Welcome.md"`) || !strings.Contains(w.Body.String(), `"Databases/Tasks/_database.json"`) {
		t.Fatalf("seeded tree: %d %s", w.Code, w.Body)
	}
	w = e.req("PUT", "/api/vault/note?path="+url.QueryEscape("Inbox/Idea.md"), local, testKey, `{"content":"# Idea\nlink [[Welcome]] #idea","ifHash":"new"}`)
	if w.Code != 200 {
		t.Fatalf("write: %d %s", w.Code, w.Body)
	}
	var n struct {
		Hash  string
		Tags  []string
		Links []struct{ Target, Path string }
	}
	json.Unmarshal(w.Body.Bytes(), &n)
	if len(n.Tags) != 1 || n.Links[0].Path != "Welcome.md" {
		t.Fatalf("note %s", w.Body)
	}
	if w := e.req("PUT", "/api/vault/note?path=Inbox/Idea.md", local, testKey, `{"content":"x","ifHash":"stale"}`); w.Code != 409 {
		t.Fatalf("stale write: %d", w.Code)
	}
	if w := e.req("PUT", "/api/vault/note?path=../escape.md", local, testKey, `{"content":"x"}`); w.Code != 400 {
		t.Fatalf("escape: %d", w.Code)
	}
	if w := e.req("GET", "/api/vault/search?q=idea", local, testKey, ""); !strings.Contains(w.Body.String(), `"Inbox/Idea.md"`) {
		t.Fatalf("search: %s", w.Body)
	}
	if w := e.req("POST", "/api/vault/rows", local, testKey, `{"db":"Databases/Tasks","title":"Ship it","props":{"status":"doing","priority":"2"}}`); w.Code != 200 {
		t.Fatalf("row: %d %s", w.Code, w.Body)
	}
	w = e.req("POST", "/api/vault/query", local, testKey, `{"path":"Databases/Tasks","where":[{"field":"priority","op":"gte","value":2}]}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"Ship it"`) || !strings.Contains(w.Body.String(), `"db":{`) {
		t.Fatalf("query: %d %s", w.Code, w.Body)
	}
	// files: upload gets a free name; HTML is never shown inline
	up := func(name, body string) string {
		r := httptest.NewRequest("POST", "http://127.0.0.1:47800/api/vault/upload", strings.NewReader(body))
		r.RemoteAddr = local
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: e.session()})
		r.Header.Set(nameHeader, url.PathEscape(name))
		w := httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("upload %s: %d %s", name, w.Code, w.Body)
		}
		var en struct{ Path string }
		json.Unmarshal(w.Body.Bytes(), &en)
		return en.Path
	}
	if p := up("photo.png", "png"); p != "Files/photo.png" {
		t.Fatal(p)
	}
	if p := up("photo.png", "png2"); p != "Files/photo 2.png" {
		t.Fatal(p)
	}
	up("page.html", "<script>alert(1)</script>")
	w = e.req("GET", "/api/vault/file?path=Files/page.html", local, testKey, "")
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("html served as %q %q", w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition"))
	}
	w = e.req("GET", "/api/vault/file?path=Files/photo.png", local, testKey, "")
	if w.Body.String() != "png" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("png: %s %q", w.Body, w.Header().Get("Content-Disposition"))
	}
	if w := e.req("DELETE", "/api/vault/entry?path=Files/photo.png", local, testKey, ""); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
	// settings are the dashboard's only
	if w := e.req("GET", "/api/vault/settings", local, testKey, ""); !strings.Contains(w.Body.String(), `"sync":true`) {
		t.Fatalf("settings: %s", w.Body)
	}
	if w := e.req("GET", "/api/vault/settings", tsPeer, testKey, ""); w.Code != 403 {
		t.Fatalf("settings from a peer: %d", w.Code)
	}
}

func TestVaultDevicePermission(t *testing.T) {
	e := vaultEnv(t, nil)
	tok := e.pair(t, "phone1", "phone", "100.64.1.9")
	if w := e.req("GET", "/api/vault/tree", "100.64.1.9:5000", tok, ""); w.Code != 200 {
		t.Fatalf("phone with files: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/vault", "100.64.1.9:5000", tok, ""); strings.Contains(w.Body.String(), `"root"`) {
		t.Fatalf("the folder path is the dashboard's: %s", w.Body)
	}
	e.setPerm("phone1", auth.PermFiles, auth.Ask)
	if w := e.req("GET", "/api/vault/tree", "100.64.1.9:5000", tok, ""); w.Code != 403 {
		t.Fatalf("ask isn't prompted: %d", w.Code)
	}
	e.setPerm("phone1", auth.PermFiles, auth.Allow)
	if w := e.req("GET", "/api/vault/sync/manifest", "100.64.1.9:5000", tok, ""); w.Code != 403 {
		t.Fatalf("phones don't sync: %d", w.Code)
	}
	if w := e.req("GET", "/api/vault/sync/manifest", tsPeer, testKey, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"vault":"`) {
		t.Fatalf("PC manifest: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/vault/tree", "100.64.1.9:5000", "wrong", ""); w.Code != 401 {
		t.Fatalf("no token: %d", w.Code)
	}
}

func TestVaultAgentRoutes(t *testing.T) {
	e := vaultEnv(t, nil)
	if w := e.xreq("GET", "/api/x/v1/vault/search?q=welcome", "", ""); w.Code != 401 {
		t.Fatalf("without a token: %d", w.Code)
	}
	tok := connectAgent(t, e)
	if w := e.xreq("GET", "/api/x/v1/vault/search?q=welcome", tok, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "Welcome.md") {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("POST", "/api/x/v1/vault/append?path=Inbox/Log.md", tok, `{"text":"hi"}`); w.Code != 200 || !strings.Contains(w.Body.String(), "hi") {
		t.Fatalf("write: %d %s", w.Code, w.Body)
	}
	if w := e.xreq("PUT", "/api/x/v1/vault/settings", tok, `{"sync":false}`); w.Code == 200 {
		t.Fatal("agents can't change settings")
	}
}

// handlerTransport delivers requests to another PC's handler, as if from tailnet address from.
type handlerTransport struct {
	peer *env
	from string
}

func (h handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host, r2.Host = "http", "127.0.0.1:47800", "127.0.0.1:47800"
	r2.RequestURI = r2.URL.RequestURI()
	r2.RemoteAddr = h.from
	w := httptest.NewRecorder()
	h.peer.srv.Handler().ServeHTTP(w, r2)
	return w.Result(), nil
}

func TestVaultSyncBetweenPCs(t *testing.T) {
	const ipA, ipB = "100.64.1.7", "100.64.1.8"
	b := vaultEnv(t, nil)
	var a *env
	a = vaultEnv(t, func(o *Options) { o.Client = &http.Client{Transport: handlerTransport{peer: b, from: ipA + ":5000"}} })
	tokAtB := b.pair(t, "pcA", "pc", ipA) // what A presents to B
	a.pairAgent(t, "pcB", ipB, 47800, tokAtB)
	devB := model.Device{ID: "pcB", Name: "Laptop", Host: ipB, Port: 47800, Agent: true, Online: true}
	va, _ := a.srv.vaultOpen()
	vb, _ := b.srv.vaultOpen()
	vb.Write("From B.md", "hello from b", "")
	// newest wins by the millisecond: on a fast machine A's seed and this write can share one, and the tie then goes
	// by hash (either way)
	time.Sleep(5 * time.Millisecond)
	vb.Write("Welcome.md", "b's welcome", "")
	if !a.srv.vaultPull(context.Background(), va, devB) {
		t.Fatalf("nothing pulled: %+v", a.srv.vaultSyncStatus())
	}
	if n, err := va.Read("From B.md"); err != nil || n.Content != "hello from b" {
		t.Fatalf("pulled: %+v %v", n, err)
	}
	// both PCs seeded their own Welcome.md: a conflict, newest wins, the loser is kept
	found := false
	for _, en := range va.List() {
		if strings.Contains(en.Path, "(conflict") {
			found = true
		}
	}
	if n, _ := va.Read("Welcome.md"); n.Content != "b's welcome" || !found {
		t.Fatalf("welcome %q conflict copy %v", n.Content, found)
	}
	st := a.srv.vaultSyncStatus()["peers"].([]vaultPeer)
	if len(st) != 1 || st[0].LastErr != "" || st[0].LastSync.IsZero() {
		t.Fatalf("status %+v", st)
	}
	// unchanged: 304, nothing to do
	if a.srv.vaultPull(context.Background(), va, devB) {
		t.Fatal("pulled again")
	}
	// a deletion on B reaches A
	vb.Delete("From B.md")
	a.srv.vaultPull(context.Background(), va, devB)
	if _, err := va.Read("From B.md"); err == nil {
		t.Fatal("not deleted")
	}
	// sync off on B: refused, explained
	b.cfg.Update(func(c *config.Config) error { c.Vault.SyncOff = true; return nil })
	vb.Write("x.md", "x", "")
	a.srv.vaultPull(context.Background(), va, devB)
	if st := a.srv.vaultSyncStatus()["peers"].([]vaultPeer); !strings.Contains(st[0].LastErr, "off") {
		t.Fatalf("sync off: %+v", st)
	}
}

// Notes sync only with PCs whose "files" permission on this PC is allow: a PC set to deny or ask can't have its
// manifest applied to this vault.
func TestVaultSyncNeedsLocalFilesPermission(t *testing.T) {
	e, _ := sceneEnv(t, nil) // lap1: a paired PC that is online
	if got := e.srv.vaultPeers(); len(got) != 1 || got[0].ID != "lap1" {
		t.Fatalf("peers with files allowed: %+v", got)
	}
	for _, d := range []auth.Decision{auth.Deny, auth.Ask} {
		e.setPerm("lap1", auth.PermFiles, d)
		if got := e.srv.vaultPeers(); len(got) != 0 {
			t.Errorf("files=%s: still syncing with %+v", d, got)
		}
	}
}

func TestVaultBulkImport(t *testing.T) {
	e := vaultEnv(t, nil)
	send := func(target, name string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://127.0.0.1:47800"+target, bytes.NewReader(body))
		r.RemoteAddr = local
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: e.session()})
		if name != "" {
			r.Header.Set(nameHeader, url.PathEscape(name))
		}
		w := httptest.NewRecorder()
		e.srv.Handler().ServeHTTP(w, r)
		return w
	}
	if w := send("/api/vault/upload?folder=Trips", "Japan/day 1.md", []byte("# Day 1")); w.Code != 200 || !strings.Contains(w.Body.String(), `"Trips/Japan/day 1.md"`) {
		t.Fatalf("relative upload: %d %s", w.Code, w.Body)
	}
	if w := send("/api/vault/upload", "../../etc/passwd", []byte("x")); w.Code != 400 {
		t.Fatalf("escape: %d %s", w.Code, w.Body)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("Vault/Ideas.md")
	f.Write([]byte("ideas"))
	big, _ := zw.CreateHeader(&zip.FileHeader{Name: "Vault/big.bin", Method: zip.Store})
	big.Write(bytes.Repeat([]byte("x"), 200<<10)) // over the 64 KB API limit: imports lift it
	zw.Close()
	w := send("/api/vault/import?folder=Old", "", buf.Bytes())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"imported":2`) {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/vault/note?path=Old/Ideas.md", local, testKey, ""); w.Code != 200 {
		t.Fatalf("imported note: %d", w.Code)
	}
	// the agents' mount has the same body limits
	tok := connectAgent(t, e)
	if w := e.xreq("PUT", "/api/x/v1/vault/file?path=Files/big.bin", tok, strings.Repeat("y", 300<<10)); w.Code != 200 {
		t.Fatalf("agent upload over 64 KB: %d %s", w.Code, w.Body)
	}
}

func TestVaultRelocateToDrive(t *testing.T) {
	e := vaultEnv(t, nil)
	drive := t.TempDir() // "My Drive"
	old := googleDrives
	googleDrives = func() []string { return []string{drive} }
	t.Cleanup(func() { googleDrives = old })
	if w := e.req("GET", "/api/vault/settings", local, testKey, ""); !strings.Contains(w.Body.String(), `"inDrive":false`) {
		t.Fatalf("settings: %s", w.Body)
	}
	v, _ := e.srv.vaultOpen()
	v.Write("Mine.md", "my note", "")
	// the laptop put its vault there already: same Welcome text (identical), one different note
	other, _ := vault.Open(filepath.Join(drive, driveVaultName))
	other.Write("Mine.md", "laptop's version", "")
	w := e.req("POST", "/api/vault/relocate", local, testKey, `{"drive":true}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"conflicts":1`) {
		t.Fatalf("relocate: %d %s", w.Code, w.Body)
	}
	v2, _ := e.srv.vaultOpen()
	if v2.Root() != filepath.Join(drive, driveVaultName) || v2.ID() != other.ID() {
		t.Fatalf("now at %s", v2.Root())
	}
	if n, _ := v2.Read("Mine.md"); n.Content != "laptop's version" {
		t.Fatalf("overwrote: %q", n.Content)
	}
	if hits := v2.Search(`"my note"`, vault.SearchOpts{}); len(hits) != 1 || !strings.Contains(hits[0].Path, "(conflict") {
		t.Fatalf("this PC's copy: %+v", hits)
	}
	if w := e.req("GET", "/api/vault/settings", local, testKey, ""); !strings.Contains(w.Body.String(), `"inDrive":true`) {
		t.Fatalf("settings after: %s", w.Body)
	}
	if _, err := os.Stat(filepath.Join(v.Root(), "Mine.md")); err != nil {
		t.Fatal("the old folder was touched")
	}
}

// A timed pause shuts paired devices out of Notes, as every other route; the dashboard keeps working.
func TestVaultPausedRefusesPeers(t *testing.T) {
	e := vaultEnv(t, nil)
	tok := e.pair(t, "phone1", "phone", "100.64.1.9")
	until := e.srv.opt.Now().Add(time.Hour)
	e.cfg.Update(func(c *config.Config) error { c.Privacy.PausedUntil = &until; return nil })
	if w := e.req("GET", "/api/vault/tree", "100.64.1.9:5000", tok, ""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("paired phone while paused: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/vault/note?path=Inbox/x.md", "100.64.1.9:5000", tok, `{"content":"x","ifHash":"new"}`); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("write while paused: %d", w.Code)
	}
	if w := e.req("GET", "/api/vault/tree", local, testKey, ""); w.Code != 200 {
		t.Fatalf("dashboard while paused: %d", w.Code)
	}
	e.cfg.Update(func(c *config.Config) error { c.Privacy.PausedUntil = nil; return nil })
	if w := e.req("GET", "/api/vault/tree", "100.64.1.9:5000", tok, ""); w.Code != 200 {
		t.Fatalf("after the pause: %d", w.Code)
	}
}

// The mass guard counts a peer's deletes over vaultMassWindow, not one pull; rewrites (ordinary edits) never count,
// however many, and a pulled rewrite keeps the old version in .trash; a peer's desktop.ini is never taken. A refused
// pull goes through once the user deletes the same files here too, or once the earlier deletes are out of the window.
func TestVaultSyncMassGuard(t *testing.T) {
	const ipA, ipB = "100.64.1.7", "100.64.1.8"
	var mu sync.Mutex
	clock := time.Now()
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	b := vaultEnv(t, nil)
	a := vaultEnv(t, func(o *Options) {
		o.Client = &http.Client{Transport: handlerTransport{peer: b, from: ipA + ":5000"}}
		o.Now = now
	})
	tokAtB := b.pair(t, "pcA", "pc", ipA)
	a.pairAgent(t, "pcB", ipB, 47800, tokAtB)
	devB := model.Device{ID: "pcB", Name: "Laptop", Host: ipB, Port: 47800, Agent: true, Online: true}
	va, _ := a.srv.vaultOpen()
	vb, _ := b.srv.vaultOpen()
	for i := range 40 {
		vb.Write(fmt.Sprintf("n%02d.md", i), "original", "")
	}
	vb.PutFile("Files/desktop.ini", strings.NewReader("[.ShellClassInfo]"), false)
	a.srv.vaultPull(context.Background(), va, devB)
	if _, err := va.Read("n00.md"); err != nil {
		t.Fatal("first pull: ", err)
	}
	if _, err := va.FileInfo("Files/desktop.ini"); err == nil {
		t.Fatal("desktop.ini from a peer taken")
	}
	lastErr := func() string { return a.srv.vaultSyncStatus()["peers"].([]vaultPeer)[0].LastErr }
	// B edits 30 files, then 10 more: every edit is pulled, old versions kept
	for i := range 30 {
		vb.Write(fmt.Sprintf("n%02d.md", i), "edited", "")
	}
	a.srv.vaultPull(context.Background(), va, devB)
	for i := 30; i < 40; i++ {
		vb.Write(fmt.Sprintf("n%02d.md", i), "edited", "")
	}
	a.srv.vaultPull(context.Background(), va, devB)
	if n, _ := va.Read("n39.md"); n.Content != "edited" || lastErr() != "" {
		t.Fatalf("edits not pulled: %q %q", n.Content, lastErr())
	}
	if _, err := os.Stat(filepath.Join(va.Root(), vault.TrashDir)); err != nil {
		t.Fatal("no old version kept: ", err)
	}
	// B deletes 15: under the limit, applied
	for i := range 15 {
		vb.Delete(fmt.Sprintf("n%02d.md", i))
	}
	a.srv.vaultPull(context.Background(), va, devB)
	if _, err := va.Read("n00.md"); err == nil || lastErr() != "" {
		t.Fatalf("delete not pulled: %v %q", err, lastErr())
	}
	// 10 more within the window: 25, over 20 and over half of what is left here: refused
	for i := 15; i < 25; i++ {
		vb.Delete(fmt.Sprintf("n%02d.md", i))
	}
	a.srv.vaultPull(context.Background(), va, devB)
	if _, err := va.Read("n20.md"); err != nil || !strings.Contains(lastErr(), "would delete 25 of") ||
		!strings.Contains(lastErr(), "delete them here too") {
		t.Fatalf("second batch: %v %q", err, lastErr())
	}
	// once the first deletes are out of the window, the same pull goes through
	mu.Lock()
	clock = clock.Add(vaultMassWindow + time.Second)
	mu.Unlock()
	a.srv.vaultPull(context.Background(), va, devB)
	if _, err := va.Read("n20.md"); err == nil || lastErr() != "" {
		t.Fatalf("after the window: %v %q", err, lastErr())
	}
	// B deletes everything left in one go: refused, however long one waits; deleting the same files here gets past it
	left := []string{}
	for i := 25; i < 40; i++ {
		left = append(left, fmt.Sprintf("n%02d.md", i))
	}
	for i := range 30 {
		vb.Write(fmt.Sprintf("x%02d.md", i), "new", "")
		left = append(left, fmt.Sprintf("x%02d.md", i))
	}
	a.srv.vaultPull(context.Background(), va, devB)
	for _, p := range left {
		vb.Delete(p)
	}
	for range 2 {
		mu.Lock()
		clock = clock.Add(vaultMassWindow + time.Second)
		mu.Unlock()
		a.srv.vaultPull(context.Background(), va, devB)
		if _, err := va.Read("x00.md"); err != nil || !strings.Contains(lastErr(), "would delete 45 of") {
			t.Fatalf("mass delete: %v %q", err, lastErr())
		}
	}
	for _, p := range left {
		va.Delete(p)
	}
	a.srv.vaultPull(context.Background(), va, devB)
	if lastErr() != "" {
		t.Fatalf("after deleting them here too: %q", lastErr())
	}
}

// Files a paired device writes into the vault: a name that runs code gets the mark of the web, desktop.ini is
// refused, a replaced file is kept in .trash. The dashboard (the user) writes as before.
func TestVaultPeerWrites(t *testing.T) {
	e := vaultEnv(t, nil)
	var marked []string
	stubDisk(t, 1<<40, &marked)
	tok := e.pair(t, "phone1", "phone", "100.64.1.9")
	const ph = "100.64.1.9:5000"
	if w := e.req("PUT", "/api/vault/file?path=Files/Invoice.pdf.exe", ph, tok, "MZ"); w.Code != 200 {
		t.Fatalf("exe: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/vault/file?path=Files/a.lnk", ph, tok, "L"); w.Code != 200 {
		t.Fatalf("lnk: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/vault/file?path=Files/photo.png", ph, tok, "png"); w.Code != 200 {
		t.Fatalf("png: %d", w.Code)
	}
	if w := e.req("PUT", "/api/vault/file?path=Files/Desktop.ini", ph, tok, "[x]"); w.Code != 403 {
		t.Fatalf("desktop.ini: %d", w.Code)
	}
	if w := e.req("PUT", "/api/vault/file?path=autorun.inf", ph, tok, "[x]"); w.Code != 403 {
		t.Fatalf("autorun.inf: %d", w.Code)
	}
	if w := e.req("POST", "/api/vault/move", ph, tok, `{"from":"Files/photo.png","to":"Files/photo.scr"}`); w.Code != 200 {
		t.Fatalf("move: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/vault/file?path=Files/mine.exe", local, testKey, "MZ"); w.Code != 200 {
		t.Fatalf("dashboard: %d", w.Code)
	}
	if got := strings.Join(marked, ","); got != "Invoice.pdf.exe,a.lnk,photo.scr" {
		t.Fatalf("marked %s", got)
	}
	// overwrites: the phone's keeps the old version, the dashboard's doesn't
	v, _ := e.srv.vaultOpen()
	trash := filepath.Join(v.Root(), vault.TrashDir)
	if w := e.req("PUT", "/api/vault/note?path=Welcome.md", local, testKey, `{"content":"typed"}`); w.Code != 200 {
		t.Fatalf("dashboard write: %d", w.Code)
	}
	if _, err := os.Stat(trash); err == nil {
		t.Fatal("the dashboard's edit went to the trash")
	}
	if w := e.req("PUT", "/api/vault/note?path=Welcome.md", ph, tok, `{"content":"wiped"}`); w.Code != 200 {
		t.Fatalf("phone write: %d", w.Code)
	}
	found := false
	filepath.Walk(trash, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && filepath.Base(p) == "Welcome.md" {
			b, _ := os.ReadFile(p)
			found = string(b) == "typed"
		}
		return nil
	})
	if !found {
		t.Fatal("the version the phone replaced isn't in .trash")
	}
}

// The vault folder can't be where programs start from or keep settings; a folder chosen before keeps working.
func TestVaultDirCheck(t *testing.T) {
	for _, c := range []struct {
		dir, goos string
		ok        bool
	}{
		{"/home/u/Notes", "linux", true},
		{"/home/u/Documents/Orbit Vault", "windows", true},
		{"/home/u/Orbit Vault", "windows", true},
		{"/data/notes", "linux", true},
		{"/home/u/Library/Mobile Documents/com~apple~CloudDocs/Notes", "darwin", true},
		{"/home/u/Library/CloudStorage/GoogleDrive-x/My Drive", "darwin", true},
		{"/home/u", "linux", false},
		{"/home", "linux", false},
		{"/", "linux", false},
		{"/home/u/.config", "linux", false},
		{"/home/u/.local/share/x", "linux", false},
		{"/home/u/.ssh", "linux", false},
		{"/home/u/AppData/Roaming", "windows", false},
		{"/home/u/appdata/Local/x", "windows", false},
		{"/home/u/AppData/Roaming/Microsoft/Windows/Start Menu/Programs/Startup", "windows", false},
		{"/ProgramData/Microsoft/Windows/Start Menu/Programs/StartUp", "windows", false},
		{"/home/u/Library", "darwin", false},
		{"/home/u/Library/LaunchAgents", "darwin", false},
		{"/home/u/Library/CloudStorage", "darwin", false},
		{"/home/u/Documents", "windows", false},
		{"/home/u/Desktop", "darwin", false},
		{"/home/u/xdg-config/app", "linux", false}, // os.UserConfigDir elsewhere
	} {
		err := vaultDirCheck(c.dir, "/home/u", c.goos, []string{"/home/u/xdg-config"})
		if (err == nil) != c.ok {
			t.Errorf("%s (%s): %v", c.dir, c.goos, err)
		}
	}
}

func TestVaultSettingsWarnsAboutOldFolder(t *testing.T) {
	e := vaultEnv(t, nil)
	if w := e.req("GET", "/api/vault/settings", local, testKey, ""); strings.Contains(w.Body.String(), "dirWarning") {
		t.Fatalf("warning for a good folder: %s", w.Body)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	bad := filepath.Join(home, ".notes")
	e.cfg.Update(func(c *config.Config) error { c.Vault.Dir = bad; return nil }) // as 5.1.0 may have saved it
	e.srv.opt.VaultDir = ""
	w := e.req("GET", "/api/vault/settings", local, testKey, "")
	if !strings.Contains(w.Body.String(), `"dirWarning":"Move your notes`) {
		t.Fatalf("no warning: %s", w.Body)
	}
	if w := e.req("GET", "/api/vault/tree", local, testKey, ""); w.Code != 200 {
		t.Fatalf("the old folder stopped working: %d", w.Code)
	}
	if w := e.req("PUT", "/api/vault/settings", local, testKey, `{"dir":`+strconv.Quote(filepath.Join(home, ".ssh"))+`}`); w.Code != 400 {
		t.Fatalf("new bad folder accepted: %d", w.Code)
	}
}

// A peer's write or delete refused because the notes trash is full says so in plain words (507).
func TestVaultTrashFullAnswer(t *testing.T) {
	w := httptest.NewRecorder()
	vaultErr(w, fmt.Errorf("delete: %w", vault.ErrTrashFull))
	if w.Code != http.StatusInsufficientStorage || !strings.Contains(w.Body.String(), "The notes trash is full") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
