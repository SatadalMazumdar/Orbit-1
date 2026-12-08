// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"path"
	"runtime"
	"slices"
)

// The runtime for this computer (install.go): sherpa-onnx 2.0.3's shared C API with ONNX Runtime, the build with
// speech generation. Windows gets the x64 DLLs; a Mac the dylibs for its processor (each archive holds one
// architecture, so a Mac downloads only its own: about 9 MB on Apple silicon, 10 MB on Intel). The models are the
// same files on both.

var (
	winDLLs  = []string{"onnxruntime.dll", "sherpa-onnx-c-api.dll"}
	macDylib = []string{"libonnxruntime.dylib", "libsherpa-onnx-c-api.dylib"}

	winRuntime = pkg{
		name:   "sherpa-onnx-2.0.3-tts",
		url:    releases + "v2.0.3/sherpa-onnx-v2.0.3-win-x64-shared-MT-Release-lib.tar.bz2",
		sha256: "61a0b0371b54554c65068f994c83de482e78928fa9d0b7dfb7c35a451595e7fb",
		size:   8_551_938,
		keep:   keepLibs(winDLLs),
	}
	macArmRuntime = pkg{
		name:   "sherpa-onnx-2.0.3-macos-arm64",
		url:    releases + "v2.0.3/sherpa-onnx-v2.0.3-osx-arm64-shared-lib.tar.bz2",
		sha256: "632ea83f617d9995f01a889cc61f19579e64b0964f67e84a3526a94a049d0c70",
		size:   8_997_173,
		keep:   keepLibs(macDylib),
	}
	macIntelRuntime = pkg{
		name:   "sherpa-onnx-2.0.3-macos-x64",
		url:    releases + "v2.0.3/sherpa-onnx-v2.0.3-osx-x64-shared-lib.tar.bz2",
		sha256: "eb9aaf3fcad6d81d38425356dacaaddc507516c8f8b222128d0f473c5199ca2a",
		size:   10_281_635,
		keep:   keepLibs(macDylib),
	}
)

// keepLibs keeps the archive's lib/ files named in libs.
func keepLibs(libs []string) func(string) string {
	return func(name string) string {
		if b := path.Base(name); slices.Contains(libs, b) && path.Base(path.Dir(name)) == "lib" {
			return b
		}
		return ""
	}
}

// runtimeFor is the runtime's package and its libraries in load order (dependencies first) for an OS and processor.
// Other systems get Windows' (never loaded there: Supported is false).
func runtimeFor(goos, goarch string) (pkg, []string) {
	switch {
	case goos == "darwin" && goarch == "arm64":
		return macArmRuntime, macDylib
	case goos == "darwin":
		return macIntelRuntime, macDylib
	}
	return winRuntime, winDLLs
}

// RuntimeDLLs are the runtime's libraries in load order (dependencies first): DLLs on Windows, dylibs on a Mac.
var runtimePkg, RuntimeDLLs = runtimeFor(runtime.GOOS, runtime.GOARCH)
