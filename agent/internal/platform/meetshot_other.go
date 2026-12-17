// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin

package platform

import (
	"errors"
	"image"
)

// ErrWindowMinimized: the window is minimised (nothing is captured).
var ErrWindowMinimized = errors.New("the window is minimised")

func WindowProcess(id uint64) (pid uint32, exe string) { return 0, "" }
func CaptureWindow(id uint64) (*image.RGBA, error)     { return nil, ErrUnsupported }
func CaptureScreen(id uint64) (*image.RGBA, error)     { return nil, ErrUnsupported }
