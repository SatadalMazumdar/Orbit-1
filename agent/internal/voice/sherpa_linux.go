// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The runtime's .so files on Linux (sherpa.go has what the systems share), opened with purego (no cgo: purego's
// fakecgo starts the C runtime in the static binary). Integer and pointer arguments go through purego.SyscallN; the
// one call with a float argument (the voice detector's buffer length) goes through a function bound with
// purego.RegisterFunc, which puts it in a float register as the C ABI wants on arm64 and x86-64. The .so files come
// with the .deb (/usr/lib/orbit/sherpa-onnx, packaging/linux/build-deb.sh), else from Orbit's own download, checked
// by SHA-256 (install.go). The same as a Mac (sherpa_dylib_darwin.go).

var vadCreate func(cfg unsafe.Pointer, seconds float32) uintptr

// loadRuntime loads the runtime's .so files from dir, once for the process: listening (Load) and the natural voice
// (LoadTTS) share it. A later call with another folder gets the first one's .so files.
func loadRuntime(dir string) error {
	sherpa.once.Do(func() {
		var h uintptr
		for _, name := range RuntimeDLLs { // ONNX Runtime first: the C API's own rpath ($ORIGIN) finds it too
			var err error
			if h, err = purego.Dlopen(filepath.Join(dir, name), purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
				sherpa.err = fmt.Errorf("load %s: %w", name, err)
				return
			}
		}
		sherpa.fn = map[string]uintptr{}
		for _, f := range sherpaFuncs {
			p, err := purego.Dlsym(h, f)
			if err != nil || p == 0 {
				sherpa.err = fmt.Errorf("%s has no %s", RuntimeDLLs[len(RuntimeDLLs)-1], f)
				return
			}
			sherpa.fn[f] = p
		}
		purego.RegisterFunc(&vadCreate, sherpa.fn["SherpaOnnxCreateVoiceActivityDetector"])
	})
	return sherpa.err
}

// call calls a function of the C API. Like purego.SyscallN it is go:uintptrescapes: what a uintptr(unsafe.Pointer(…))
// argument points to is moved to the heap, where a growing stack can't move it during the call.
//
//go:uintptrescapes
func call(name string, args ...uintptr) uintptr {
	r, _, _ := purego.SyscallN(sherpa.fn[name], args...)
	return r
}

func cstr(s string) (*byte, error) { return syscall.BytePtrFromString(s) }

// createVAD is SherpaOnnxCreateVoiceActivityDetector(config, buffer_size_in_seconds).
func createVAD(cfg unsafe.Pointer, seconds float32) uintptr { return vadCreate(cfg, seconds) }
