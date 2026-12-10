// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package voice

import (
	"cmp"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestSideBySide measures reading several stretches at once on one loaded model, by hand (PROTOCOL 49.9): a model of
// the catalogue (ORBIT_VOICE_MODEL, "whisper-large" when unset; ORBIT_VOICE_FOLDER its files; ORBIT_VOICE_RUNTIME the
// runtime's DLLs) reads the clips of ORBIT_SIDE_WAVS ("a.wav;b.wav", 16 kHz mono PCM16, at most 15 s each, as a
// meeting's stretches are). First each clip alone, one after the other (the words every later reading must match:
// readings side by side share the recogniser), then ORBIT_SIDE_N ("2,3,4,6") readings at once, each with the
// stretches a minute this gives and the share of the processors used; then with ORBIT_SIDE_LIVE ("2,4") readings in
// the background at below-normal priority, how long one more reading (the live one, at normal priority) takes against
// alone. Nothing is shown, played or sent.
func TestSideBySide(t *testing.T) {
	folder, wavs := os.Getenv("ORBIT_VOICE_FOLDER"), strings.Split(os.Getenv("ORBIT_SIDE_WAVS"), ";")
	if folder == "" || len(wavs) < 1 || wavs[0] == "" {
		t.Skip("ORBIT_VOICE_FOLDER / ORBIT_SIDE_WAVS not set")
	}
	m, ok := ModelByID(cmp.Or(os.Getenv("ORBIT_VOICE_MODEL"), "whisper-large"))
	if !ok {
		t.Fatal("no such model")
	}
	var clips [][]float32
	for _, w := range wavs {
		pcm := wavSamples(t, w)
		clips = append(clips, pcm[:min(len(pcm), 15*Rate)])
	}
	t.Logf("before loading: %s", memory())
	t0 := time.Now()
	e, err := LoadModel(os.Getenv("ORBIT_VOICE_RUNTIME"), m, folder)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Logf("%s loaded in %v, %d threads each reading, side by side: %v; %s", m.Name, time.Since(t0).Round(time.Millisecond),
		m.threads, e.SideBySide(), memory())
	engs := []*Engine{e} // ORBIT_SIDE_COPIES loaded copies: reading g reads with copy g
	copies, _ := strconv.Atoi(os.Getenv("ORBIT_SIDE_COPIES"))
	for len(engs) < copies {
		c, err := LoadModel(os.Getenv("ORBIT_VOICE_RUNTIME"), m, folder)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		engs = append(engs, c)
		t.Logf("copy %d loaded; %s", len(engs), memory())
	}

	read := func(i int) (string, time.Duration) {
		t0 := time.Now()
		text, err := engs[i%len(engs)].Transcribe(clips[i%len(clips)])
		if err != nil {
			t.Error(err)
		}
		return text, time.Since(t0)
	}
	// alone: the words to match, and the time of one reading (or both from an earlier run: ORBIT_SIDE_REF, a file with
	// each clip's words on a line, and ORBIT_SIDE_ALONE, the time of one reading then, so they aren't read again)
	want := make([]string, len(clips))
	alone, _ := time.ParseDuration(os.Getenv("ORBIT_SIDE_ALONE"))
	if ref := os.Getenv("ORBIT_SIDE_REF"); ref != "" && alone > 0 {
		b, err := os.ReadFile(ref)
		if err != nil {
			t.Fatal(err)
		}
		copy(want, strings.Split(strings.TrimSpace(strings.ReplaceAll(string(b), "\r", "")), "\n"))
		t.Logf("alone (an earlier run): %v; words %q", alone, want)
	} else {
		c0, w0 := cpuTime(), time.Now()
		for i := range clips {
			var d time.Duration
			want[i], d = read(i)
			alone += d
			t.Logf("alone: clip %d (%.1f s) in %v: %q", i, float64(len(clips[i]))/Rate, d.Round(time.Millisecond), want[i])
		}
		alone /= time.Duration(len(clips))
		t.Logf("| 1 | %d | %v | %.1f | %.0f%% | %v |", len(clips), time.Since(w0).Round(100*time.Millisecond),
			float64(len(clips))/time.Since(w0).Minutes(), cpuShare(c0, w0), alone.Round(100*time.Millisecond))
	}
	t.Logf("| side by side | stretches | wall | stretches a minute | processors used | each reading |")

	for _, k := range numbers(os.Getenv("ORBIT_SIDE_N"), "2,3,4,6") {
		var wg sync.WaitGroup
		took := make([]time.Duration, k)
		c0, w0 := cpuTime(), time.Now()
		for g := range k {
			wg.Add(1)
			go func() {
				defer wg.Done()
				text, d := read(g)
				took[g] = d
				if text != want[g%len(clips)] {
					t.Errorf("%d side by side, clip %d read differently: %q", k, g%len(clips), text)
				}
			}()
		}
		wg.Wait()
		wall := time.Since(w0)
		var sum time.Duration
		for _, d := range took {
			sum += d
		}
		t.Logf("| %d | %d | %v | %.1f | %.0f%% | %v |", k, k, wall.Round(100*time.Millisecond), float64(k)/wall.Minutes(),
			cpuShare(c0, w0), (sum / time.Duration(k)).Round(100*time.Millisecond))
	}

	for _, b := range numbers(os.Getenv("ORBIT_SIDE_LIVE"), "2,4") {
		var wg sync.WaitGroup
		started := make(chan struct{}, b)
		for g := range b {
			wg.Add(1)
			go func() {
				defer wg.Done()
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				th, _ := windows.GetCurrentThread()
				setThreadPriority.Call(uintptr(th), uintptr(int(threadBelowNormal)))
				defer setThreadPriority.Call(uintptr(th), 0)
				started <- struct{}{}
				read(g + 1)
			}()
		}
		for range b {
			<-started
		}
		time.Sleep(time.Second) // the background readings are under way
		text, d := read(0)
		if text != want[0] {
			t.Errorf("live beside %d: read differently: %q", b, text)
		}
		wg.Wait()
		t.Logf("live reading beside %d in the background (below normal): %v, alone %v (%+.0f%%)", b, d.Round(100*time.Millisecond),
			alone.Round(100*time.Millisecond), 100*(d.Seconds()/alone.Seconds()-1))
	}
	t.Logf("after: %s", memory())
}

var setThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadPriority")

var threadBelowNormal = int32(-1) // THREAD_PRIORITY_BELOW_NORMAL

// numbers reads "2,3,4" (def when s is empty).
func numbers(s, def string) []int {
	var out []int
	for _, f := range strings.Split(cmp.Or(s, def), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// cpuTime is the processor time this process has used.
func cpuTime() time.Duration {
	var c, x, k, u windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &c, &x, &k, &u) != nil {
		return 0
	}
	return time.Duration(k.Nanoseconds() + u.Nanoseconds())
}

// cpuShare is the share of all the processors this process used since c0 at w0, as a percentage.
func cpuShare(c0 time.Duration, w0 time.Time) float64 {
	return 100 * (cpuTime() - c0).Seconds() / time.Since(w0).Seconds() / float64(runtime.NumCPU())
}
