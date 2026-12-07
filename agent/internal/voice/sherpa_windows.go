// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package voice

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The sherpa-onnx C API (c-api.h, v2.0.3), called through its DLL (no cgo). The version is pinned by the download's
// SHA-256 (install.go), so the struct layouts below can't drift: they were read off c-api.h with a C compiler's
// offsetof. On x64 Windows the first four arguments go in RCX/RDX/R8/R9 or XMM0-3 by position; Go's syscall copies
// each integer register into the matching XMM register too, so a float32 passed as its bits in the second slot
// arrives in XMM1 as the API expects.

var sherpa struct {
	once sync.Once
	err  error
	fn   map[string]uintptr
}

var sherpaFuncs = []string{
	"SherpaOnnxCreateOfflineRecognizer", "SherpaOnnxDestroyOfflineRecognizer", "SherpaOnnxCreateOfflineStream",
	"SherpaOnnxDestroyOfflineStream", "SherpaOnnxAcceptWaveformOffline", "SherpaOnnxDecodeOfflineStream",
	"SherpaOnnxGetOfflineStreamResult", "SherpaOnnxDestroyOfflineRecognizerResult",
	"SherpaOnnxCreateVoiceActivityDetector", "SherpaOnnxDestroyVoiceActivityDetector",
	"SherpaOnnxVoiceActivityDetectorAcceptWaveform", "SherpaOnnxVoiceActivityDetectorEmpty",
	"SherpaOnnxVoiceActivityDetectorDetected", "SherpaOnnxVoiceActivityDetectorPop",
	"SherpaOnnxVoiceActivityDetectorReset",
	// speech generation (the natural voice, tts_windows.go)
	"SherpaOnnxCreateOfflineTts", "SherpaOnnxDestroyOfflineTts", "SherpaOnnxOfflineTtsSampleRate",
	"SherpaOnnxOfflineTtsNumSpeakers", "SherpaOnnxOfflineTtsGenerateWithConfig", "SherpaOnnxDestroyOfflineTtsGeneratedAudio",
}

// Supported reports whether this build can run the models.
func Supported() bool { return true }

// loadRuntime loads the runtime's DLLs from dir, once for the process: listening (Load) and the natural voice
// (LoadTTS) share it. A later call with another folder gets the first one's DLLs.
func loadRuntime(dir string) error {
	sherpa.once.Do(func() {
		// the DLL's own folder first: Windows ships an older onnxruntime.dll in System32
		const flags = windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | windows.LOAD_LIBRARY_SEARCH_SYSTEM32
		var h windows.Handle
		for _, name := range RuntimeDLLs {
			var err error
			if h, err = windows.LoadLibraryEx(filepath.Join(dir, name), 0, flags); err != nil {
				sherpa.err = fmt.Errorf("load %s: %w", name, err)
				return
			}
		}
		sherpa.fn = map[string]uintptr{}
		for _, f := range sherpaFuncs {
			p, err := windows.GetProcAddress(h, f)
			if err != nil {
				sherpa.err = fmt.Errorf("%s has no %s", RuntimeDLLs[len(RuntimeDLLs)-1], f)
				return
			}
			sherpa.fn[f] = p
		}
	})
	return sherpa.err
}

func call(name string, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(sherpa.fn[name], args...)
	return r
}

func cstr(s string) (*byte, error) { return windows.BytePtrFromString(s) }

// at is the C memory at p+off (not Go-managed).
func at(p uintptr, off uintptr) unsafe.Pointer {
	return unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&p)), off)
}

