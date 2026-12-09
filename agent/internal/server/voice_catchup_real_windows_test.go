// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package server

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// TestCatchRealWAV reads a recording offline with the real models (ORBIT_VOICE_DIR, an installed voice folder; the
// speech model ORBIT_VOICE_MODEL, light when unset), by hand: ORBIT_CATCH_WAVS names two 16 kHz mono PCM16 WAV files,
// "me.wav;them.wav", put one after the other in a recording's two files. First the places of both as a pass after a
// meeting reads them (a marker an earlier Orbit left), then Read again from the sound (the light model's detector
// cuts the files). It logs what was read and how long each took. Nothing is shown, played or sent.
func TestCatchRealWAV(t *testing.T) {
	dir, wavs := os.Getenv("ORBIT_VOICE_DIR"), strings.Split(os.Getenv("ORBIT_CATCH_WAVS"), ";")
	if dir == "" || len(wavs) != 2 {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_CATCH_WAVS not set")
	}
	model := cmp.Or(os.Getenv("ORBIT_VOICE_MODEL"), config.SpeechLight)
	realLoad, realHeavy, realInstalled := voiceLoad, heavyLoad, heavyInstalled
	re := newRecEnv(t)
	voiceLoad, heavyLoad, heavyInstalled = realLoad, realHeavy, realInstalled
	oldDir, oldCards := voiceDir, islandCardsSet
	t.Cleanup(func() { voiceDir, islandCardsSet = oldDir, oldCards })
	voiceDir = func() string { return dir }
	islandCardsSet = func([]platform.IslandCard) {} // nothing on the screen
	re.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Claude.Enabled = model, false // no notes: only the transcript
		return nil
	})
	var parts [2][]float32
	for i, p := range wavs {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		k := bytes.Index(b, []byte("data"))
		if k < 0 {
			t.Fatal("no data in ", p)
		}
		for j := k + 8; j+1 < len(b); j += 2 {
			parts[i] = append(parts[i], float32(int16(binary.LittleEndian.Uint16(b[j:])))/32768)
		}
	}
	meAt, themAt := 2.0, 2.0+float64(len(parts[0]))/voice.Rate+1
	end := themAt + float64(len(parts[1]))/voice.Rate + 2
	rec := filepath.Join(re.data, "2026-12-09 13-41 Teams call")
	os.MkdirAll(rec, 0o700)
	start := time.Now().Add(-time.Hour)
	for i, name := range []string{recMeFile, recThemFile} {
		w, err := newWavTrack(rec, name)
		if err != nil {
			t.Fatal(err)
		}
		at := meAt
		if i == 1 {
			at = themAt
		}
		w.write(int(at*voice.Rate), parts[i])
		if err := w.close(int(end * voice.Rate)); err != nil {
			t.Fatal(err)
		}
	}
	places := []voice.Place{{Who: voice.Me, From: int(meAt * voice.Rate), To: int(meAt*voice.Rate) + len(parts[0])},
		{Who: voice.Them, From: int(themAt * voice.Rate), To: int(themAt*voice.Rate) + len(parts[1])}}
	for i := range places { // a meeting's stretches are 15 s at most
		if places[i].To-places[i].From > 15*voice.Rate {
			places[i].To = places[i].From + 15*voice.Rate
		}
	}
	markWrite(rec, catchMark{Start: start.Format(time.RFC3339), Call: "Teams", Model: model, Skipped: places}, start)
	d := recDone{dir: rec, at: start, start: start, call: "Teams", lines: []voice.Line{{Who: voice.Them, From: 0, To: voice.Rate, Text: "(a live line)"}}}
	re.v.recWriteTranscript(&d)

	t0 := time.Now()
	re.v.recSweep()
	re.v.meet.notes.Wait()
	tr, _ := os.ReadFile(filepath.Join(rec, recTranscript))
	t.Logf("what was skipped, read with %s in %s: %s\n%s", model, time.Since(t0).Round(100*time.Millisecond), re.v.catchViews()[0].Result, tr)

	t0 = time.Now()
	if err := re.v.catchAgain(rec); err != nil {
		t.Fatal(err)
	}
	re.v.meet.notes.Wait()
	tr, _ = os.ReadFile(filepath.Join(rec, recTranscript))
	t.Logf("read again with %s in %s: %s\n%s", model, time.Since(t0).Round(100*time.Millisecond), re.v.catchViews()[0].Result, tr)
}
