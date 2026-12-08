// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"slices"
	"testing"
)

func TestRuntimeFor(t *testing.T) {
	for _, c := range []struct {
		goos, goarch string
		want         pkg
		libs         []string
	}{
		{"windows", "amd64", winRuntime, winDLLs},
		{"darwin", "arm64", macArmRuntime, macDylib},
		{"darwin", "amd64", macIntelRuntime, macDylib},
		{"linux", "amd64", winRuntime, winDLLs},
	} {
		p, libs := runtimeFor(c.goos, c.goarch)
		if p.name != c.want.name || !slices.Equal(libs, c.libs) {
			t.Errorf("%s/%s: %s %v", c.goos, c.goarch, p.name, libs)
		}
		if len(p.sha256) != 64 || p.size <= 0 || p.url == "" {
			t.Errorf("%s/%s: incomplete package %+v", c.goos, c.goarch, p)
		}
		// ONNX Runtime is loaded before the C API that needs it
		if libs[len(libs)-1] != "sherpa-onnx-c-api.dll" && libs[len(libs)-1] != "libsherpa-onnx-c-api.dylib" {
			t.Errorf("%s/%s: the C API isn't loaded last: %v", c.goos, c.goarch, libs)
		}
	}
	// each runtime has a folder of its own: a Mac's never overwrites another's
	if winRuntime.name == macArmRuntime.name || macArmRuntime.name == macIntelRuntime.name {
		t.Error("runtimes share a folder")
	}
}

func TestMacRuntimeKeep(t *testing.T) {
	// the archive's layout (sherpa-onnx-v2.0.3-osx-arm64-shared-lib.tar.bz2, also x64)
	root := "sherpa-onnx-v2.0.3-osx-arm64-shared-lib/lib/"
	for name, want := range map[string]string{
		root + "libsherpa-onnx-c-api.dylib":   "libsherpa-onnx-c-api.dylib",
		root + "libonnxruntime.dylib":         "libonnxruntime.dylib",
		root + "libsherpa-onnx-cxx-api.dylib": "",
		"x/bin/libonnxruntime.dylib":          "",
		root + "onnxruntime.dll":              "",
	} {
		for _, p := range []pkg{macArmRuntime, macIntelRuntime} {
			if got := p.keep(name); got != want {
				t.Errorf("%s keep(%q) = %q, want %q", p.name, name, got, want)
			}
		}
	}
}
