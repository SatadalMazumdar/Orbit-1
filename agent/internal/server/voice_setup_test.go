// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"orbit/internal/audio"
	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// setupEngine is a speech model that hears text in anything.
type setupEngine struct{ text string }

func (e setupEngine) Transcribe([]float32) (string, error) { return e.text, nil }
func (e setupEngine) Detector() (voiceVAD, error)          { return nil, errors.New("no detector in setup") }
func (e setupEngine) Close()                               {}

// voiceSetupEnv fakes everything voice setup touches: the download, the microphone permission, the microphones, the
// model and the test sample.
type voiceSetupEnv struct {
	*env
	dir string

	mu         sync.Mutex
	access     string // the microphone permission now
	afterAsk   string // what it becomes once asked ("" = no answer)
	asked      int
	installs   int
	installErr error
	heard      string // what the model hears in the sample
	loadErr    error
	sampleErr  error
}

func newVoiceSetupEnv(t *testing.T) *voiceSetupEnv {
	se := &voiceSetupEnv{env: newEnv(t, nil), dir: filepath.Join(t.TempDir(), "voice"), access: platform.MicGranted, heard: "Orbit, pause."}
	oldSup, oldDir, oldInstall, oldAccess, oldAsk, oldSample, oldWait, oldPoll, oldLoad, oldGroups, oldClaude, oldRemove :=
		voiceSupported, voiceDir, voiceInstall, setupMicAccess, setupAskMic, setupSample, setupMicWait, setupMicPoll, voiceLoad,
		audioGroups, setupClaudeFind, voiceRemoveAll
	t.Cleanup(func() {
		voiceSupported, voiceDir, voiceInstall, setupMicAccess, setupAskMic, setupSample, setupMicWait, setupMicPoll, voiceLoad,
			audioGroups, setupClaudeFind, voiceRemoveAll = oldSup, oldDir, oldInstall, oldAccess, oldAsk, oldSample, oldWait, oldPoll,
			oldLoad, oldGroups, oldClaude, oldRemove
	})
	voiceSupported = func() bool { return true }
	voiceDir = func() string { return se.dir }
	voiceInstall = func(_ context.Context, dir string, _ *http.Client, progress func(done, total int64)) error {
		se.mu.Lock()
		se.installs++
		err := se.installErr
		se.mu.Unlock()
		if err != nil {
			return err
		}
		progress(1, 2)
		for _, d := range []string{filepath.Base(voice.PathsIn("").Runtime), "parakeet-tdt-ctc-110m-en-int8", "silero-vad-5"} {
			os.MkdirAll(filepath.Join(dir, d), 0o700)
			os.WriteFile(filepath.Join(dir, d, ".installed"), nil, 0o600)
		}
		progress(2, 2)
		return nil
	}
	setupMicAccess = func() string { se.mu.Lock(); defer se.mu.Unlock(); return se.access }
	setupAskMic = func() {
		se.mu.Lock()
		defer se.mu.Unlock()
		se.asked++
		if se.afterAsk != "" {
			se.access = se.afterAsk
		}
	}
	setupMicWait, setupMicPoll = 300*time.Millisecond, 5*time.Millisecond
	setupSample = func() ([]float32, error) {
		se.mu.Lock()
		defer se.mu.Unlock()
		return make([]float32, 16000), se.sampleErr
	}
	voiceLoad = func() (voiceEngine, error) {
		se.mu.Lock()
		defer se.mu.Unlock()
		if se.loadErr != nil {
			return nil, se.loadErr
		}
		return setupEngine{se.heard}, nil
	}
	// AirPods are the default microphone now; the Mac's own one is picked
	audioGroups = func() ([]audio.Group, error) {
		return []audio.Group{
			{ID: "bt:AA", Name: "AirPods", Devices: []audio.Device{{ID: "in:airpods", Name: "AirPods", Flow: "capture", Default: true}}},
			{ID: "mac", Name: "This Mac", Devices: []audio.Device{{ID: "out:speakers", Name: "MacBook Speakers", Flow: "render"},
				{ID: "in:builtin", Name: "MacBook Microphone", Flow: "capture"}}},
		}, nil
	}
	setupClaudeFind = func() string { return "/opt/homebrew/bin/claude" }
	return se
}

