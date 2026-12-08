// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import "errors"

// ErrNoWindowPDF: no Orbit window here that saves a page as a PDF by itself (PrintWindowPDF); the page prints
// itself instead (window.print()).
var ErrNoWindowPDF = errors.New("no window to make the PDF")
