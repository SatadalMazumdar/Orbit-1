// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

import (
	"context"
	"time"
)

// BLERSSI: Windows only so far (ble_windows.go).
func BLERSSI(ctx context.Context, d time.Duration) (map[string][]int, error) {
	return nil, ErrUnsupported
}
