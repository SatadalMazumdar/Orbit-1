// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package voice

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
)

// TestEngineWAV loads the real models (ORBIT_VOICE_DIR, an installed voice folder; ORBIT_VOICE_RUNTIME, another
// folder with the runtime's DLLs) and listens to ORBIT_VOICE_WAV (16 kHz mono PCM16): every stretch of speech as
// read, and how long reading takes.
func TestEngineWAV(t *testing.T) {
	dir, wav := os.Getenv("ORBIT_VOICE_DIR"), os.Getenv("ORBIT_VOICE_WAV")
	if dir == "" || wav == "" {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_VOICE_WAV not set")
	}
	p := PathsIn(dir)
	if rt := os.Getenv("ORBIT_VOICE_RUNTIME"); rt != "" {
		p.Runtime = rt
	} else if !Installed(dir) {
		t.Fatal("the models aren't installed in ", dir)
	}
	t0 := time.Now()
	e, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Logf("loaded in %v", time.Since(t0))
	vad, err := e.NewVAD()
	if err != nil {
		t.Fatal(err)
	}
	defer vad.Close()
	b, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	b = b[44:]
	pcm := make([]float32, len(b)/2+Rate)
	for i := 0; i+1 < len(b); i += 2 {
		pcm[i/2] = float32(int16(uint16(b[i])|uint16(b[i+1])<<8)) / 32768
	}
	stretches := 0
	s := &Session{Engine: e, VAD: vad, Thorough: true, Heard: func(r []string) { stretches++; t.Logf("%q", r) },
		Said: func(sd Said) { t.Logf("  to Orbit: %s", sd.Heard) }}
	t0 = time.Now()
	for i := 0; i < len(pcm); i += Rate / 100 {
		s.Feed(pcm[i:min(i+Rate/100, len(pcm))])
	}
	t.Logf("%.1f s of audio in %v", float64(len(pcm))/Rate, time.Since(t0))
	if stretches == 0 {
		t.Fatal("no speech found")
	}
	t0 = time.Now()
	text, err := e.Transcribe(pcm[:min(len(pcm), 2*Rate)])
	t.Logf("2 s read in %v: %q %v", time.Since(t0), text, err)
}

// TestHeavyWAV loads the heavy meeting model (ORBIT_VOICE_HEAVY, its unpacked folder; ORBIT_VOICE_RUNTIME, the
// runtime's DLLs) and reads the clips of ORBIT_VOICE_CLIPS (16 kHz mono PCM16 u*.wav, with refs.json: each clip's
// words): what it read against the reference, the share of words wrong, how long loading and reading take.
func TestHeavyWAV(t *testing.T) {
	dir, clips := os.Getenv("ORBIT_VOICE_HEAVY"), os.Getenv("ORBIT_VOICE_CLIPS")
	if dir == "" || clips == "" {
		t.Skip("ORBIT_VOICE_HEAVY / ORBIT_VOICE_CLIPS not set")
	}
	var refs map[string]string
	b, err := os.ReadFile(filepath.Join(clips, "refs.json"))
	if err == nil {
		err = json.Unmarshal(b, &refs)
	}
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	e, err := LoadHeavy(Paths{Runtime: os.Getenv("ORBIT_VOICE_RUNTIME"), Heavy: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Logf("loaded in %v", time.Since(t0))
	names := slices.Sorted(maps.Keys(refs))
	if n, err := strconv.Atoi(os.Getenv("ORBIT_VOICE_CLIPS_N")); err == nil {
		names = names[:min(n, len(names))]
	}
	var audio, took time.Duration
	wrong, words := 0, 0
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(clips, name))
		if err != nil {
			t.Fatal(err)
		}
		b = b[44:]
		pcm := make([]float32, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			pcm[i/2] = float32(int16(uint16(b[i])|uint16(b[i+1])<<8)) / 32768
		}
		t0 := time.Now()
		text, err := e.Transcribe(pcm)
		if err != nil {
			t.Fatal(err)
		}
		took += time.Since(t0)
		audio += time.Duration(len(pcm)) * time.Second / Rate
		ref := Words(refs[name])
		d := wordEdits(ref, Words(text))
		wrong, words = wrong+d, words+len(ref)
		t.Logf("%s: %d of %d wrong\n  read: %s\n  said: %s", name, d, len(ref), text, refs[name])
	}
	if words == 0 {
		t.Fatal("no clips")
	}
	t.Logf("%d clips, %v of audio read in %v (%.1f× real time); %.1f%% of words wrong", len(names), audio, took,
		audio.Seconds()/took.Seconds(), 100*float64(wrong)/float64(words))
	if float64(wrong)/float64(words) > 0.3 {
		t.Fatal("too many words wrong: the model isn't read right")
	}
}

// wordEdits is how many words must be added, dropped or changed to turn a into b.
func wordEdits(a, b []string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		prev := row[0]
		row[0] = i + 1
		for j := range b {
			cost := 1
			if a[i] == b[j] {
				cost = 0
			}
			prev, row[j+1] = row[j+1], min(row[j+1]+1, row[j]+1, prev+cost)
		}
	}
	return row[len(b)]
}
