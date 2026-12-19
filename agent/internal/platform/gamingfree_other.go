// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

// FreeHiddenWebViews: only Windows frees its hidden web views at once in gaming mode; elsewhere they go after their
// idle time as always.
func FreeHiddenWebViews() {}

// TrimMemory: nothing beyond what the Go runtime gives back (debug.FreeOSMemory, called by the server).
func TrimMemory() {}

// SuspendHiddenWebViews: only Windows pauses the Orbit window's web view while it is minimised (Orbit power saver);
// macOS's WKWebView and Linux's WebKitGTK throttle a hidden window's page by themselves.
func SuspendHiddenWebViews(bool) {}
