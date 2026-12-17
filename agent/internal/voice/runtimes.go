// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
)

// The runtime for this computer (install.go): sherpa-onnx 2.0.3's shared C API with ONNX Runtime, the build with
// speech generation. Windows gets the x64 DLLs; a Mac the dylibs for its processor (each archive holds one
// architecture, so a Mac downloads only its own: about 9 MB on Apple silicon, 10 MB on Intel); Linux the .so files
// for x86-64 or arm64, which the .deb carries (PackagedRuntime) so they are downloaded only by a build without them.
// The models are the same files on all.

var (
	winDLLs  = []string{"onnxruntime.dll", "sherpa-onnx-c-api.dll"}
	macDylib = []string{"libonnxruntime.dylib", "libsherpa-onnx-c-api.dylib"}
	linuxSO  = []string{"libonnxruntime.so", "libsherpa-onnx-c-api.so"}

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
	// Linux: the same archives packaging/linux/build-deb.sh puts in the .deb (its SHA-256s match these).
	linuxX64Runtime = pkg{
		name:   "sherpa-onnx-2.0.3-linux-x64",
		url:    releases + "v2.0.3/sherpa-onnx-v2.0.3-linux-x64-shared-lib.tar.bz2",
		sha256: "898e710a00ae0ed64e82d8696f65e40969e18c65e664b41fa80c52c4d865bd33",
		size:   10_072_252,
		keep:   keepLibs(linuxSO),
	}
	linuxArmRuntime = pkg{
		name:   "sherpa-onnx-2.0.3-linux-arm64",
		url:    releases + "v2.0.3/sherpa-onnx-v2.0.3-linux-aarch64-shared-cpu-lib.tar.bz2",
		sha256: "e67c22b1d06a20cd5e1577d14be2d80d9be7cf555dc0732b9af3dbc37843a5dc",
		size:   12_796_603,
		keep:   keepLibs(linuxSO),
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
	case goos == "linux" && goarch == "arm64":
		return linuxArmRuntime, linuxSO
	case goos == "linux":
		return linuxX64Runtime, linuxSO
	}
	return winRuntime, winDLLs
}

// RuntimeDLLs are the runtime's libraries in load order (dependencies first): DLLs on Windows, dylibs on a Mac, .so
// files on Linux.
var runtimePkg, RuntimeDLLs = runtimeFor(runtime.GOOS, runtime.GOARCH)

// packagedDir is where the Linux packages put the runtime, relative to the program (/usr/bin/orbit →
// /usr/lib/orbit/sherpa-onnx; the AppImage has the same layout under its usr/).
const packagedDir = "../lib/orbit/sherpa-onnx"

// PackagedRuntime is the folder of a runtime that came with Orbit's package (all of RuntimeDLLs in it), "" when there
// is none: then the runtime is downloaded like the models. Only Linux packages carry one.
var PackagedRuntime = func() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return packagedIn(filepath.Join(filepath.Dir(exe), packagedDir), RuntimeDLLs)
}()

// packagedIn is dir when every one of libs is a file in it, else "".
func packagedIn(dir string, libs []string) string {
	for _, l := range libs {
		if fi, err := os.Stat(filepath.Join(dir, l)); err != nil || !fi.Mode().IsRegular() {
			return ""
		}
	}
	return filepath.Clean(dir)
}
