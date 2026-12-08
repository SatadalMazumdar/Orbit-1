// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"os"
	"testing"
)

// The install tests' archives hold the Windows runtime's files (rtArchive), so every OS runs them against the
// Windows package; runtimes_test.go checks each OS's own package.
func TestMain(m *testing.M) {
	runtimePkg, RuntimeDLLs = winRuntime, winDLLs
	pkgs = []pkg{runtimePkg, speechPkg, vadPkg}
	naturalPkgs = []pkg{runtimePkg, naturalPkg}
	os.Exit(m.Run())
}
