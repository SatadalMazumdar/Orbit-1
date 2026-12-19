// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin && !linux

package platform

// ClipboardFiles is Windows, macOS and Linux only (PROTOCOL 20.7).
func ClipboardFiles() ([]string, error) { return nil, ErrUnsupported }

// SetClipboardFiles is Windows, macOS and Linux only.
func SetClipboardFiles(paths []string) error { return ErrUnsupported }
