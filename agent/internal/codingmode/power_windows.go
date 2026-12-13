// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package codingmode

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"orbit/internal/powersave"
)

// The power plan through powersave's per-user powrprof calls (no admin; some OEM or policy-locked plans refuse the
// processor settings: ErrAccessDenied).
func init() {
	sysPower = Power{ActiveScheme: powersave.ActiveScheme, Read: powersave.ReadValue, Write: writeValue, Apply: powersave.ApplyScheme}
}

func writeValue(scheme, sub, setting string, ac bool, v uint32) error {
	err := powersave.WriteValue(scheme, sub, setting, ac, v)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return fmt.Errorf("%w: %v", ErrAccessDenied, err)
	}
	return err
}
