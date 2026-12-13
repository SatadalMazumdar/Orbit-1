// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin && !linux

package platform

// WakeDisplay is not available here.
func WakeDisplay() error { return ErrUnsupported }
