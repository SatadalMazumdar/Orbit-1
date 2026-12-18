// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Captions for the music screen (PROTOCOL 58.2), read through UI Automation from what Windows or a browser already
// shows: Windows 11 Live Captions (LiveCaptions.exe: the text of its CaptionsTextBlock), else Chrome's or Edge's Live
// Caption bubble (the longest text in a Chrome_WidgetWin_1 window whose name says Live Caption). One goroutine owns
// the COM objects on its own thread; ReadCaptions asks it. The text is handed on and never kept.
//
// Live Captions' window doesn't answer FindWindow (it lives in its own z-order band); EnumWindows lists it.
// Minimised, it still captions and its text still updates (checked on 26H2), so Orbit can keep it out of the way.

const (
	liveCaptionsClass = "LiveCaptionsDesktopWindow"
	liveCaptionsText  = "CaptionsTextBlock"
	uiaAutomationID   = 30011 // UIA_AutomationIdPropertyId
	uiaControlType    = 30003 // UIA_ControlTypePropertyId
	uiaTextControl    = 50020 // UIA_TextControlTypeId
	treeScopeDesc     = 4     // TreeScope_Descendants
	vtBSTR            = 8
	vtI4              = 3
	swMinimizeCap     = 6

	// IUIAutomation slots
	slotUIAElementFromHandle = 6
	slotUIACreatePropCond    = 23
	// IUIAutomationElement slots
	slotElFindFirst      = 5
	slotElFindAll        = 6
	slotElCurrentName    = 23
	slotElCurrentProcess = 20
	// IUIAutomationElementArray slots
	slotArrLength     = 3
	slotArrGetElement = 4
)

var (
	clsidCUIAutomation = windows.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	iidIUIAutomation   = windows.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}

	capOleaut           = windows.NewLazySystemDLL("oleaut32.dll")
	procSysAllocString  = capOleaut.NewProc("SysAllocString")
	procSysFreeString   = capOleaut.NewProc("SysFreeString")
	procSysStringLen    = capOleaut.NewProc("SysStringLen")
	procVariantClearCap = capOleaut.NewProc("VariantClear")
)

// comVariant is a VARIANT (24 bytes on 64-bit Windows); a by-value VARIANT argument is passed as its address there.
type comVariant struct {
	vt       uint16
	_        [3]uint16
	val      uintptr
	reserved uintptr
}

// ErrNoCaptions: no caption source is showing captions.
var ErrNoCaptions = errors.New("no live captions are showing")

// CaptionsSupported: this build can read live captions.
func CaptionsSupported() bool { return true }

// LiveCaptionsInstalled: Windows has Live Captions (Windows 11 22H2 and later).
func LiveCaptionsInstalled() bool {
	_, err := os.Stat(liveCaptionsExe())
	return err == nil
}

func liveCaptionsExe() string {
	return filepath.Join(os.Getenv("WINDIR"), "System32", "LiveCaptions.exe")
}

// liveCaptionsWindow is Live Captions' window (0 none).
func liveCaptionsWindow() uintptr {
	wins, _ := topWindows()
	for _, h := range wins {
		if windowClass(h) == liveCaptionsClass {
			return h
		}
	}
	return 0
}

// LiveCaptionsRunning: Live Captions is open.
func LiveCaptionsRunning() bool { return liveCaptionsWindow() != 0 }

// StartLiveCaptions opens Live Captions (as Win+Ctrl+L does) and, with tuck, minimises its window once it shows: it
// keeps captioning minimised. A running one is only tucked away.
func StartLiveCaptions(tuck bool) error {
	if !LiveCaptionsInstalled() {
		return errors.New("Live Captions needs Windows 11 22H2 or later")
	}
	if h := liveCaptionsWindow(); h != 0 {
		if tuck {
			procShowWindow.Call(h, swMinimizeCap)
		}
		return nil
	}
	if err := shellOpen(liveCaptionsExe(), ""); err != nil {
		return err
	}
	if tuck {
		go func() {
			for i := 0; i < 40; i++ { // up to 10 s for its window
				time.Sleep(250 * time.Millisecond)
				if h := liveCaptionsWindow(); h != 0 {
					time.Sleep(time.Second) // let it settle, or it restores itself
					procShowWindow.Call(h, swMinimizeCap)
					return
				}
			}
		}()
	}
	return nil
}

// TuckLiveCaptions minimises Live Captions' window if it's open.
func TuckLiveCaptions() {
	if h := liveCaptionsWindow(); h != 0 {
		procShowWindow.Call(h, swMinimizeCap)
	}
}

