// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package platform

// ClipboardFiles is Windows and macOS only for now (PROTOCOL 20.7).
func ClipboardFiles() ([]string, error) { return nil, ErrUnsupported }

// SetClipboardFiles is Windows and macOS only for now.
func SetClipboardFiles(paths []string) error { return ErrUnsupported }
