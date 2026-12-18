// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"orbit/internal/config"
	"orbit/internal/model"
)

// Copied files follow the mouse: the PC the mouse leaves uploads them, the other one puts its copies on its
// clipboard. Only a PC this one shares a mouse with may, and the same copy goes once.
func TestShareFilesFollowTheMouse(t *testing.T) {
	e := newLinkEnv(t)
	tok := e.pair(t, "pc2", "pc", soundPCIP)
	if _, err := e.cfg.Update(func(c *config.Config) error { c.ShareMouse.Clipboard = true; return nil }); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // pc2 calling this PC
		calls.Add(1)
		r.RemoteAddr = soundPCIP + ":50000"
		r.Host = "100.64.0.1:47800"
		r.Header.Set("Authorization", "Bearer "+tok)
		e.srv.Handler().ServeHTTP(w, r)
	}))
	defer front.Close()
	host, port, _ := net.SplitHostPort(front.Listener.Addr().String())
	pn, _ := strconv.Atoi(port)
	dev := model.Device{ID: "pc2", Name: "Desk", Host: host, Port: pn, Online: true}
	e.srv.opt.Client = front.Client()

	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("alpha"), 0o600)
	os.MkdirAll(filepath.Join(src, "folder", "sub"), 0o700)
	beta := bytes.Repeat([]byte("beta!"), 40000) // 200 KB: more than a request carries by default (maxBody)
	os.WriteFile(filepath.Join(src, "folder", "sub", "b.bin"), beta, 0o600)
	copied := []string{filepath.Join(src, "a.txt"), filepath.Join(src, "folder")}
	stage := t.TempDir()
	var put []string
	seq := uint32(7)
	oldSeq, oldFiles, oldSet, oldDir := clipSeq, clipFiles, setClipFiles, clipDir
	clipSeq = func() uint32 { return seq }
	clipFiles = func() ([]string, error) { return copied, nil }
	setClipFiles = func(p []string) error { put = p; seq++; return nil }
	clipDir = func() string { return stage }
	t.Cleanup(func() { clipSeq, clipFiles, setClipFiles, clipDir = oldSeq, oldFiles, oldSet, oldDir })

	// No shared mouse between the two: nothing is taken.
	_, _, _, err := e.srv.shareFilesSend(context.Background(), dev, copied, shareFilesAuto, maxClipFile, false)
	if err == nil || put != nil {
		t.Fatalf("files went without a shared mouse: %v, %v", err, put)
	}

	st := e.srv.smState()
	st.mu.Lock()
	st.ins["pc2"] = &shareInSession{}
	st.mu.Unlock()
	if !e.srv.shareFilesOut(dev) {
		t.Fatal("the clipboard holds files, but shareFilesOut says it doesn't")
	}
	if len(put) != 2 || filepath.Base(put[0]) != "a.txt" || filepath.Base(put[1]) != "folder" {
		t.Fatalf("on the clipboard: %q", put)
	}
	if b, _ := os.ReadFile(put[0]); string(b) != "alpha" {
		t.Errorf("a.txt arrived as %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(put[1], "sub", "b.bin")); !bytes.Equal(b, beta) {
		t.Errorf("folder/sub/b.bin arrived as %d bytes, not %d", len(b), len(beta))
	}

	// The clipboard is now what arrived: it doesn't go back. A copy that already went doesn't go twice.
	n := calls.Load()
	if !e.srv.shareFilesOut(dev) || calls.Load() != n {
		t.Fatalf("files that came from there went back (%d more calls)", calls.Load()-n)
	}
	seq = 20 // a new copy
	put = nil
	if !e.srv.shareFilesOut(dev) || len(put) != 2 {
		t.Fatalf("a new copy didn't go: %q", put)
	}
	seq = 20 // the person copied the same things again after the put changed the counter: still "theirs" check
	n = calls.Load()
	e.srv.clipState().mu.Lock()
	e.srv.clipState().own = 0
	e.srv.clipState().mu.Unlock()
	if !e.srv.shareFilesOut(dev) || calls.Load() != n {
		t.Fatalf("the same copy went twice (%d more calls)", calls.Load()-n)
	}

	// More than a crossing carries stays here.
	var big errShareBig
	if _, _, _, err := e.srv.shareFilesSend(context.Background(), dev, copied, 6, maxClipFile, false); !errors.As(err, &big) || big.total != 5+int64(len(beta)) || big.n != 2 {
		t.Fatalf("over the limit: %v", err)
	}

	// Nothing copied, or the switch off: the text goes as before.
	clipFiles = func() ([]string, error) { return nil, nil }
	if e.srv.shareFilesOut(dev) {
		t.Fatal("no files copied, but shareFilesOut took the crossing")
	}
	clipFiles = func() ([]string, error) { return copied, nil }
	if _, err := e.cfg.Update(func(c *config.Config) error { c.ShareMouse.Clipboard = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if e.srv.shareFilesOut(dev) {
		t.Fatal("files went with the clipboard switch off")
	}
	seq = 30
	if _, _, _, err := e.srv.shareFilesSend(context.Background(), dev, copied, shareFilesAuto, maxClipFile, false); err == nil {
		t.Fatal("this PC took files with its clipboard switch off")
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{12: "12 bytes", 2048: "2 KB", 5 << 20: "5.0 MB", 3 << 29: "1.5 GB"} {
		if got := humanSize(n); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
}