// SherpaOnnxOfflineRecognizerConfig: its size and the fields set here (the rest stay zero = the library's
// defaults). Both models run on one thread: with two, the runtime's second thread spins for about a third of a second after every
// reading, so a reading of 3 s cost about 0.43 s of CPU instead of 0.08 s (measured on an i7-13700KF), for 25 ms less
// wait; with continuous speech the whole listener took about 55% of a core with two threads and about 11% with one.
const (
	recSize          = 624
	recSampleRate    = 0   // feat_config.sample_rate   int32
	recFeatureDim    = 4   // feat_config.feature_dim   int32
	recTransEncoder  = 8   // model_config.transducer.encoder  char* (the heavy model)
	recTransDecoder  = 16  // model_config.transducer.decoder  char*
	recTransJoiner   = 24  // model_config.transducer.joiner   char*
	recNemoCtcModel  = 40  // model_config.nemo_ctc.model  char* (the light model)
	recTokens        = 104 // model_config.tokens       char*
	recNumThreads    = 112 // model_config.num_threads  int32
	recProvider      = 120 // model_config.provider     char*
	recModelType     = 128 // model_config.model_type   char*
	recDecoding      = 528 // decoding_method           char*
	recMaxActive     = 536 // max_active_paths          int32
	recognizeThreads = 1
)

// vadConfig is SherpaOnnxVadModelConfig (88 bytes).
type vadConfig struct {
	silero struct {
		model      *byte
		threshold  float32
		minSilence float32
		minSpeech  float32
		window     int32
		maxSpeech  float32
		_          [4]byte
	}
	sampleRate int32
	numThreads int32
	provider   *byte
	debug      int32
	_          [4]byte
	ten        [32]byte // SherpaOnnxTenVadModelConfig, unused
}

var _ [88 - unsafe.Sizeof(vadConfig{})]byte
var _ [unsafe.Sizeof(vadConfig{}) - 88]byte

// The voice detector's settings: speech starts after 0.1 s of it and ends after 0.4 s of quiet.
const (
	vadThreshold  = 0.5
	vadMinSilence = 0.4
	vadMinSpeech  = 0.1
	vadWindow     = 512
	vadMaxSpeech  = 30 // Session cuts long stretches itself
	vadBuffer     = 30 // seconds
)

// Engine is the loaded speech model. Safe for concurrent use (one reading at a time).
type Engine struct {
	mu  sync.Mutex
	rec uintptr
	vad string // the voice detector's model file ("" = none: the heavy model)
}

// Load loads the runtime and the speech model (under a second; about 250 MB of memory).
func Load(p Paths) (*Engine, error) {
	if strings.ContainsRune(p.Model+p.Tokens+p.VAD, 0) {
		return nil, errors.New("bad model path")
	}
	return load(p.Runtime, p.VAD, map[uintptr]string{recNemoCtcModel: p.Model, recTokens: p.Tokens})
}

// LoadHeavy loads the runtime and the heavy speech model for meetings (PROTOCOL 49.8; Parakeet TDT 0.6B v2, a NeMo
// transducer): a few seconds and about 1.1 GB of memory. It has no voice detector (NewVAD fails).
func LoadHeavy(p Paths) (*Engine, error) {
	if strings.ContainsRune(p.Heavy, 0) {
		return nil, errors.New("bad model path")
	}
	f := func(i int) string { return filepath.Join(p.Heavy, HeavyFiles[i]) }
	return load(p.Runtime, "", map[uintptr]string{recTransEncoder: f(0), recTransDecoder: f(1), recTransJoiner: f(2),
		recTokens: f(3), recModelType: "nemo_transducer"})
}