func (se *voiceSetupEnv) set(f func()) { se.mu.Lock(); f(); se.mu.Unlock() }

// run posts body to POST /api/voice/setup and waits for the steps to end.
func (se *voiceSetupEnv) run(t *testing.T, body string) voiceSetupView {
	t.Helper()
	if w := se.req("POST", "/api/voice/setup", local, testKey, body); w.Code != http.StatusAccepted {
		t.Fatalf("setup %s: %d %s", body, w.Code, w.Body)
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if v := se.srv.voice().setupView(); !v.Running {
			return v
		}
	}
	t.Fatal("setup didn't end")
	return voiceSetupView{}
}

func setupStates(v voiceSetupView) string {
	var out []string
	for _, s := range v.Steps {
		out = append(out, s.ID+":"+s.State)
	}
	return strings.Join(out, " ")
}

func setupStepOf(v voiceSetupView, id string) setupStep {
	for _, s := range v.Steps {
		if s.ID == id {
			return s
		}
	}
	return setupStep{}
}

// One click: download, macOS's microphone question (answered yes), the Mac's own microphone over the AirPods that
// are the default, the test sample heard as "Orbit, pause", voice on. GET /api/voice shows it; nothing is fetched
// twice when it's run again.
func TestVoiceSetupAllSteps(t *testing.T) {
	se := newVoiceSetupEnv(t)
	se.set(func() { se.access, se.afterAsk = platform.MicNotAsked, platform.MicGranted })
	if v := se.srv.voice().setupView(); v.Ready || v.Running || setupStates(v) != "download:todo mic:todo pick:todo test:todo on:todo" {
		t.Fatalf("before: %+v", v)
	}
	v := se.run(t, "")
	if !v.Ready || setupStates(v) != "download:done mic:done pick:done test:done on:done" || v.Line != setupReady || v.Claude != "/opt/homebrew/bin/claude" {
		t.Fatalf("after: %+v", v)
	}
	if d := setupStepOf(v, setupTest).Detail; d != "Heard “orbit pause”" {
		t.Fatalf("test line: %q", d)
	}
	if d := setupStepOf(v, setupPick).Detail; !strings.HasPrefix(d, "Listening only to MacBook Microphone.") {
		t.Fatalf("pick line: %q", d)
	}
	c := se.cfg.Get().Voice
	if !c.Enabled || c.Mic != "in:builtin" || c.MicName != "MacBook Microphone" || se.asked != 1 || se.installs != 1 {
		t.Fatalf("config %+v, asked %d, installs %d", c, se.asked, se.installs)
	}
	var got struct{ Setup voiceSetupView }
	w := se.req("GET", "/api/voice", local, testKey, "")
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || !got.Setup.Ready || len(got.Setup.Steps) != 5 {
		t.Fatalf("GET /api/voice: %s", w.Body)
	}
	if w := se.req("POST", "/api/voice/setup", tsPeer, testKey, ""); w.Code != http.StatusForbidden {
		t.Fatalf("setup from another device: %d", w.Code)
	}
	if v := se.run(t, `{}`); !v.Ready || se.installs != 1 || setupStepOf(v, setupDownload).Detail != "Downloaded and checked" {
		t.Fatalf("again: %+v (installs %d)", v, se.installs)
	}
}

