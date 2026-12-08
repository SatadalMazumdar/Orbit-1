// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

// PrintWindowPDF: only Orbit's window on Windows (WebView2) saves a PDF by itself.
func PrintWindowPDF(path string) error { return ErrNoWindowPDF }

// PDFFolder: where PrintWindowPDF's files go; none here.
func PDFFolder() string { return "" }
