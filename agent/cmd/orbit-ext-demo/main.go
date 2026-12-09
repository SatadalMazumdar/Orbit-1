// SPDX-License-Identifier: GPL-3.0-or-later

// Command orbit-ext-demo is the sample Orbit extension (docs/EXTENSIONS.md): it connects to the Orbit on this PC
// (you allow it in Orbit), keeps its token, opens the event stream, adds two commands to the quick launcher, posts a
// notification and runs a pretend build as an island card with a progress bar and a Stop button, and logs every
// event. It is not part of Orbit's release build (agent/build.sh builds ./cmd/orbit only).
//
//	go run ./cmd/orbit-ext-demo [-url http://127.0.0.1:17800] [-token <file>]
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

var manifest = map[string]any{
	"id":          "dev.orbit-demo",
	"name":        "Orbit demo",
	"version":     "2.0.0",
	"description": "The sample from docs/EXTENSIONS.md: a build with a progress bar on the island, two commands and a notification.",
	"author":      "Orbit",
	"icon":        "sparkles",
	"permissions": []string{"notify", "island", "commands", "devices"},
}

var (
	base, tokFile string
	token         string
	client        = &http.Client{Timeout: 15 * time.Second}
)

func main() {
	flag.StringVar(&base, "url", defaultURL(), "Orbit's address")
	flag.StringVar(&tokFile, "token", defaultTokenFile(), "where the token is kept")
	flag.Parse()
	base = strings.TrimRight(base, "/")
	log.SetFlags(log.Ltime)

	if b, err := os.ReadFile(tokFile); err == nil {
		token = strings.TrimSpace(string(b))
	}
	if token == "" || !tokenWorks() {
		var err error
		if token, err = connect(); err != nil {
			log.Fatalf("connect: %v", err)
		}
		os.MkdirAll(filepath.Dir(tokFile), 0o700)
		if err := os.WriteFile(tokFile, []byte(token+"\n"), 0o600); err != nil {
			log.Printf("can't save the token: %v", err)
		}
		log.Printf("connected; token saved in %s", tokFile)
	}
	for {
		if err := stream(); err != nil {
			log.Printf("event stream: %v — reconnecting in 3 s", err)
		}
		time.Sleep(3 * time.Second)
	}
}

// defaultURL reads <ConfigDir>/endpoint.json, which Orbit writes while it runs, else the default port.
func defaultURL() string {
	var dir string
	switch runtime.GOOS {
	case "windows":
		dir = filepath.Join(os.Getenv("APPDATA"), "Orbit")
	case "darwin":
		h, _ := os.UserHomeDir()
		dir = filepath.Join(h, "Library", "Application Support", "Orbit")
	default:
		h, _ := os.UserHomeDir()
		dir = filepath.Join(h, ".config", "orbit")
	}
	var ep struct{ URL string }
	if b, err := os.ReadFile(filepath.Join(dir, "endpoint.json")); err == nil && json.Unmarshal(b, &ep) == nil && ep.URL != "" {
		return ep.URL
	}
	return "http://127.0.0.1:17800"
}

func defaultTokenFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "orbit-ext-demo", "token")
}

// call sends a JSON request with the token; out (may be nil) gets the answer.
func call(method, path string, in, out any) (int, error) {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, body)
	if err != nil {
		return 0, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		var e struct{ Error string }
		json.Unmarshal(b, &e)
		return resp.StatusCode, fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, e.Error)
	}
	if out != nil {
		json.Unmarshal(b, out)
	}
	return resp.StatusCode, nil
}

func try(method, path string, body any) {
	if _, err := call(method, path, body, nil); err != nil {
		log.Printf("%v", err)
	}
}

func tokenWorks() bool {
	code, err := call("GET", "/api/x/v1/me", nil, nil)
	if err != nil && code != 401 {
		log.Printf("checking the saved token: %v", err)
	}
	return err == nil
}

