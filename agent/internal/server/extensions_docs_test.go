// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The Python and Node samples in docs/EXTENSIONS.md, run as written (only the address changed) against a test
// server: each connects, is allowed, puts its card with a progress bar and prints the Stop click. A language whose
// interpreter isn't installed is skipped.
func TestExtensionDocSamples(t *testing.T) {
	if testing.Short() {
		t.Skip("runs python3 and node")
	}
	doc, err := os.ReadFile("../../../docs/EXTENSIONS.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []struct{ fence, bin, file string }{
		{"python", "python3", "hello.py"},
		{"js", "node", "hello.mjs"},
	} {
		t.Run(lang.bin, func(t *testing.T) {
			bin, err := exec.LookPath(lang.bin)
			if err != nil {
				t.Skip(lang.bin + " not installed")
			}
			m := regexp.MustCompile("(?s)```" + lang.fence + "\n(.*?)```").FindSubmatch(doc)
			if m == nil {
				t.Fatal("no " + lang.fence + " sample in the doc")
			}
			e := newEnv(t, nil)
			cards := liveCards(t)
			ts := httptest.NewServer(e.srv.Handler())
			t.Cleanup(ts.Close) // after the sample is stopped: its event stream holds a connection
			src := strings.Replace(string(m[1]), "http://127.0.0.1:17800", ts.URL, 1)
			file := filepath.Join(t.TempDir(), lang.file)
			if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{file}
			if lang.bin == "python3" {
				args = []string{"-I", "-u", file}
			}
			var out lockedBuf
			cmd := exec.Command(bin, args...)
			cmd.Dir, cmd.Stdout, cmd.Stderr = t.TempDir(), &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
			wait := func(what string, cond func() bool) {
				t.Helper()
				for end := time.Now().Add(15 * time.Second); !cond(); time.Sleep(50 * time.Millisecond) {
					if time.Now().After(end) {
						t.Fatalf("%s: never\n%s", what, out.String())
					}
				}
			}

			wait("the connect request", func() bool { return len(e.srv.xtList().Pending) == 1 })
			if w := e.req("POST", "/api/extensions/pending/"+e.srv.xtList().Pending[0].Request, local, testKey, `{"allow":true}`); w.Code != 200 {
				t.Fatalf("allow: %d %s", w.Code, w.Body)
			}
			wait("the card with progress", func() bool {
				for _, c := range cards() {
					if c.ID == "x:dev.hello:build" && c.Title == "Hello: Building" && c.Progress == 0.3 && len(c.Buttons) == 1 {
						return true
					}
				}
				return false
			})
			wait("connected", func() bool {
				l := e.srv.xtList()
				return len(l.Extensions) == 1 && l.Extensions[0].State == "connected"
			})
			e.srv.cardClicked("x:dev.hello:build", "stop")
			wait("the Stop click", func() bool {
				return strings.Contains(out.String(), "clicked") && strings.Contains(out.String(), "stop")
			})
		})
	}
}
