// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
	"orbit/internal/webview2/edge"
)

// A note's "Download as PDF" in the Orbit window (docs/NOTES.md 1): WebView2's PrintToPdf saves the page as it prints
// (the dashboard's print stylesheet shows only the note), on A4, with no print window.

const wmWindowPDF = 0x8000 + 50 // WM_APP+50: start the waiting pdfRun

// A4 with the print stylesheet's margins (lib/print.css @page), in inches.
var notePdf = edge.PdfSettings{PageWidth: 210 / 25.4, PageHeight: 297 / 25.4, MarginTop: 18 / 25.4, MarginBottom: 18 / 25.4, MarginLeft: 16 / 25.4, MarginRight: 16 / 25.4, Backgrounds: true}

// pdfWait: how long a PDF may take (a long note with many pictures takes a few seconds).
const pdfWait = 90 * time.Second

// pdfRun is one PDF being made.
type pdfRun struct {
	path   string
	done   chan error  // buffered: the window thread never waits on it
	gaveUp atomic.Bool // PrintWindowPDF stopped waiting: a file written later is removed
}

var pdfRuns struct {
	one sync.Mutex // one PDF at a time
	mu  sync.Mutex
	cur *pdfRun // the job wmWindowPDF starts
}

// PrintWindowPDF saves the Orbit window's page as a PDF at path (a full path the caller chose). ErrNoWindowPDF when
// there is no Orbit window to print. One at a time; the window thread does the work.
func PrintWindowPDF(path string) error {
	pdfRuns.one.Lock()
	defer pdfRuns.one.Unlock()
	run := &pdfRun{path: path, done: make(chan error, 1)}
	pdfRuns.mu.Lock()
	pdfRuns.cur = run
	pdfRuns.mu.Unlock()
	defer func() {
		pdfRuns.mu.Lock()
		pdfRuns.cur = nil
		pdfRuns.mu.Unlock()
	}()
	win.Lock()
	hwnd := win.hwnd
	win.Unlock()
	if hwnd == 0 {
		return ErrNoWindowPDF
	}
	if r, _, _ := procPostMessageW.Call(hwnd, wmWindowPDF, 0, 0); r == 0 {
		return ErrNoWindowPDF
	}
	select {
	case err := <-run.done:
		return err
	case <-time.After(pdfWait):
		run.gaveUp.Store(true)
		return errors.New("the PDF took too long")
	}
}

// windowPDF starts the waiting job on the window thread (wmWindowPDF; w nil: the window is going away). WebView2
// calls back on this thread too.
func windowPDF(w *webWindow) {
	pdfRuns.mu.Lock()
	run := pdfRuns.cur
	pdfRuns.cur = nil
	pdfRuns.mu.Unlock()
	if run == nil {
		return
	}
	if w == nil || w.c == nil || w.embedding {
		run.done <- ErrNoWindowPDF
		return
	}
	err := w.c.PrintToPdf(run.path, notePdf, func(err error) {
		if run.gaveUp.Load() {
			os.Remove(run.path)
			return
		}
		run.done <- err
	})
	if err != nil {
		run.done <- err
	}
}

// PDFFolder is the user's Downloads folder (wherever they moved it).
func PDFFolder() string {
	dl, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err != nil || dl == "" {
		dl = filepath.Join(os.Getenv("USERPROFILE"), "Downloads")
	}
	return dl
}
