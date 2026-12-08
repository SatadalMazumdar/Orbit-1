// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package voice

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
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

// TestModelWAV loads a model of the catalogue other than the light one (ORBIT_VOICE_MODEL, its id, "heavy" when unset;
// ORBIT_VOICE_FOLDER, a folder with its files as named in the catalogue; ORBIT_VOICE_RUNTIME, the runtime's DLLs) and
// reads the clips of ORBIT_VOICE_CLIPS (16 kHz mono PCM16 WAVs, with refs.json: each clip's words; the first
// ORBIT_VOICE_CLIPS_N of them): what it read against the reference, the share of words wrong, how long loading and
// reading take, and the process's memory. Then the first 2.5 s of the first clip (a command), the clips joined into
// one of over 28 s (Whisper reads it in pieces), and 3 s of silence and of faint noise (what it makes up there).
func TestModelWAV(t *testing.T) {
	folder, clips := os.Getenv("ORBIT_VOICE_FOLDER"), os.Getenv("ORBIT_VOICE_CLIPS")
	if folder == "" || clips == "" {
		t.Skip("ORBIT_VOICE_FOLDER / ORBIT_VOICE_CLIPS not set")
	}
	id := cmp.Or(os.Getenv("ORBIT_VOICE_MODEL"), "heavy")
	m, ok := ModelByID(id)
	if !ok {
		t.Fatal("no model ", id)
	}
	var refs map[string]string
	b, err := os.ReadFile(filepath.Join(clips, "refs.json"))
	if err == nil {
		err = json.Unmarshal(b, &refs)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("before loading: %s", memory())
	t0 := time.Now()
	e, err := LoadModel(os.Getenv("ORBIT_VOICE_RUNTIME"), m, folder)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Logf("%s loaded in %v, %d threads; %s", m.Name, time.Since(t0).Round(time.Millisecond), m.threads, memory())
	names := slices.Sorted(maps.Keys(refs))
	if n, err := strconv.Atoi(os.Getenv("ORBIT_VOICE_CLIPS_N")); err == nil {
		names = names[:min(n, len(names))]
	}
	read := func(pcm []float32) (string, time.Duration) {
		t0 := time.Now()
		text, err := e.Transcribe(pcm)
		if err != nil {
			t.Fatal(err)
		}
		return text, time.Since(t0)
	}
	var audio, took time.Duration
	var all []float32
	wrong, words := 0, 0
	for _, name := range names {
		pcm := wavSamples(t, filepath.Join(clips, name))
		all = append(all, pcm...)
		text, d := read(pcm)
		took += d
		audio += time.Duration(len(pcm)) * time.Second / Rate
		ref := Words(refs[name])
		n := wordEdits(ref, Words(text))
		wrong, words = wrong+n, words+len(ref)
		t.Logf("%s (%.1f s, read in %v): %d of %d wrong\n  read: %s\n  said: %s", name, float64(len(pcm))/Rate,
			d.Round(time.Millisecond), n, len(ref), text, refs[name])
	}
	if words == 0 {
		t.Fatal("no clips")
	}
	t.Logf("%d clips, %v of audio read in %v (%.1f× real time); %.1f%% of words wrong; %s", len(names), audio,
		took.Round(time.Millisecond), audio.Seconds()/took.Seconds(), 100*float64(wrong)/float64(words), memory())
	first := wavSamples(t, filepath.Join(clips, names[0]))
	text, d := read(first[:min(len(first), Rate*5/2)])
	t.Logf("a 2.5 s command read in %v: %q", d.Round(time.Millisecond), text)
	for len(all) <= Rate*28 && len(all) > 0 {
		all = append(all, all...)
	}
	text, d = read(all[:min(len(all), Rate*40)])
	t.Logf("%.1f s in one clip read in %v: %d words: %q", float64(min(len(all), Rate*40))/Rate, d.Round(time.Millisecond),
		len(Words(text)), text)
	if len(all) > Rate*28 && len(Words(text)) < 40 {
		t.Error("a long clip lost its end")
	}
	quiet := make([]float32, 3*Rate)
	text, _ = read(quiet)
	t.Logf("3 s of silence: %q", text)
	r := rand.New(rand.NewPCG(1, 2))
	for i := range quiet {
		quiet[i] = float32(r.NormFloat64() * 0.003)
	}
	text, _ = read(quiet)
	t.Logf("3 s of faint noise: %q", text)
	t.Logf("at the end: %s", memory())
	if float64(wrong)/float64(words) > 0.3 {
		t.Fatal("too many words wrong: the model isn't read right")
	}
}

// wavSamples reads a 16 kHz mono PCM16 WAV.
func wavSamples(t *testing.T, file string) []float32 {
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	i := bytes.Index(b, []byte("data"))
	if i < 0 {
		t.Fatal(file, ": not a WAV")
	}
	b = b[i+8:]
	pcm := make([]float32, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		pcm[i/2] = float32(int16(uint16(b[i])|uint16(b[i+1])<<8)) / 32768
	}
	return pcm
}

// memory is the process's working set now and at its peak (PROCESS_MEMORY_COUNTERS, from K32GetProcessMemoryInfo).
func memory() string {
	var c struct {
		cb, faults                   uint32
		peak, now                    uintptr
		_, _, _, _, pagefile, pagePk uintptr
	}
	c.cb = uint32(unsafe.Sizeof(c))
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")
	if r, _, err := proc.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r == 0 {
		return "memory unknown: " + err.Error()
	}
	return fmt.Sprintf("working set %d MB (peak %d MB), committed %d MB", c.now>>20, c.peak>>20, c.pagefile>>20)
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