// A step that fails says why, stops the ones after it and leaves voice off; Retry runs that step (and the ones
// after it) without fetching or asking again what was done.
func TestVoiceSetupFailAndRetry(t *testing.T) {
	se := newVoiceSetupEnv(t)
	se.set(func() { se.installErr = errors.New("server answered 503") })
	v := se.run(t, "")
	if st := setupStepOf(v, setupDownload); st.State != stepFailed || !strings.Contains(st.Detail, "internet connection") ||
		setupStates(v) != "download:failed mic:todo pick:todo test:todo on:todo" || v.Ready {
		t.Fatalf("download failed: %+v", v)
	}
	if st := se.srv.voice().status(); st.Installing {
		t.Fatal("still installing after a failed download")
	}

	// turned down in System Settings: the button to its pane
	se.set(func() { se.installErr, se.access = nil, platform.MicDenied })
	v = se.run(t, "")
	if st := setupStepOf(v, setupMic); st.State != stepFailed || st.Fix != "mic" || !strings.Contains(st.Detail, "Microphone") ||
		setupStates(v) != "download:done mic:failed pick:todo test:todo on:todo" || se.asked != 0 {
		t.Fatalf("mic denied: %+v (asked %d)", v, se.asked)
	}
	if se.cfg.Get().Voice.Enabled || se.cfg.Get().Voice.Mic != "" {
		t.Fatal("voice turned on or a mic picked after a failed step")
	}

	// never asked, and no answer: asked once, then a Retry asks again
	se.set(func() { se.access = platform.MicNotAsked })
	v = se.run(t, `{"step":"mic"}`)
	if st := setupStepOf(v, setupMic); st.State != stepFailed || st.Fix != "" || se.asked != 1 {
		t.Fatalf("no answer: %+v (asked %d)", v, se.asked)
	}
	se.set(func() { se.afterAsk = platform.MicDenied })
	if v = se.run(t, `{"step":"mic"}`); setupStepOf(v, setupMic).Fix != "mic" || se.asked != 2 {
		t.Fatalf("answered no: %+v", v)
	}

	// allowed now; the model can't be loaded
	se.set(func() { se.access, se.loadErr = platform.MicGranted, errors.New("dlopen failed") })
	v = se.run(t, `{"step":"mic"}`)
	if st := setupStepOf(v, setupTest); st.State != stepFailed || !strings.Contains(st.Detail, "dlopen failed") ||
		setupStates(v) != "download:done mic:done pick:done test:failed on:todo" {
		t.Fatalf("load failed: %+v", v)
	}

	// it hears nothing in the sample: failed; other words: the model works
	se.set(func() { se.loadErr, se.heard = nil, "" })
	if v = se.run(t, `{"step":"test"}`); setupStepOf(v, setupTest).State != stepFailed {
		t.Fatalf("heard nothing: %+v", v)
	}
	se.set(func() { se.heard = "hello there" })
	v = se.run(t, `{"step":"test"}`)
	if !v.Ready || !strings.Contains(setupStepOf(v, setupTest).Detail, "the model works") || se.installs != 2 || !se.cfg.Get().Voice.Enabled {
		t.Fatalf("other words: %+v (installs %d)", v, se.installs)
	}

	if w := se.req("POST", "/api/voice/setup", local, testKey, `{"step":"nope"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown step: %d", w.Code)
	}
}

// Off the Mac there's no test sample: the test loads the model only. No microphone connected: the pick fails.
func TestVoiceSetupNoSampleNoMic(t *testing.T) {
	se := newVoiceSetupEnv(t)
	se.set(func() { se.sampleErr = errNoSample })
	audioGroups = func() ([]audio.Group, error) { return nil, nil }
	v := se.run(t, "")
	if st := setupStepOf(v, setupPick); st.State != stepFailed || !strings.Contains(st.Detail, "No microphone") {
		t.Fatalf("no mic: %+v", v)
	}
	audioGroups = func() ([]audio.Group, error) {
		return []audio.Group{{ID: "usb", Devices: []audio.Device{{ID: "in:usb", Name: "USB mic", Flow: "capture"}}}}, nil
	}
	if v = se.run(t, `{"step":"pick"}`); !v.Ready || setupStepOf(v, setupTest).Detail != "Loaded" || se.cfg.Get().Voice.Mic != "in:usb" {
		t.Fatalf("no sample: %+v", v)
	}
}

func TestPickSetupMic(t *testing.T) {
	airpods := audio.Group{ID: "bt:AA", Devices: []audio.Device{{ID: "a", Name: "AirPods", Flow: "capture", Default: true}}}
	mac := audio.Group{ID: "mac", Devices: []audio.Device{{ID: "s", Flow: "render", Default: true}, {ID: "m", Name: "Built-in", Flow: "capture"}}}
	usb := audio.Group{ID: "dev:usb", Devices: []audio.Device{{ID: "u", Name: "USB", Flow: "capture"}}}
	for _, c := range []struct {
		groups []audio.Group
		cur    string
		want   string
	}{
		{[]audio.Group{airpods, mac, usb}, "", "m"},    // the Mac's own over the default
		{[]audio.Group{airpods, mac, usb}, "u", "u"},   // the chosen one while it's connected
		{[]audio.Group{airpods, mac, usb}, "old", "m"}, // … not connected: the Mac's own
		{[]audio.Group{usb, airpods}, "", "a"},         // no built-in one (Windows): the default now
		{[]audio.Group{usb}, "", "u"},                  // else the first
		{[]audio.Group{{ID: "mac", Devices: []audio.Device{{ID: "s", Flow: "render"}}}}, "", ""},
	} {
		if id, _ := pickSetupMic(c.groups, c.cur); id != c.want {
			t.Errorf("%+v cur %q: %q, want %q", c.groups, c.cur, id, c.want)
		}
	}
}

// Remove voice: voice off, the natural voice no longer chosen, the whole voice folder gone; refused while a download
// runs.
func TestVoiceRemoveAll(t *testing.T) {
	se := newVoiceSetupEnv(t)
	if v := se.run(t, ""); !v.Ready {
		t.Fatalf("setup: %+v", v)
	}
	os.MkdirAll(filepath.Join(se.dir, "supertonic-3-int8"), 0o700)
	se.cfg.Update(func(c *config.Config) error {
		c.Voice.Model, c.Voice.Claude.SpeakEngine = config.SpeechHeavy, config.SpeakNatural
		return nil
	})
	v := se.srv.voice()
	v.set(func(st *voiceStatus) { st.Installing = true })
	if w := se.req("DELETE", "/api/voice/setup", local, testKey, ""); w.Code != http.StatusConflict {
		t.Fatalf("while downloading: %d", w.Code)
	}
	v.set(func(st *voiceStatus) { st.Installing = false })
	if w := se.req("DELETE", "/api/voice/setup", tsPeer, testKey, ""); w.Code != http.StatusForbidden {
		t.Fatalf("from another device: %d", w.Code)
	}
	w := se.req("DELETE", "/api/voice/setup", local, testKey, "")
	if w.Code != http.StatusOK {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(se.dir); !os.IsNotExist(err) {
		t.Fatalf("the voice folder is still there: %v", err)
	}
	c := se.cfg.Get().Voice
	if c.Enabled || c.Model != "" || c.Claude.Natural() || c.Mic != "in:builtin" {
		t.Fatalf("config after remove: %+v", c)
	}
	if sv := v.setupView(); sv.Ready || setupStates(sv) != "download:todo mic:todo pick:todo test:todo on:todo" {
		t.Fatalf("setup after remove: %+v", sv)
	}
}

// testWAV is a WAV file of 16-bit samples with a chunk before the audio (say writes one).
func testWAV(rate uint32, channels uint16, samples ...int16) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WAVE")
	chunk := func(id string, data []byte) {
		b = append(b, id...)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(data)))
		b = append(b, data...)
		if len(data)%2 == 1 {
			b = append(b, 0)
		}
	}
	f := binary.LittleEndian.AppendUint16(nil, 1)
	f = binary.LittleEndian.AppendUint16(f, channels)
	f = binary.LittleEndian.AppendUint32(f, rate)
	f = binary.LittleEndian.AppendUint32(f, rate*2*uint32(channels))
	f = binary.LittleEndian.AppendUint16(f, 2*channels)
	f = binary.LittleEndian.AppendUint16(f, 16)
	chunk("fmt ", f)
	chunk("FLLR", []byte{1, 2, 3})
	var d []byte
	for _, s := range samples {
		d = binary.LittleEndian.AppendUint16(d, uint16(s))
	}
	chunk("data", d)
	return b
}

func TestWavSamples(t *testing.T) {
	got, err := wavSamples(testWAV(16000, 1, 0, 16384, -32768))
	if err != nil || len(got) != 3 || got[0] != 0 || got[1] != 0.5 || got[2] != -1 {
		t.Fatalf("%v %v", got, err)
	}
	for _, b := range [][]byte{testWAV(22050, 1, 1), testWAV(16000, 2, 1, 2), []byte("RIFF"), []byte("nope nope nope")} {
		if _, err := wavSamples(b); err == nil {
			t.Errorf("%q read", b)
		}
	}
}
