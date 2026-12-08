// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package voice

import (
	"fmt"
	"math"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The runtime's DLLs on Windows (sherpa.go has what both systems share). On x64 Windows the first four arguments go
// in RCX/RDX/R8/R9 or XMM0-3 by position; Go's syscall copies each integer register into the matching XMM register
// too, so a float32 passed as its bits in the second slot arrives in XMM1 as the API expects.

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

// createVAD is SherpaOnnxCreateVoiceActivityDetector(config, buffer_size_in_seconds).
func createVAD(cfg unsafe.Pointer, seconds float32) uintptr {
	return call("SherpaOnnxCreateVoiceActivityDetector", uintptr(cfg), uintptr(math.Float32bits(seconds)))
}
