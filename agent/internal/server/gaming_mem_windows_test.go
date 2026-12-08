// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package server

import (
	"cmp"
	"context"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"orbit/internal/audio"
	"orbit/internal/config"
	"orbit/internal/platform"
)

// TestGamingMemory measures what gaming mode gives back: this process's working set and private bytes with voice
// off, with voice on (the real models from ORBIT_VOICE_DIR, the speech model ORBIT_VOICE_MODEL, whisper-turbo when
// unset, and the natural voice loaded when it is installed there), in gaming mode, and after it. The microphone is
// a silent fake: nothing is recorded and nothing plays. Run by hand (ORBIT_GAME_MEM=1); the real gaming code runs,
// only the web views (none here) aren't freed.
func TestGamingMemory(t *testing.T) {
	dir := os.Getenv("ORBIT_VOICE_DIR")
	if os.Getenv("ORBIT_GAME_MEM") != "1" || dir == "" {
		t.Skip("ORBIT_GAME_MEM=1 and ORBIT_VOICE_DIR not set")
	}
	model := cmp.Or(os.Getenv("ORBIT_VOICE_MODEL"), "whisper-turbo")
	oldDir, oldCap, oldCards, oldMini, oldViews := voiceDir, audioCapture, islandCardsSet, islandMiniSet, gameFreeViews
	t.Cleanup(func() {
		voiceDir, audioCapture, islandCardsSet, islandMiniSet, gameFreeViews = oldDir, oldCap, oldCards, oldMini, oldViews
	})
	voiceDir = func() string { return dir }
	islandCardsSet = func([]platform.IslandCard) {} // nothing on the screen
	islandMiniSet = func(*platform.IslandMini) {}
	gameFreeViews = func() {}
	audioCapture = func(string, func([]byte)) (audio.Stream, error) { return &fakeMic{done: make(chan struct{})}, nil }
	voiceRuntime(t)

	e := newEnv(t, nil)
	e.cfg.Update(func(c *config.Config) error {
		c.Voice = config.Voice{Enabled: false, Mic: "mic1", MicName: "Silent", Model: model,
			Claude: config.VoiceClaude{Enabled: true, Dir: t.TempDir(), SpeakEngine: config.SpeakNatural}}
		return nil
	})
	v := e.srv.voice()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); v.manage(ctx) }()
	defer func() { cancel(); wg.Wait() }()

	settle := func(what string) {
		runtime.GC()
		time.Sleep(3 * time.Second)
		ws, priv := memNow(t)
		t.Logf("%-22s working set %5d MB, private %5d MB", what, ws>>20, priv>>20)
	}
	waitFor := func(what string, ok func() bool) {
		for end := time.Now().Add(2 * time.Minute); !ok(); {
			if time.Now().After(end) {
				t.Fatalf("%s: timed out (%+v)", what, v.status())
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	heavy := func() bool {
		v.heavy.mu.Lock()
		defer v.heavy.mu.Unlock()
		return v.heavy.eng != nil
	}
	settle("idle (voice off)")

	t0 := time.Now()
	e.cfg.Update(func(c *config.Config) error { c.Voice.Enabled = true; return nil })
	voicePoke(v.changed)
	waitFor("voice on", func() bool { return v.status().Listening && heavy() })
	v.talkWarm() // the natural voice, loaded as for an answer (nothing is said)
	t.Logf("voice on in %s", time.Since(t0).Round(100*time.Millisecond))
	settle("voice on (" + model + ")")

	t0 = time.Now()
	if err := e.srv.setGaming(true); err != nil {
		t.Fatal(err)
	}
	e.srv.gameStep()
	waitFor("gaming mode", func() bool { return !v.status().Listening && !heavy() && v.status().Gaming })
	time.Sleep(500 * time.Millisecond) // the listener's end gives memory back once more
	t.Logf("gaming mode on in %s", time.Since(t0).Round(100*time.Millisecond))
	settle("gaming mode on")

	t0 = time.Now()
	if err := e.srv.setGaming(false); err != nil {
		t.Fatal(err)
	}
	e.srv.gameStep()
	waitFor("after gaming mode", func() bool { return v.status().Listening && heavy() })
	v.talkWarm()
	t.Logf("voice back in %s", time.Since(t0).Round(100*time.Millisecond))
	settle("after gaming mode")

	for range 5 { // quickly on and off: nothing loads twice or stays
		e.srv.setGaming(true)
		e.srv.gameStep()
		e.srv.setGaming(false)
		e.srv.gameStep()
	}
	if err := e.srv.setGaming(true); err != nil {
		t.Fatal(err)
	}
	e.srv.gameStep()
	waitFor("gaming mode again", func() bool { return !v.status().Listening && !heavy() && v.status().Gaming })
	time.Sleep(500 * time.Millisecond)
	settle("gaming mode, 7th time")
}

// processMemoryCounters is PROCESS_MEMORY_COUNTERS_EX.
type processMemoryCounters struct {
	cb                                                                             uint32
	pageFaults                                                                     uint32
	peakWorkingSet, workingSet, peakPaged, paged, peakNonPaged, nonPaged, pagefile uintptr
	peakPagefile, private                                                          uintptr
}

var procK32GetProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// memNow is this process's working set and private bytes.
func memNow(t *testing.T) (ws, private uint64) {
	var c processMemoryCounters
	c.cb = uint32(unsafe.Sizeof(c))
	if r, _, err := procK32GetProcessMemoryInfo.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); r == 0 {
		t.Fatal(err)
	}
	return uint64(c.workingSet), uint64(c.private)
}
