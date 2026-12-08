// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package edge

// Orbit's own code (not from go-webview2): ICoreWebView2_7::PrintToPdf, for a note's "Download as PDF". The vtable
// layouts and IIDs are from WebView2.h (Microsoft.Web.WebView2 1.0.2903.40); PrintToPdf needs WebView2 Runtime 97 or
// later, which every supported Windows has.

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iidICoreWebView2_7           = NewGUID("{79C24D83-09A3-45AE-9418-487F32A58740}")
	iidICoreWebView2Environment6 = NewGUID("{E59EE362-ACBD-4857-9A8E-D3644D9459A9}")
)

type iCoreWebView2_7Vtbl struct {
	iCoreWebView2_3Vtbl
	AddFrameCreated                  ComProc // ICoreWebView2_4
	RemoveFrameCreated               ComProc
	AddDownloadStarting              ComProc
	RemoveDownloadStarting           ComProc
	AddClientCertificateRequested    ComProc // ICoreWebView2_5
	RemoveClientCertificateRequested ComProc
	OpenTaskManagerWindow            ComProc // ICoreWebView2_6
	PrintToPdf                       ComProc // ICoreWebView2_7
}

// ICoreWebView2_7 is the web view with PrintToPdf.
type ICoreWebView2_7 struct {
	vtbl *iCoreWebView2_7Vtbl
}

type iCoreWebView2Environment6Vtbl struct {
	iCoreWebView2EnvironmentVtbl
	CreateWebResourceRequest                ComProc // ICoreWebView2Environment2
	CreateCoreWebView2CompositionController ComProc // ICoreWebView2Environment3
	CreateCoreWebView2PointerInfo           ComProc
	GetAutomationProviderForWindow          ComProc // ICoreWebView2Environment4
	AddBrowserProcessExited                 ComProc // ICoreWebView2Environment5
	RemoveBrowserProcessExited              ComProc
	CreatePrintSettings                     ComProc // ICoreWebView2Environment6
}

// ICoreWebView2Environment6 makes print settings.
type ICoreWebView2Environment6 struct {
	vtbl *iCoreWebView2Environment6Vtbl
}

type iCoreWebView2PrintSettingsVtbl struct {
	_IUnknownVtbl
	GetOrientation                ComProc
	PutOrientation                ComProc
	GetScaleFactor                ComProc
	PutScaleFactor                ComProc
	GetPageWidth                  ComProc
	PutPageWidth                  ComProc
	GetPageHeight                 ComProc
	PutPageHeight                 ComProc
	GetMarginTop                  ComProc
	PutMarginTop                  ComProc
	GetMarginBottom               ComProc
	PutMarginBottom               ComProc
	GetMarginLeft                 ComProc
	PutMarginLeft                 ComProc
	GetMarginRight                ComProc
	PutMarginRight                ComProc
	GetShouldPrintBackgrounds     ComProc
	PutShouldPrintBackgrounds     ComProc
	GetShouldPrintSelectionOnly   ComProc
	PutShouldPrintSelectionOnly   ComProc
	GetShouldPrintHeaderAndFooter ComProc
	PutShouldPrintHeaderAndFooter ComProc
	GetHeaderTitle                ComProc
	PutHeaderTitle                ComProc
	GetFooterURI                  ComProc
	PutFooterURI                  ComProc
}

// ICoreWebView2PrintSettings is a page set-up for PrintToPdf.
type ICoreWebView2PrintSettings struct {
	vtbl *iCoreWebView2PrintSettingsVtbl
}

// PdfSettings is the page set-up of a PDF: sizes in inches (0 = WebView2's default). The page's own CSS (@page)
// can still set the margins.
type PdfSettings struct {
	PageWidth, PageHeight                            float64
	MarginTop, MarginBottom, MarginLeft, MarginRight float64
	Backgrounds                                      bool // print background colours and images
}

// ErrPdfUnsupported: the installed WebView2 Runtime has no PrintToPdf.
var ErrPdfUnsupported = errors.New("this version of WebView2 can’t make PDFs")

// floatArgs: whether a double can be passed to a COM method through syscall.SyscallN. On amd64 Go copies the first
// four arguments into XMM0–3 too, as the Windows x64 convention wants for floating point; on arm64 it doesn't, so
// sizes are left to WebView2's defaults and the page's CSS there.
const floatArgs = runtime.GOARCH == "amd64"

