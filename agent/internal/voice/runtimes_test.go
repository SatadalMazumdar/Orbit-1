// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"os"
	"path/filepath"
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
		{"linux", "amd64", linuxX64Runtime, linuxSO},
		{"linux", "arm64", linuxArmRuntime, linuxSO},
		{"freebsd", "amd64", winRuntime, winDLLs},
	} {
		p, libs := runtimeFor(c.goos, c.goarch)
		if p.name != c.want.name || !slices.Equal(libs, c.libs) {
			t.Errorf("%s/%s: %s %v", c.goos, c.goarch, p.name, libs)
		}
		if len(p.sha256) != 64 || p.size <= 0 || p.url == "" {
			t.Errorf("%s/%s: incomplete package %+v", c.goos, c.goarch, p)
		}
		// ONNX Runtime is loaded before the C API that needs it
		if !slices.Contains([]string{"sherpa-onnx-c-api.dll", "libsherpa-onnx-c-api.dylib", "libsherpa-onnx-c-api.so"},
			libs[len(libs)-1]) {
			t.Errorf("%s/%s: the C API isn't loaded last: %v", c.goos, c.goarch, libs)
		}
	}
	// each runtime has a folder of its own: a Mac's never overwrites another's
	names := map[string]bool{}
	for _, p := range []pkg{winRuntime, macArmRuntime, macIntelRuntime, linuxX64Runtime, linuxArmRuntime} {
		names[p.name] = true
	}
	if len(names) != 5 {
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

func TestLinuxRuntimeKeep(t *testing.T) {
	// the archives' layout (sherpa-onnx-v2.0.3-linux-x64-shared-lib.tar.bz2, linux-aarch64-shared-cpu-lib)
	for _, root := range []string{"sherpa-onnx-v2.0.3-linux-x64-shared-lib/lib/", "sherpa-onnx-v2.0.3-linux-aarch64-shared-cpu-lib/lib/"} {
		for name, want := range map[string]string{
			root + "libsherpa-onnx-c-api.so":   "libsherpa-onnx-c-api.so",
			root + "libonnxruntime.so":         "libonnxruntime.so",
			root + "libsherpa-onnx-cxx-api.so": "",
			"x/bin/libonnxruntime.so":          "",
		} {
			for _, p := range []pkg{linuxX64Runtime, linuxArmRuntime} {
				if got := p.keep(name); got != want {
					t.Errorf("%s keep(%q) = %q, want %q", p.name, name, got, want)
				}
			}
		}
	}
}

func TestPackagedIn(t *testing.T) {
	dir := t.TempDir()
	libs := []string{"liba.so", "libb.so"}
	if got := packagedIn(dir, libs); got != "" {
		t.Errorf("empty folder: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "liba.so"), nil, 0o644)
	if got := packagedIn(dir, libs); got != "" {
		t.Errorf("one of two: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "libb.so"), nil, 0o644)
	if got := packagedIn(dir, libs); got != dir {
		t.Errorf("both: %q, want %q", got, dir)
	}
}
