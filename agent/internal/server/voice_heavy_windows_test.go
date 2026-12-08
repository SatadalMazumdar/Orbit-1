// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package server

import (
	"bytes"
	"cmp"
	"context"
	"net/http"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// TestVoiceHeavyWAV runs the real listener with the real models (ORBIT_VOICE_DIR, a voice folder) on a "microphone"
// that plays ORBIT_VOICE_WAV (16 kHz mono PCM16) at real speed, with the speech model ORBIT_VOICE_MODEL (an id of the
// catalogue; light when unset) and asking Claude on (a fake Claude Code that answers "Answer to: <question>"). It logs
// every reading of the chosen model with how long it took, what was heard, what ran and when (seconds since the audio
// began), so the same WAV can be timed with each model. ORBIT_HEAVY_INSTALL=1 first downloads the chosen model into
// that folder if it isn't there.
func TestVoiceHeavyWAV(t *testing.T) {
	dir, wav := os.Getenv("ORBIT_VOICE_DIR"), os.Getenv("ORBIT_VOICE_WAV")
	if dir == "" || wav == "" {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_VOICE_WAV not set")
	}
	model := cmp.Or(os.Getenv("ORBIT_VOICE_MODEL"), config.SpeechLight)
	m, ok := voice.ModelByID(model)
	if !ok {
		t.Fatal("no model ", model)
	}
	heavy := !m.Light()
	if os.Getenv("ORBIT_HEAVY_INSTALL") == "1" && heavy && !m.Installed(dir) {
		t0 := time.Now()
		if err := voice.InstallModel(context.Background(), dir, model, &http.Client{Timeout: time.Hour}, nil); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s installed in %s", m.Name, time.Since(t0).Round(time.Second))
	}
	oldDir, oldCap, oldOS, oldStart, oldCDir, oldLoad := voiceDir, audioCapture, goos, claudeStart, claudeDir, heavyLoad
	oldCards, oldMini := islandCardsSet, islandMiniSet
	islandCardsSet = func([]platform.IslandCard) {} // nothing on the screen
	islandMiniSet = func(*platform.IslandMini) {}
	voiceDir = func() string { return dir }
	goos = "windows"
	cdir := t.TempDir()
	claudeDir = func() string { return cdir }
	t.Cleanup(func() {
		voiceDir, audioCapture, goos, claudeStart, claudeDir, heavyLoad = oldDir, oldCap, oldOS, oldStart, oldCDir, oldLoad
		islandCardsSet, islandMiniSet = oldCards, oldMini
	})
	voiceRuntime(t)
	start := time.Now()
	heavyLoad = func(id string) (heavyReader, error) {
		e, err := oldLoad(id)
		if err != nil {
			return nil, err
		}
		return &timedHeavy{heavyReader: e, start: &start, t: t}, nil
	}
	claudeStart = func(o claudecode.Options) (claudeConv, error) {
		return &fakeClaude{say: func(q string) ([]claudecode.Line, claudecode.ResultInfo, error) {
			t.Logf("%6.2fs asked Claude: %q", time.Since(start).Seconds(), q)
			return answers("Answer to: " + q)(q)
		}}, nil
	}
	b, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(b, []byte("data"))
	if i < 0 {
		t.Fatal("not a WAV")
	}
	pcm := append(b[i+8:], make([]byte, 64000)...)
	e := newEnv(t, nil)
	e.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Enabled: true, Mic: "mic1", MicName: "Desk mic", Model: model,
			Claude: config.VoiceClaude{Enabled: true, Dir: t.TempDir(), Speak: new(bool)}} // answers aren't read aloud
		return nil
	})
	v := e.srv.voice()
	defer v.claudeShutdown()
	eng, err := v.acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer v.release()
	if heavy {
		t0 := time.Now()
		h, why := v.heavyAcquire(model)
		if h == nil {
			t.Fatal(why)
		}
		defer v.heavyRelease()
		t.Logf("%s loaded in %d ms", m.Name, time.Since(t0).Milliseconds())
	}
	start = time.Now()
	fed := make(chan struct{})
	audioCapture = func(id string, on func([]byte)) (audio.Stream, error) {
		st := &fakeMic{done: make(chan struct{})}
		go func() {
			defer close(fed)
			for i := 0; i < len(pcm); i += 320 { // 10 ms packets at real speed
				select {
				case <-st.done:
					return
				default:
				}
				on(slices.Clone(pcm[i:min(i+320, len(pcm))]))
				if d := time.Until(start.Add(time.Duration(i/320+1) * 10 * time.Millisecond)); d > 0 {
					time.Sleep(d)
				}
			}
		}()
		return st, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { // what ran, when
		n := 0
		for ctx.Err() == nil {
			if got := e.exec.got(); len(got) > n {
				for _, c := range got[n:] {
					t.Logf("%6.2fs ran %s", time.Since(start).Seconds(), c)
				}
				n = len(got)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
	go func() {
		<-fed
		for i := 0; i < 600 && v.claudeBusy(); i++ { // the last answer
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(time.Second)
		cancel()
	}()
	v.listenOnce(ctx, eng)
	for _, h := range slices.Backward(v.status().Recent) {
		t.Logf("%6.2fs heard %q: %s (%s)", h.At.Sub(start).Seconds(), h.Heard, h.Result, h.Intent)
	}
	if len(v.status().Recent) == 0 {
		t.Fatal("nothing was heard")
	}
}

// timedHeavy logs each reading of the chosen model and how long it took.
type timedHeavy struct {
	heavyReader
	start *time.Time // the audio began
	t     *testing.T
	mu    sync.Mutex
}

func (h *timedHeavy) Transcribe(samples []float32) (string, error) {
	t0 := time.Now()
	text, err := h.heavyReader.Transcribe(samples)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.t.Logf("%6.2fs the chosen model read %.2f s in %d ms: %q (%v)", time.Since(*h.start).Seconds(),
		float64(len(samples))/voice.Rate, time.Since(t0).Milliseconds(), text, err)
	return text, err
}
