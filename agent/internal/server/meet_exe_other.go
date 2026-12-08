// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package server

import "os"

// meetSelf is this program as Claude Code starts it for `meeting-mcp`.
func meetSelf() (string, error) { return os.Executable() }
