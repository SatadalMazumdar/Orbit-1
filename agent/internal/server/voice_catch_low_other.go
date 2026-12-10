// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package server

// catchLow runs f. A Mac has no per-thread priority Orbit sets without cgo: there the gate alone keeps the live
// reader first (voice_catch_side.go).
func catchLow(f func()) { f() }