// connect posts the manifest and polls until the person allows (or denies) it in Orbit; it returns the token.
func connect() (string, error) {
	b, _ := json.Marshal(manifest)
	req, _ := http.NewRequest("POST", base+"/api/x/v1/connect", bytes.NewReader(b))
	req.Header.Set("X-Orbit-Extension", "1")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	var c struct {
		Request, Poll, Error string
		ExpiresIn            int
	}
	json.NewDecoder(resp.Body).Decode(&c)
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		return "", fmt.Errorf("%d %s", resp.StatusCode, c.Error)
	}
	log.Printf("allow it in Orbit: the island and Settings → Extensions show the request (%d s)", c.ExpiresIn)
	for {
		time.Sleep(time.Second)
		req, _ := http.NewRequest("GET", base+"/api/x/v1/connect/"+c.Request, nil)
		req.Header.Set("Authorization", "Bearer "+c.Poll)
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		var p struct{ Token string }
		json.NewDecoder(resp.Body).Decode(&p)
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusAccepted:
		case http.StatusOK:
			return p.Token, nil
		case http.StatusForbidden:
			return "", errors.New("the request was denied")
		default:
			return "", fmt.Errorf("the request expired (%d)", resp.StatusCode)
		}
	}
}

// stream reads /events: on hello (or enabled again) it sets up, and answers every action.
func stream() error {
	req, _ := http.NewRequest("GET", base+"/api/x/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{}).Do(req) // no timeout: the stream stays open
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		os.Remove(tokFile)
		log.Fatal("the token isn't valid any more (removed or replaced in Orbit) — run again to connect")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	sc := bufio.NewScanner(resp.Body)
	var typ string
	for sc.Scan() {
		line := sc.Text()
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			typ = v
			continue
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		log.Printf("event %s %s", typ, data)
		var ev struct {
			Enabled                       bool
			Source, Card, Button, Command string
		}
		json.Unmarshal([]byte(data), &ev)
		switch typ {
		case "hello", "enabled", "permissions":
			if typ != "enabled" || ev.Enabled {
				go setup()
			}
		case "action":
			act(ev.Source, ev.Card, ev.Button, ev.Command)
		case "removed":
			os.Remove(tokFile)
			log.Fatal("removed from Orbit")
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return errors.New("closed")
}

func setup() {
	try("PUT", "/api/x/v1/commands", []map[string]any{
		{"id": "build", "title": "Run a demo build", "hint": "a progress bar on the island", "icon": "play", "keywords": []string{"build", "test"}},
		{"id": "ping", "title": "Ping the demo", "hint": "posts a notification", "icon": "bell", "keywords": []string{"hello"}},
	})
	try("POST", "/api/x/v1/notify", map[string]any{"id": "hello", "title": "Orbit demo connected",
		"body": "Try “Run a demo build” in the quick launcher."})
	build.start()
}

// builder is a pretend build: 20 steps, one a second, shown as one island card updated in place.
type builder struct {
	mu   sync.Mutex
	stop chan struct{}
}

var build builder

func (b *builder) start() {
	b.mu.Lock()
	if b.stop != nil {
		close(b.stop)
	}
	stop := make(chan struct{})
	b.stop = stop
	b.mu.Unlock()
	go func() {
		for i := 0; i <= 20; i++ {
			if !b.card(stop, map[string]any{"title": "Building", "text": fmt.Sprintf("step %d of 20", i), "icon": "play",
				"progress": float64(i) / 20, "ttl": 120, "buttons": []map[string]any{{"id": "stop", "label": "Stop"}}}) {
				return
			}
			select {
			case <-stop:
				return
			case <-time.After(time.Second):
			}
		}
		b.card(stop, map[string]any{"title": "Build done", "text": "20 of 20", "accent": "live", "progress": 1, "ttl": 30,
			"buttons": []map[string]any{{"id": "again", "label": "Again", "primary": true}}})
	}()
}

// card puts the build card unless this run was stopped meanwhile (false then); the lock keeps a late update from
// landing after "Build stopped".
func (b *builder) card(stop chan struct{}, body map[string]any) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-stop:
		return false
	default:
	}
	try("PUT", "/api/x/v1/island/build", body)
	return true
}

// cancel stops the run and shows that it stopped.
func (b *builder) cancel() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stop != nil {
		close(b.stop)
		b.stop = nil
	}
	try("PUT", "/api/x/v1/island/build", map[string]any{"title": "Build stopped", "accent": "warn", "ttl": 15})
}

func act(source, card, button, command string) {
	switch {
	case source == "island" && card == "build" && button == "stop":
		build.cancel()
	case source == "island" && card == "build" && button == "again", source == "command" && command == "build":
		build.start()
	case source == "command" && command == "ping":
		try("POST", "/api/x/v1/notify", map[string]any{"id": "ping", "title": "Pong", "body": "The demo heard you."})
	}
}
