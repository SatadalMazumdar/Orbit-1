// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"os"
	"path/filepath"

	"orbit/internal/platform"
)

// meetSelf is this program as Claude Code starts it for `meeting-mcp`: the packaged app through its execution alias
// (its exe under WindowsApps can't be started by path and moves with every update), else this exe.
func meetSelf() (string, error) {
	if platform.Packaged() {
		alias := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "orbit.exe")
		if _, err := os.Lstat(alias); err == nil && filepath.IsAbs(alias) { // an app execution alias is a reparse point
			return alias, nil
		}
	}
	return os.Executable()
}
