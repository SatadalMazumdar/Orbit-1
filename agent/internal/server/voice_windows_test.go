// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package server

import (
	"bytes"
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"orbit/internal/audio"
	"orbit/internal/claudecode"
	"orbit/internal/config"
	"orbit/internal/voice"
)

// voiceRuntime loads the runtime from ORBIT_VOICE_RUNTIME (a folder with its DLLs), if set, instead of the voice
// folder's own.
func voiceRuntime(t *testing.T) {
	rt := os.Getenv("ORBIT_VOICE_RUNTIME")
	if rt == "" {
		return
	}
	old := voiceLoad
	voiceLoad = func() (voiceEngine, error) {
		p := voice.PathsIn(voiceDir())
		p.Runtime = rt
		e, err := voice.Load(p)
		if err != nil {
			return nil, err
		}
		return sherpaEngine{e}, nil
	}
	t.Cleanup(func() { voiceLoad = old })
}

// TestVoiceListenWAV runs the real listener with the real models (ORBIT_VOICE_DIR, an installed voice folder) on a
// "microphone" that plays ORBIT_VOICE_WAV (16 kHz mono PCM16) at real speed, and logs what was heard, what ran and
// what the island showed, with timings.
func TestVoiceListenWAV(t *testing.T) {
	dir, wav := os.Getenv("ORBIT_VOICE_DIR"), os.Getenv("ORBIT_VOICE_WAV")
	if dir == "" || wav == "" {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_VOICE_WAV not set")
	}
	oldDir, oldCap, oldOS := voiceDir, audioCapture, goos
	voiceDir = func() string { return dir }
	goos = "windows"
	t.Cleanup(func() { voiceDir, audioCapture, goos = oldDir, oldCap, oldOS })
	voiceRuntime(t)
	b, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	pcm := append(b[44:], make([]byte, 64000)...)
	start := time.Now()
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
	e := newEnv(t, nil)
	e.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Enabled: true, Mic: "mic1", MicName: "Desk mic"}
		return nil
	})
	v := e.srv.voice()
	eng, err := v.acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer v.release()
	te := &timedEngine{voiceEngine: eng, start: start, log: os.Getenv("ORBIT_VOICE_READS") == "1", t: t}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		last := ""
		for ctx.Err() == nil {
			text := ""
			for _, c := range e.srv.Cards() {
				if c.ID == voiceCardID || c.ID == voiceAskCard {
					text = c.Title + c.Text
				}
			}
			if text != last {
				last = text
				t.Logf("%6.2fs island: %q", time.Since(start).Seconds(), text)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	go func() { <-fed; time.Sleep(time.Second); cancel() }()
	cpu0, wall0 := processCPU(), time.Now()
	v.listenOnce(ctx, te)
	te.report(processCPU()-cpu0, time.Since(wall0))
	for _, h := range slices.Backward(v.status().Recent) {
		t.Logf("heard %q: %s (%s)", h.Heard, h.Result, h.Intent)
	}
	e.exec.mu.Lock()
	t.Logf("ran: %v", e.exec.calls)
	e.exec.mu.Unlock()
	if len(v.status().Recent) == 0 {
		t.Fatal("nothing was heard")
	}
}

// TestVoiceAskWAV is TestVoiceListenWAV with asking Claude on (PROTOCOL 49.7): it logs what was asked, what ran and
// what the island showed. Claude Code is a fake that answers "Answer to: <question>", or the real one (haiku, the
// user's subscription) with ORBIT_CLAUDE_TEST=1.
func TestVoiceAskWAV(t *testing.T) {
	dir, wav := os.Getenv("ORBIT_VOICE_DIR"), os.Getenv("ORBIT_VOICE_WAV")
	if dir == "" || wav == "" {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_VOICE_WAV not set")
	}
	oldDir, oldCap, oldOS, oldStart, oldCDir := voiceDir, audioCapture, goos, claudeStart, claudeDir
	voiceDir = func() string { return dir }
	goos = "windows"
	cdir := t.TempDir()
	claudeDir = func() string { return cdir }
	t.Cleanup(func() {
		voiceDir, audioCapture, goos, claudeStart, claudeDir = oldDir, oldCap, oldOS, oldStart, oldCDir
	})
	voiceRuntime(t)
	start := time.Now()
	real := os.Getenv("ORBIT_CLAUDE_TEST") == "1"
	if !real {
		claudeStart = func(o claudecode.Options) (claudeConv, error) {
			return &fakeClaude{say: func(q string) ([]claudecode.Line, claudecode.ResultInfo, error) {
				return answers("Answer to: " + q)(q)
			}}, nil
		}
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
	fed := make(chan struct{})
	audioCapture = func(id string, on func([]byte)) (audio.Stream, error) {
		st := &fakeMic{done: make(chan struct{})}
		go func() {
			defer close(fed)
			for i := 0; i < len(pcm); i += 320 {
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
	e := newEnv(t, nil)
	model := ""
	if real {
		model = "haiku"
	}
	e.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Enabled: true, Mic: "mic1", MicName: "Desk mic", Claude: config.VoiceClaude{Enabled: true, Dir: t.TempDir(), Model: model}}
		return nil
	})
	v := e.srv.voice()
	defer v.claudeShutdown()
	eng, err := v.acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer v.release()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		last := ""
		for ctx.Err() == nil {
			var parts []string
			for _, c := range e.srv.Cards() {
				if c.ID == voiceCardID || c.ID == claudeCardID {
					parts = append(parts, c.ID+": "+c.Note+" "+c.Text)
				}
			}
			if text := strings.Join(parts, " | "); text != last {
				last = text
				t.Logf("%6.2fs island: %q", time.Since(start).Seconds(), text)
			}
			time.Sleep(5 * time.Millisecond)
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
		t.Logf("heard %q: %s (%s)", h.Heard, h.Result, h.Intent)
	}
	if len(v.status().Recent) == 0 {
		t.Fatal("nothing was heard")
	}
}

// timedEngine keeps how long each reading took (and logs each one with ORBIT_VOICE_READS=1): what listening costs.
type timedEngine struct {
	voiceEngine
	start time.Time
	log   bool
	t     *testing.T
	mu    sync.Mutex
	n     int
	audio float64       // seconds read in all
	took  time.Duration // spent reading in all
	cpu   time.Duration // the process's CPU time while reading
	byLen [4]struct {   // readings up to 1 s, 2 s, 3.5 s, longer
		n    int
		took time.Duration
	}
}

func (e *timedEngine) Transcribe(samples []float32) (string, error) {
	t0, c0 := time.Now(), processCPU()
	text, err := e.voiceEngine.Transcribe(samples)
	d, c := time.Since(t0), processCPU()-c0
	secs := float64(len(samples)) / voice.Rate
	e.mu.Lock()
	e.n, e.audio, e.took, e.cpu = e.n+1, e.audio+secs, e.took+d, e.cpu+c
	b := &e.byLen[min(3, slices.IndexFunc([]float64{1, 2, 3.5, 1e9}, func(x float64) bool { return secs <= x }))]
	b.n, b.took = b.n+1, b.took+d
	e.mu.Unlock()
	if e.log {
		e.t.Logf("%6.2fs read %.2f s in %3d ms: %q", time.Since(e.start).Seconds(), secs, d.Milliseconds(), text)
	}
	return text, err
}

// report logs the readings and the process's CPU use over wall (the listener, the detector and this test's feeder).
func (e *timedEngine) report(cpu, wall time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.t.Logf("%d readings, %.1f s of audio read in %d ms (CPU %d ms); the process: CPU %.1f s over %.1f s = %.1f%% of one core, "+
		"readings %.1f%%", e.n, e.audio, e.took.Milliseconds(), e.cpu.Milliseconds(), cpu.Seconds(), wall.Seconds(),
		100*cpu.Seconds()/wall.Seconds(), 100*e.cpu.Seconds()/wall.Seconds())
	for i, name := range []string{"<=1 s", "<=2 s", "<=3.5 s", ">3.5 s"} {
		if b := e.byLen[i]; b.n > 0 {
			e.t.Logf("  readings %s: %d, %.0f ms each", name, b.n, float64(b.took.Milliseconds())/float64(b.n))
		}
	}
}

// processCPU is the CPU time this process has used (user and kernel, all threads).
func processCPU() time.Duration {
	var c, x, k, u windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &c, &x, &k, &u) != nil {
		return 0
	}
	ft := func(f windows.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}
	return ft(k) + ft(u)
}
