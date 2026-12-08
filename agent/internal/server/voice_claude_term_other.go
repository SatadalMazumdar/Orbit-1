// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package server

import "errors"

// claudeTermStart: a terminal opens only on Windows for now (the route says so before it gets here).
func claudeTermStart(string, []string, string) error { return errors.New(chatErrTerm) }
