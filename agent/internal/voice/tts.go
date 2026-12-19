// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows || darwin || linux

package voice

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

// The natural voice (PROTOCOL 49.7): Supertonic 3 through sherpa-onnx's speech generation, in the same runtime as
// listening (loadRuntime). The structs below hold only pointers, int32 and float, so the offsets read off c-api.h
// (v2.0.3) with a C compiler's offsetof are the same on Windows x64 and on a Mac (arm64, x86-64); the rest of each
// struct stays zero, which the C API reads as its defaults.

// SherpaOnnxOfflineTtsConfig
const (
	ttsSize       = 456
	ttsNumThreads = 56  // model.num_threads  int32
	ttsProvider   = 64  // model.provider     char*
	ttsDuration   = 368 // model.supertonic.duration_predictor char*
	ttsEncoder    = 376 // model.supertonic.text_encoder       char*
	ttsEstimator  = 384 // model.supertonic.vector_estimator   char*
	ttsVocoder    = 392 // model.supertonic.vocoder            char*
	ttsJSON       = 400 // model.supertonic.tts_json           char*
	ttsIndexer    = 408 // model.supertonic.unicode_indexer    char*
	ttsStyle      = 416 // model.supertonic.voice_style        char*
)

// SherpaOnnxGenerationConfig and SherpaOnnxGeneratedAudio
const (
	genSize      = 104
	genSpeed     = 4  // float, larger is faster
	genSid       = 8  // int32
	genSteps     = 40 // int32, flow-matching steps
	genExtra     = 48 // char*, model-specific JSON
	audioSamples = 0  // const float*
	audioN       = 8  // int32
)

const (
	ttsThreads = 2 // measured: a 4.5 s sentence in 0.8 s on this PC's class of CPU, while the listener keeps its own
	ttsSteps   = 8 // fewer sound rougher, more cost time without a difference heard
	// NaturalSpeakers is how many voices the model has (sid 0–4 female, 5–9 male).
	NaturalSpeakers = 10
)

// TTS is the loaded natural voice. Safe for concurrent use (one sentence at a time).
type TTS struct {
	mu   sync.Mutex
	h    uintptr
	rate int
}

// LoadTTS loads the runtime (if listening hasn't) and the natural voice: about half a second and 240 MB of memory.
func LoadTTS(p Paths) (*TTS, error) {
	if err := loadRuntime(p.Runtime); err != nil {
		return nil, err
	}
	if strings.ContainsRune(p.Natural, 0) {
		return nil, errors.New("bad model path")
	}
	var strs []*byte
	c := func(s string) *byte {
		b, err := cstr(s)
		if err != nil {
			b, _ = cstr("")
		}
		strs = append(strs, b)
		return b
	}
	var cfg [ttsSize / 8]uint64
	base := unsafe.Pointer(&cfg[0])
	for off, f := range map[uintptr]string{ttsDuration: NaturalFiles[0], ttsEncoder: NaturalFiles[1], ttsEstimator: NaturalFiles[2],
		ttsVocoder: NaturalFiles[3], ttsJSON: NaturalFiles[4], ttsIndexer: NaturalFiles[5], ttsStyle: NaturalFiles[6]} {
		*(**byte)(unsafe.Add(base, off)) = c(filepath.Join(p.Natural, f))
	}
	*(*int32)(unsafe.Add(base, ttsNumThreads)) = ttsThreads
	*(**byte)(unsafe.Add(base, ttsProvider)) = c("cpu")
	h := call("SherpaOnnxCreateOfflineTts", uintptr(base))
	runtime.KeepAlive(strs)
	runtime.KeepAlive(&cfg)
	if h == 0 {
		return nil, errors.New("couldn't load the natural voice")
	}
	if n := int32(call("SherpaOnnxOfflineTtsNumSpeakers", h)); n < NaturalSpeakers {
		call("SherpaOnnxDestroyOfflineTts", h)
		return nil, errors.New("the natural voice has fewer voices than expected")
	}
	return &TTS{h: h, rate: int(int32(call("SherpaOnnxOfflineTtsSampleRate", h)))}, nil
}

// SampleRate is the rate of what Generate makes (44.1 kHz).
func (t *TTS) SampleRate() int { return t.rate }

// Generate says text with voice sid (0..NaturalSpeakers-1) at speed (1 = normal, larger is faster): mono samples,
// -1..1, at SampleRate. It takes about a fifth of the audio's length.
func (t *TTS) Generate(text string, sid int, speed float32) ([]float32, error) {
	text = strings.ReplaceAll(text, "\x00", "")
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	ct, err := cstr(text)
	if err != nil {
		return nil, err
	}
	extra, _ := cstr(`{"lang": "en"}`)
	var g [genSize / 8]uint64
	base := unsafe.Pointer(&g[0])
	*(*float32)(unsafe.Add(base, genSpeed)) = speed
	*(*int32)(unsafe.Add(base, genSid)) = int32(min(max(sid, 0), NaturalSpeakers-1))
	*(*int32)(unsafe.Add(base, genSteps)) = ttsSteps
	*(**byte)(unsafe.Add(base, genExtra)) = extra
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.h == 0 {
		return nil, errors.New("the natural voice is closed")
	}
	// no progress callback: its float argument can't go through syscall.NewCallback (nor purego's)
	a := call("SherpaOnnxOfflineTtsGenerateWithConfig", t.h, uintptr(unsafe.Pointer(ct)), uintptr(base), 0, 0)
	runtime.KeepAlive(ct)
	runtime.KeepAlive(extra)
	runtime.KeepAlive(&g)
	if a == 0 {
		return nil, errors.New("the natural voice failed")
	}
	defer call("SherpaOnnxDestroyOfflineTtsGeneratedAudio", a)
	n := int(*(*int32)(at(a, audioN)))
	p := *(**float32)(at(a, audioSamples))
	if n <= 0 || p == nil {
		return nil, nil
	}
	return append([]float32(nil), unsafe.Slice(p, n)...), nil
}

// Close frees the voice (after a sentence being made).
func (t *TTS) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.h != 0 {
		call("SherpaOnnxDestroyOfflineTts", t.h)
		t.h = 0
	}
}
