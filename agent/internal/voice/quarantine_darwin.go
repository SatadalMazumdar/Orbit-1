// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// clearQuarantine drops macOS's quarantine mark from the files in dir: only ever a folder Orbit itself just downloaded,
// checked against its SHA-256 and unpacked (unpack). A quarantined dylib is refused by Gatekeeper when the runtime is
// loaded; nothing else of the Mac's is touched.
func clearQuarantine(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			unix.Removexattr(filepath.Join(dir, e.Name()), "com.apple.quarantine") // ENOATTR when there is none
		}
	}
}
