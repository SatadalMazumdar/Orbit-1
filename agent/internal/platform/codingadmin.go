// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "errors"

// ErrCodingAdminDeclined: the user said no to Windows' permission (UAC) prompt for Coding mode's CPU settings.
var ErrCodingAdminDeclined = errors.New("Windows didn't allow it: the permission prompt was declined")
