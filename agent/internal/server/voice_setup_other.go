// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !darwin

package server

// sayPause: no test sample off the Mac (voice setup's test only loads the speech model there).
func sayPause() ([]float32, error) { return nil, errNoSample }