// PrintToPdf saves the page as it prints (CSS print media) to path, a full file path, and calls done on the window
// thread when the file is written (nil) or failed. Call it on the window thread, after Embed.
func (e *Chromium) PrintToPdf(path string, s PdfSettings, done func(error)) error {
	if e.webview == nil || e.environment == nil {
		return errors.New("the window isn’t ready")
	}
	var wv7 *ICoreWebView2_7
	e.webview.vtbl.QueryInterface.Call(uintptr(unsafe.Pointer(e.webview)), uintptr(unsafe.Pointer(iidICoreWebView2_7)), uintptr(unsafe.Pointer(&wv7)))
	if wv7 == nil {
		return ErrPdfUnsupported
	}
	defer wv7.vtbl.Release.Call(uintptr(unsafe.Pointer(wv7)))
	var env6 *ICoreWebView2Environment6
	e.environment.vtbl.QueryInterface.Call(uintptr(unsafe.Pointer(e.environment)), uintptr(unsafe.Pointer(iidICoreWebView2Environment6)), uintptr(unsafe.Pointer(&env6)))
	if env6 != nil {
		defer env6.vtbl.Release.Call(uintptr(unsafe.Pointer(env6)))
	}
	return printToPdf(wv7, env6, path, s, done)
}

// printToPdf is PrintToPdf on the interfaces themselves (the tests pass fakes). env6 nil = WebView2's default
// settings.
func printToPdf(wv7 *ICoreWebView2_7, env6 *ICoreWebView2Environment6, path string, s PdfSettings, done func(error)) error {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var ps *ICoreWebView2PrintSettings
	if env6 != nil {
		if hr, _, _ := env6.vtbl.CreatePrintSettings.Call(uintptr(unsafe.Pointer(env6)), uintptr(unsafe.Pointer(&ps))); int32(hr) < 0 {
			ps = nil
		}
	}
	if ps != nil {
		defer ps.vtbl.Release.Call(uintptr(unsafe.Pointer(ps)))
		this := uintptr(unsafe.Pointer(ps))
		if floatArgs {
			for _, f := range []struct {
				put ComProc
				v   float64
			}{{ps.vtbl.PutPageWidth, s.PageWidth}, {ps.vtbl.PutPageHeight, s.PageHeight}, {ps.vtbl.PutMarginTop, s.MarginTop},
				{ps.vtbl.PutMarginBottom, s.MarginBottom}, {ps.vtbl.PutMarginLeft, s.MarginLeft}, {ps.vtbl.PutMarginRight, s.MarginRight}} {
				if f.v > 0 {
					f.put.Call(this, uintptr(math.Float64bits(f.v)))
				}
			}
		}
		ps.vtbl.PutShouldPrintBackgrounds.Call(this, boolArg(s.Backgrounds))
		ps.vtbl.PutShouldPrintHeaderAndFooter.Call(this, 0)
	}
	h := newPdfDone(done)
	hr, _, _ := wv7.vtbl.PrintToPdf.Call(uintptr(unsafe.Pointer(wv7)), uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(ps)), uintptr(unsafe.Pointer(h)))
	if int32(hr) < 0 {
		pdfHandlers.drop(h)
		return fmt.Errorf("PrintToPdf: 0x%08x", uint32(hr))
	}
	return nil
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// ---- ICoreWebView2PrintToPdfCompletedHandler -------------------------------------------------------------------

type pdfDoneVtbl struct {
	_IUnknownVtbl
	Invoke ComProc
}

// pdfDone is the completion handler WebView2 calls once. It stays in pdfHandlers (reachable for the GC) until then.
type pdfDone struct {
	vtbl *pdfDoneVtbl
	done func(error)
}

var pdfHandlers = &handlerSet{m: map[*pdfDone]bool{}}

type handlerSet struct {
	sync.Mutex
	m map[*pdfDone]bool
}

func (s *handlerSet) add(h *pdfDone)  { s.Lock(); s.m[h] = true; s.Unlock() }
func (s *handlerSet) drop(h *pdfDone) { s.Lock(); delete(s.m, h); s.Unlock() }
func (s *handlerSet) take(h *pdfDone) bool {
	s.Lock()
	defer s.Unlock()
	ok := s.m[h]
	delete(s.m, h)
	return ok
}

var pdfDoneFns = sync.OnceValue(func() *pdfDoneVtbl {
	return &pdfDoneVtbl{
		_IUnknownVtbl{
			NewComProc(func(this *pdfDone, riid unsafe.Pointer, out *unsafe.Pointer) uintptr { // QueryInterface: IUnknown and the handler are the same object
				*out = unsafe.Pointer(this)
				return 0
			}),
			NewComProc(func(this *pdfDone) uintptr { return 1 }), // AddRef / Release: the Go side owns it
			NewComProc(func(this *pdfDone) uintptr { return 1 }),
		},
		NewComProc(func(this *pdfDone, errorCode uintptr, ok uintptr) uintptr {
			if !pdfHandlers.take(this) { // called twice: only the first counts
				return 0
			}
			switch {
			case int32(errorCode) < 0:
				this.done(fmt.Errorf("PrintToPdf: 0x%08x", uint32(errorCode)))
			case int32(ok) == 0:
				this.done(errors.New("WebView2 couldn’t write the PDF"))
			default:
				this.done(nil)
			}
			return 0
		}),
	}
})

func newPdfDone(done func(error)) *pdfDone {
	h := &pdfDone{vtbl: pdfDoneFns(), done: done}
	pdfHandlers.add(h)
	return h
}
