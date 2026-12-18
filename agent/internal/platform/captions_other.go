// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

import "errors"

// Live captions are read through Windows' UI Automation (captions_windows.go); other systems have none to read.

// ErrNoCaptions: no caption source is showing captions.
var ErrNoCaptions = errors.New("no live captions are showing")

// CaptionsSupported: this build can read live captions.
func CaptionsSupported() bool { return false }

// LiveCaptionsInstalled: Windows has Live Captions.
func LiveCaptionsInstalled() bool { return false }

// LiveCaptionsRunning: Live Captions is open.
func LiveCaptionsRunning() bool { return false }

// StartLiveCaptions opens Windows' Live Captions.
func StartLiveCaptions(tuck bool) error { return ErrUnsupported }

// TuckLiveCaptions minimises Live Captions' window.
func TuckLiveCaptions() {}

// ReadCaptions is the caption text showing now.
func ReadCaptions(prefer string) (text, source string, err error) { return "", "", ErrNoCaptions }
