// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package edge

// Orbit's own test: PrintToPdf against fake COM objects (Go callbacks in the vtable slots), so the call itself is
// checked without a WebView2.

import (
	"math"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

type fakePrint struct {
	path     string
	settings uintptr
	handler  *pdfDone
	hr       uintptr
	puts     map[string]float64
	flags    map[string]uintptr
	released int
}

var fake *fakePrint // the fake objects' callbacks act on this

type fakeObj[V any] struct{ vtbl *V }

var fakes = func() (wv7 *ICoreWebView2_7, env6 *ICoreWebView2Environment6, ps *ICoreWebView2PrintSettings) {
	put := func(name string) ComProc {
		return NewComProc(func(this, v uintptr) uintptr { fake.puts[name] = math.Float64frombits(uint64(v)); return 0 })
	}
	flag := func(name string) ComProc {
		return NewComProc(func(this, v uintptr) uintptr { fake.flags[name] = v; return 0 })
	}
	psv := &iCoreWebView2PrintSettingsVtbl{}
	psv.Release = NewComProc(func(this uintptr) uintptr { fake.released++; return 0 })
	psv.PutPageWidth, psv.PutPageHeight = put("w"), put("h")
	psv.PutMarginTop, psv.PutMarginBottom, psv.PutMarginLeft, psv.PutMarginRight = put("t"), put("b"), put("l"), put("r")
	psv.PutShouldPrintBackgrounds, psv.PutShouldPrintHeaderAndFooter = flag("bg"), flag("hf")
	ps = (*ICoreWebView2PrintSettings)(unsafe.Pointer(&fakeObj[iCoreWebView2PrintSettingsVtbl]{psv}))

	ev := &iCoreWebView2Environment6Vtbl{}
	ev.CreatePrintSettings = NewComProc(func(this uintptr, out **ICoreWebView2PrintSettings) uintptr { *out = ps; return 0 })
	env6 = (*ICoreWebView2Environment6)(unsafe.Pointer(&fakeObj[iCoreWebView2Environment6Vtbl]{ev}))

	wv := &iCoreWebView2_7Vtbl{}
	wv.PrintToPdf = NewComProc(func(this uintptr, path *uint16, settings uintptr, h *pdfDone) uintptr {
		fake.path, fake.settings, fake.handler = windows.UTF16PtrToString(path), settings, h
		return fake.hr
	})
	wv7 = (*ICoreWebView2_7)(unsafe.Pointer(&fakeObj[iCoreWebView2_7Vtbl]{wv}))
	return
}

func TestPrintToPdfCall(t *testing.T) {
	wv7, env6, ps := fakes()
	fake = &fakePrint{puts: map[string]float64{}, flags: map[string]uintptr{}}
	var got []error
	s := PdfSettings{PageWidth: 8.27, PageHeight: 11.69, MarginTop: 0.5, MarginBottom: 0.5, MarginLeft: 0.6, MarginRight: 0.6, Backgrounds: true}
	if err := printToPdf(wv7, env6, `C:\Users\x\Downloads\~orbit.tmp`, s, func(err error) { got = append(got, err) }); err != nil {
		t.Fatal(err)
	}
	if fake.path != `C:\Users\x\Downloads\~orbit.tmp` || fake.settings != uintptr(unsafe.Pointer(ps)) || fake.handler == nil {
		t.Fatalf("call %+v", fake)
	}
	if floatArgs && (fake.puts["w"] != 8.27 || fake.puts["h"] != 11.69 || fake.puts["l"] != 0.6 || fake.puts["t"] != 0.5) {
		t.Fatalf("sizes %v", fake.puts)
	}
	if fake.flags["bg"] != 1 || fake.flags["hf"] != 0 || fake.released != 1 {
		t.Fatalf("flags %v released %d", fake.flags, fake.released)
	}
	// WebView2 calls the handler on the window thread when it is done: once
	invoke := func(hr, ok uintptr) { fake.handler.vtbl.Invoke.Call(uintptr(unsafe.Pointer(fake.handler)), hr, ok) }
	invoke(0, 1)
	invoke(0, 1)
	if len(got) != 1 || got[0] != nil {
		t.Fatalf("done %v", got)
	}
	// a failure reported to the handler
	got = nil
	printToPdf(wv7, env6, `C:\x.pdf`, s, func(err error) { got = append(got, err) })
	invoke(0x80070005, 0) // E_ACCESSDENIED
	if len(got) != 1 || got[0] == nil {
		t.Fatalf("failure not passed on: %v", got)
	}
	got = nil
	printToPdf(wv7, env6, `C:\x.pdf`, s, func(err error) { got = append(got, err) })
	invoke(0, 0) // S_OK but not written
	if len(got) != 1 || got[0] == nil {
		t.Fatalf("not written not passed on: %v", got)
	}
	// the call itself refused: an error at once, the handler forgotten
	fake.hr = 0x80004005
	n := len(pdfHandlers.m)
	if err := printToPdf(wv7, env6, `C:\x.pdf`, s, func(error) { t.Fatal("done called") }); err == nil {
		t.Fatal("refused call not reported")
	}
	if len(pdfHandlers.m) != n {
		t.Fatal("handler kept after a refused call")
	}
	// no print settings (older runtime): WebView2's defaults
	fake.hr = 0
	if err := printToPdf(wv7, nil, `C:\x.pdf`, s, func(error) {}); err != nil || fake.settings != 0 {
		t.Fatalf("without settings: %v %x", err, fake.settings)
	}
}
