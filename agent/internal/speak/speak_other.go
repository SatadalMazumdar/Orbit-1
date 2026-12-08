// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package speak

const supported = false

func newEngine() (Engine, error)   { return nil, ErrUnsupported }
func listVoices() ([]Voice, error) { return nil, ErrUnsupported }

func openDevice(rate int) (player, error) { return nil, ErrUnsupported }
