// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestLinuxEngineWAV loads the real runtime and models on Linux (ORBIT_VOICE_DIR, an installed voice folder;
// ORBIT_VOICE_RUNTIME, a folder with the runtime's .so files, else the installed or packaged one) and reads
// ORBIT_VOICE_WAV (16 kHz mono PCM16); ORBIT_VOICE_WANT, when set, is a word the reading must have.
func TestLinuxEngineWAV(t *testing.T) {
	dir, wav := os.Getenv("ORBIT_VOICE_DIR"), os.Getenv("ORBIT_VOICE_WAV")
	if dir == "" || wav == "" {
		t.Skip("ORBIT_VOICE_DIR / ORBIT_VOICE_WAV not set")
	}
	runtimePkg, RuntimeDLLs = runtimeFor("linux", runtime.GOARCH)
	defer func() { runtimePkg, RuntimeDLLs = winRuntime, winDLLs }()
	p := PathsIn(dir)
	if rt := os.Getenv("ORBIT_VOICE_RUNTIME"); rt != "" {
		p.Runtime = rt
	}
	t0 := time.Now()
	e, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	t.Logf("loaded in %v (runtime %s)", time.Since(t0), p.Runtime)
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
	pcm := make([]float32, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		pcm[i/2] = float32(int16(uint16(b[i])|uint16(b[i+1])<<8)) / 32768
	}
	vad.Accept(pcm)
	t0 = time.Now()
	text, err := e.Transcribe(pcm)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%.1f s read in %v: %q", float64(len(pcm))/Rate, time.Since(t0), text)
	if w := os.Getenv("ORBIT_VOICE_WANT"); w != "" && !strings.Contains(strings.ToLower(text), strings.ToLower(w)) {
		t.Errorf("reading %q has no %q", text, w)
	}
}
