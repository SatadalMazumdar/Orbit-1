// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package edge

// Orbit's own manual probe: the real PrintToPdf in a window that is never shown (no WS_VISIBLE, a tool window that
// can't be activated: no taskbar button, no focus). It needs the WebView2 Runtime, so it only runs when asked:
//
//	GOOS=windows go test -c -o webview2-probe.test.exe ./internal/webview2/edge
//	ORBIT_PDF_PAGE=C:\…\note.html ORBIT_PDF_OUT=C:\…\note.pdf webview2-probe.test.exe -test.run TestProbePrintToPdf -test.v
//
// ORBIT_PDF_NOSIZES=1 leaves page size and margins to WebView2 and the page's CSS, as on arm64.

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestProbePrintToPdf(t *testing.T) {
	page, out := os.Getenv("ORBIT_PDF_PAGE"), os.Getenv("ORBIT_PDF_OUT")
	if page == "" || out == "" {
		t.Skip("set ORBIT_PDF_PAGE and ORBIT_PDF_OUT to probe this machine")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		t.Fatalf("CoInitializeEx: %v", err)
	}
	defer windows.CoUninitialize()
	user32 := windows.NewLazySystemDLL("user32.dll")
	cls, _ := windows.UTF16PtrFromString("STATIC")
	const exToolWindow, exNoActivate = 0x80, 0x08000000
	hwnd, _, e := user32.NewProc("CreateWindowExW").Call(exToolWindow|exNoActivate, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 900, 1200, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowEx: %v", e)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)
	peek, translate, dispatch := user32.NewProc("PeekMessageW"), user32.NewProc("TranslateMessage"), user32.NewProc("DispatchMessageW")
	pump := func(until func() bool, d time.Duration) bool {
		end := time.Now().Add(d)
		var m [48]byte
		for time.Now().Before(end) {
			if until() {
				return true
			}
			if r, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r != 0 { // PM_REMOVE
				translate.Call(uintptr(unsafe.Pointer(&m)))
				dispatch.Call(uintptr(unsafe.Pointer(&m)))
			} else {
				time.Sleep(5 * time.Millisecond)
			}
		}
		return until()
	}

	c := NewChromium()
	c.DataPath = filepath.Join(os.TempDir(), "orbit-pdf-probe")
	defer os.RemoveAll(c.DataPath)
	if !c.Embed(hwnd) {
		t.Fatal("Embed failed")
	}
	defer c.controller.vtbl.Close.Call(uintptr(unsafe.Pointer(c.controller)))
	loaded := false
	c.NavigationCompletedCallback = func(*ICoreWebView2, *ICoreWebView2NavigationCompletedEventArgs) { loaded = true }
	c.Navigate((&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(page)}).String())
	if !pump(func() bool { return loaded }, 30*time.Second) {
		t.Fatal("page not loaded")
	}
	pump(func() bool { return false }, time.Second) // fonts and layout settle
	var res error
	finished := false
	start := time.Now()
	s := PdfSettings{PageWidth: 210 / 25.4, PageHeight: 297 / 25.4, MarginTop: 18 / 25.4, MarginBottom: 18 / 25.4, MarginLeft: 16 / 25.4, MarginRight: 16 / 25.4, Backgrounds: true}
	if os.Getenv("ORBIT_PDF_NOSIZES") == "1" { // what arm64 gets: no sizes passed (floatArgs), the page's @page only
		s = PdfSettings{Backgrounds: true}
	}
	if err := c.PrintToPdf(out, s, func(err error) { res, finished = err, true }); err != nil {
		t.Fatalf("PrintToPdf: %v", err)
	}
	if !pump(func() bool { return finished }, 60*time.Second) {
		t.Fatal("PrintToPdf never finished")
	}
	if res != nil {
		t.Fatalf("PrintToPdf: %v", res)
	}
	fi, err := os.Stat(out)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("no PDF: %v", err)
	}
	t.Logf("PDF %d bytes in %v", fi.Size(), time.Since(start).Round(time.Millisecond))
}