// ReadCaptions is the caption text showing now and where it came from ("browser" or "livecaptions").
// prefer: "" (a browser's Live Caption first, then Windows Live Captions), "browser" or "livecaptions" (only that
// one). A source that is open but shows no words gives way to the next. ErrNoCaptions when none shows.
func ReadCaptions(prefer string) (text, source string, err error) {
	r := capReader()
	reply := make(chan capReply, 1)
	select {
	case r.req <- capReq{prefer: prefer, reply: reply}:
	case <-time.After(2 * time.Second):
		return "", "", errors.New("captions: the reader is busy")
	}
	select {
	case rep := <-reply:
		return rep.text, rep.source, rep.err
	case <-time.After(3 * time.Second):
		return "", "", errors.New("captions: UI Automation didn't answer")
	}
}

type capReply struct {
	text, source string
	err          error
}

type capReq struct {
	prefer string
	reply  chan capReply
}

type captionReader struct {
	req     chan capReq
	bubble  uintptr   // the browser's Live Caption window last found
	scanned time.Time // when the windows were last searched for one
}

// browserRescan is how often the windows are searched again for a browser's Live Caption bubble when none is known.
const browserRescan = 1500 * time.Millisecond

var capReader = sync.OnceValue(func() *captionReader {
	r := &captionReader{req: make(chan capReq)}
	go r.run()
	return r
})

// run owns the UI Automation objects on one locked thread for the process's life (about 1 MB idle).
func (r *captionReader) run() {
	runtime.LockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && err != syscall_S_FALSE {
		for q := range r.req {
			q.reply <- capReply{err: err}
		}
		return
	}
	uia, err := coCreate(&clsidCUIAutomation, &iidIUIAutomation)
	if err != nil || uia == nil {
		for q := range r.req {
			q.reply <- capReply{err: errors.Join(errors.New("UI Automation"), err)}
		}
		return
	}
	idCond, _ := uiaStringCondition(uia, uiaAutomationID, liveCaptionsText)
	textCond, _ := uiaIntCondition(uia, uiaControlType, uiaTextControl)
	browser := func() capReply {
		h := r.browserWindow(uia)
		if h == 0 || textCond == nil {
			return capReply{err: ErrNoCaptions}
		}
		text, err := uiaLongestText(uia, h, textCond)
		if err != nil {
			r.bubble = 0 // closed or changed: search again
		}
		return capReply{text: text, source: "browser", err: err}
	}
	windows := func() capReply {
		h := liveCaptionsWindow()
		if h == 0 || idCond == nil {
			return capReply{err: ErrNoCaptions}
		}
		text, err := uiaFindName(uia, h, idCond)
		return capReply{text: text, source: "livecaptions", err: err}
	}
	for q := range r.req {
		var rep capReply
		switch q.prefer {
		case "browser":
			rep = browser()
		case "livecaptions":
			rep = windows()
		default:
			if rep = browser(); rep.err != nil || strings.TrimSpace(rep.text) == "" {
				rep = windows()
			}
		}
		if rep.err == nil && strings.TrimSpace(rep.text) == "" {
			rep.err = ErrNoCaptions
		}
		q.reply <- rep
	}
}

// browserWindow is the browser's Live Caption window, kept between reads; the windows are searched again at most
// every browserRescan while none is known.
func (r *captionReader) browserWindow(uia unsafe.Pointer) uintptr {
	if r.bubble != 0 {
		if ok, _, _ := procIsWindow.Call(r.bubble); ok != 0 {
			return r.bubble
		}
		r.bubble = 0
	}
	if time.Since(r.scanned) < browserRescan {
		return 0
	}
	r.scanned = time.Now()
	r.bubble = browserCaptionWindow(uia)
	return r.bubble
}

const syscall_S_FALSE = windows.Errno(1)

func uiaStringCondition(uia unsafe.Pointer, prop int, val string) (unsafe.Pointer, error) {
	b, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(wstr(val))))
	v := comVariant{vt: vtBSTR, val: b}
	var cond unsafe.Pointer
	hr := comCall(uia, slotUIACreatePropCond, uintptr(prop), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&cond)))
	procVariantClearCap.Call(uintptr(unsafe.Pointer(&v)))
	return cond, hrErr("CreatePropertyCondition", hr)
}

