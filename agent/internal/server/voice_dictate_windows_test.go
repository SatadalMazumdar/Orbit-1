// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package server

import (
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/config"
	"orbit/internal/platform"
)

// TestDictateWAV runs a whole dictation with the real models (ORBIT_VOICE_DIR, an installed voice folder;
// ORBIT_DICTATE_MODEL picks the speech model, "" the light one) on a "microphone" that plays ORBIT_VOICE_WAV (16 kHz
// mono PCM16) as fast as it's taken, held from the first sample to the last: what would be typed goes to a fake
// typer and is logged with how long the reading after the release took. Nothing is typed for real, no microphone is
// opened.
func TestDictateWAV(t *testing.T) {
	dir, wav := os.Getenv("ORBIT_VOICE_DIR"), os.Getenv("ORBIT_VOICE_WAV")
	if dir == "" || wav == "" {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_VOICE_WAV not set")
	}
	oldDir, oldCap, oldOS := voiceDir, audioCapture, goos
	oldWatch, oldTyper, oldMods := dictWatch, dictTyper, dictMods
	t.Cleanup(func() {
		voiceDir, audioCapture, goos = oldDir, oldCap, oldOS
		dictWatch, dictTyper, dictMods = oldWatch, oldTyper, oldMods
	})
	voiceDir = func() string { return dir }
	goos = "windows"
	voiceRuntime(t)
	b, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	pcm := append(b[44:], make([]byte, 32000)...) // and a second of quiet
	fed := make(chan struct{})
	audioCapture = func(id string, on func([]byte)) (audio.Stream, error) {
		st := &fakeMic{done: make(chan struct{})}
		go func() {
			defer close(fed)
			for i := 0; i < len(pcm); i += 320 {
				on(slices.Clone(pcm[i:min(i+320, len(pcm))]))
			}
		}()
		return st, nil
	}
	var mu sync.Mutex
	var typed []string
	var at time.Time
	dictWatch = func(map[string]string, func(string, platform.DictEvent)) (func(), map[string]error) {
		return func() {}, nil
	}
	dictTyper = func(text string) error {
		mu.Lock()
		defer mu.Unlock()
		if typed == nil {
			at = time.Now()
		}
		typed = append(typed, text)
		return nil
	}
	dictMods = func() bool { return false }
	e := newEnv(t, nil)
	e.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Mic: "mic1", Model: os.Getenv("ORBIT_DICTATE_MODEL"),
			Dictation: config.VoiceDictation{On: true, Hold: "ctrl+win"}}
		return nil
	})
	v := e.srv.voice()
	start := time.Now()
	v.dictKey(dictHold, platform.DictDown)
	<-fed
	time.Sleep(time.Second) // past the shortest press
	released := time.Now()
	v.dictKey(dictHold, platform.DictUp)
	for deadline := time.Now().Add(2 * time.Minute); ; time.Sleep(10 * time.Millisecond) {
		v.dict.mu.Lock()
		run := v.dict.run
		v.dict.mu.Unlock()
		if run == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the dictation didn't end")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	text := strings.Join(typed, "")
	t.Logf("%.1f s of audio; typed %d s after the press, %d ms after the release: %q", float64(len(pcm)/2)/16000,
		int(at.Sub(start).Seconds()), at.Sub(released).Milliseconds(), text)
	if strings.TrimSpace(text) == "" || !strings.HasSuffix(text, " ") {
		t.Fatalf("typed %q", text)
	}
}