// load makes a recogniser with the given strings set (by offset) and the settings both models share.
func load(runtimeDir, vad string, set map[uintptr]string) (*Engine, error) {
	if err := loadRuntime(runtimeDir); err != nil {
		return nil, err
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
	var cfg [recSize / 8]uint64
	base := unsafe.Pointer(&cfg[0])
	*(*int32)(unsafe.Add(base, recSampleRate)) = Rate
	*(*int32)(unsafe.Add(base, recFeatureDim)) = 80
	for off, v := range set {
		*(**byte)(unsafe.Add(base, off)) = c(v)
	}
	*(*int32)(unsafe.Add(base, recNumThreads)) = recognizeThreads
	*(**byte)(unsafe.Add(base, recProvider)) = c("cpu")
	*(**byte)(unsafe.Add(base, recDecoding)) = c("greedy_search")
	*(*int32)(unsafe.Add(base, recMaxActive)) = 4
	h := call("SherpaOnnxCreateOfflineRecognizer", uintptr(base))
	runtime.KeepAlive(strs)
	runtime.KeepAlive(&cfg)
	if h == 0 {
		return nil, errors.New("couldn't load the speech model")
	}
	return &Engine{rec: h, vad: vad}, nil
}

// Transcribe writes down the speech in samples (16 kHz mono, -1..1): about 25 ms for a second of speech.
func (e *Engine) Transcribe(samples []float32) (string, error) {
	if len(samples) == 0 {
		return "", nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec == 0 {
		return "", errors.New("the speech model is closed")
	}
	st := call("SherpaOnnxCreateOfflineStream", e.rec)
	if st == 0 {
		return "", errors.New("the speech model failed")
	}
	defer call("SherpaOnnxDestroyOfflineStream", st)
	call("SherpaOnnxAcceptWaveformOffline", st, Rate, uintptr(unsafe.Pointer(&samples[0])), uintptr(len(samples)))
	runtime.KeepAlive(samples)
	call("SherpaOnnxDecodeOfflineStream", e.rec, st)
	res := call("SherpaOnnxGetOfflineStreamResult", st)
	if res == 0 {
		return "", errors.New("the speech model failed")
	}
	defer call("SherpaOnnxDestroyOfflineRecognizerResult", res)
	text := *(**byte)(at(res, 0)) // SherpaOnnxOfflineRecognizerResult.text
	if text == nil {
		return "", nil
	}
	return strings.TrimSpace(windows.BytePtrToString(text)), nil
}

// Close frees the model (after its detectors).
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != 0 {
		call("SherpaOnnxDestroyOfflineRecognizer", e.rec)
		e.rec = 0
	}
}

// VAD is a voice detector (Silero VAD) for one audio stream. Not safe for concurrent use.
type VAD struct{ h uintptr }

// NewVAD starts a voice detector.
func (e *Engine) NewVAD() (*VAD, error) {
	if e.vad == "" {
		return nil, errors.New("this speech model has no voice detector")
	}
	model, err := cstr(e.vad)
	if err != nil {
		return nil, err
	}
	cpu, _ := cstr("cpu")
	var cfg vadConfig
	cfg.silero.model = model
	cfg.silero.threshold, cfg.silero.minSilence, cfg.silero.minSpeech = vadThreshold, vadMinSilence, vadMinSpeech
	cfg.silero.window, cfg.silero.maxSpeech = vadWindow, vadMaxSpeech
	cfg.sampleRate, cfg.numThreads, cfg.provider = Rate, 1, cpu
	h := call("SherpaOnnxCreateVoiceActivityDetector", uintptr(unsafe.Pointer(&cfg)), uintptr(math.Float32bits(vadBuffer)))
	runtime.KeepAlive(&cfg)
	runtime.KeepAlive(model)
	runtime.KeepAlive(cpu)
	if h == 0 {
		return nil, errors.New("couldn't start the voice detector")
	}
	return &VAD{h: h}, nil
}

// Accept feeds audio.
func (v *VAD) Accept(samples []float32) {
	if v.h == 0 || len(samples) == 0 {
		return
	}
	call("SherpaOnnxVoiceActivityDetectorAcceptWaveform", v.h, uintptr(unsafe.Pointer(&samples[0])), uintptr(len(samples)))
	runtime.KeepAlive(samples)
	// the detector also keeps each finished stretch; Session keeps its own audio, so drop them
	for int32(call("SherpaOnnxVoiceActivityDetectorEmpty", v.h)) == 0 {
		call("SherpaOnnxVoiceActivityDetectorPop", v.h)
	}
}

// Speaking reports whether someone is speaking now.
func (v *VAD) Speaking() bool {
	return v.h != 0 && int32(call("SherpaOnnxVoiceActivityDetectorDetected", v.h)) != 0
}

// Reset starts over.
func (v *VAD) Reset() {
	if v.h != 0 {
		call("SherpaOnnxVoiceActivityDetectorReset", v.h)
	}
}

// Close frees the detector.
func (v *VAD) Close() {
	if v.h != 0 {
		call("SherpaOnnxDestroyVoiceActivityDetector", v.h)
		v.h = 0
	}
}