func uiaIntCondition(uia unsafe.Pointer, prop, val int) (unsafe.Pointer, error) {
	v := comVariant{vt: vtI4, val: uintptr(uint32(val))}
	var cond unsafe.Pointer
	hr := comCall(uia, slotUIACreatePropCond, uintptr(prop), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&cond)))
	return cond, hrErr("CreatePropertyCondition", hr)
}

func uiaElement(uia unsafe.Pointer, hwnd uintptr) (unsafe.Pointer, error) {
	var el unsafe.Pointer
	if err := hrErr("ElementFromHandle", comCall(uia, slotUIAElementFromHandle, hwnd, uintptr(unsafe.Pointer(&el)))); err != nil {
		return nil, err
	}
	if el == nil {
		return nil, errors.New("ElementFromHandle: nil")
	}
	return el, nil
}

func uiaName(el unsafe.Pointer) string {
	var b *uint16
	if int32(comCall(el, slotElCurrentName, uintptr(unsafe.Pointer(&b)))) < 0 || b == nil {
		return ""
	}
	defer procSysFreeString.Call(uintptr(unsafe.Pointer(b)))
	n, _, _ := procSysStringLen.Call(uintptr(unsafe.Pointer(b)))
	return windows.UTF16ToString(unsafe.Slice(b, n))
}

// uiaFindName is the name of the first element under hwnd that matches cond.
func uiaFindName(uia unsafe.Pointer, hwnd uintptr, cond unsafe.Pointer) (string, error) {
	el, err := uiaElement(uia, hwnd)
	if err != nil {
		return "", err
	}
	defer comCall(el, 2)
	var found unsafe.Pointer
	if err := hrErr("FindFirst", comCall(el, slotElFindFirst, treeScopeDesc, uintptr(cond), uintptr(unsafe.Pointer(&found)))); err != nil {
		return "", err
	}
	if found == nil {
		return "", ErrNoCaptions // Live Captions is open but not captioning yet
	}
	defer comCall(found, 2)
	return uiaName(found), nil
}

// uiaLongestText is the longest name of the text elements under hwnd.
func uiaLongestText(uia unsafe.Pointer, hwnd uintptr, cond unsafe.Pointer) (string, error) {
	el, err := uiaElement(uia, hwnd)
	if err != nil {
		return "", err
	}
	defer comCall(el, 2)
	var arr unsafe.Pointer
	if err := hrErr("FindAll", comCall(el, slotElFindAll, treeScopeDesc, uintptr(cond), uintptr(unsafe.Pointer(&arr)))); err != nil {
		return "", err
	}
	if arr == nil {
		return "", ErrNoCaptions
	}
	defer comCall(arr, 2)
	var n int32
	comCall(arr, slotArrLength, uintptr(unsafe.Pointer(&n)))
	best := ""
	for i := int32(0); i < n && i < 64; i++ {
		var e unsafe.Pointer
		if int32(comCall(arr, slotArrGetElement, uintptr(i), uintptr(unsafe.Pointer(&e)))) < 0 || e == nil {
			continue
		}
		if s := uiaName(e); len(s) > len(best) && !bubbleChrome(s) {
			best = s
		}
		comCall(e, 2)
	}
	if best == "" {
		return "", ErrNoCaptions
	}
	return best, nil
}

// bubbleChrome: a label of the bubble itself (its "Live Caption" title, a language), not caption words.
func bubbleChrome(s string) bool {
	l := strings.ToLower(strings.TrimSpace(s))
	return len(l) < 40 && (strings.Contains(l, "live caption") || !strings.Contains(l, " "))
}

// browserCaptionWindow is a Chrome or Edge window showing the Live Caption bubble (0 none): a Chrome_WidgetWin_1
// window of chrome.exe or msedge.exe whose UI Automation name has "Live Caption" in it. Best effort: Chrome names
// it so in English; other languages aren't found.
func browserCaptionWindow(uia unsafe.Pointer) uintptr {
	wins, _ := topWindows()
	for _, h := range wins {
		if windowClass(h) != "Chrome_WidgetWin_1" {
			continue
		}
		exe := strings.ToLower(filepath.Base(processPath(windowPID(h))))
		if exe != "chrome.exe" && exe != "msedge.exe" {
			continue
		}
		if t := strings.ToLower(WindowTitle(uint64(h))); t != "" && !strings.Contains(t, "live caption") {
			continue // a browser window with a page title
		}
		el, err := uiaElement(uia, h)
		if err != nil {
			continue
		}
		name := strings.ToLower(uiaName(el))
		comCall(el, 2)
		if strings.Contains(name, "live caption") {
			return h
		}
	}
	return 0
}
