// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package speak

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SAPI 5 (sapi.dll, part of Windows) through raw COM vtables, as internal/audio does for WASAPI: no cgo, no go-ole.
// Slots are counted from sapi.idl (Windows SDK): IUnknown 0–2; ISpVoice derives from ISpEventSource (10–12), which
// derives from ISpNotifySource (3–9); ISpObjectToken and ISpObjectTokenCategory derive from ISpDataKey (3–14).
//
// The voice object lives on one goroutine locked to its OS thread for the engine's whole life: COM is initialized
// there (the multithreaded apartment: SpVoice is ThreadingModel=Both, and SAPI's own audio thread then never needs
// this thread to pump window messages), every call to it is made there, and the thread ends with it.

const supported = true

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	procLCIDToLocaleName = kernel32.NewProc("LCIDToLocaleName")
	clsidSpVoice         = mustGUID("{96749377-3391-11D2-9EE3-00C04F797396}")
	iidISpVoice          = mustGUID("{6C44DF74-72B9-4992-A1EC-EF996E0422D4}")
	clsidSpTokenCategory = mustGUID("{A910187F-0C7A-45AC-92CC-59EDAFB77B53}")
	iidISpTokenCategory  = mustGUID("{2D3D3845-39AF-4850-BBF9-40B49780011D}")
	spcatVoices          = `HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech\Voices`
	errClosed            = errors.New("speak: the engine is closed")
)

const (
	clsctxInprocServer  = 0x1
	coinitMultithreaded = 0x0
	rpcEChangedMode     = 0x80010106
	sOK                 = 0

	slotRelease = 2
	// ISpVoice
	slotSetOutput     = 13
	slotSetVoice      = 18
	slotSpeak         = 20
	slotGetStatus     = 22
	slotSetRate       = 28
	slotWaitUntilDone = 32
	// ISpDataKey (and so ISpObjectToken, ISpObjectTokenCategory)
	slotGetStringValue = 6
	slotOpenKey        = 9
	// ISpObjectTokenCategory
	slotCatSetID      = 15
	slotCatEnumTokens = 18
	// ISpObjectToken
	slotTokenGetID = 16
	// IEnumSpObjectTokens
	slotEnumNext = 3

	// SPEAKFLAGS
	spfAsync            = 1 << 0
	spfPurgeBeforeSpeak = 1 << 1
	spfIsNotXML         = 1 << 4 // never parse markup: an answer's "<voice …>" or "<rate …>" is read as text
	spfSay              = spfAsync | spfIsNotXML
	spfPurge            = spfAsync | spfPurgeBeforeSpeak
	localeNameMaxLength = 85
)

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}

func hrErr(what string, hr uintptr) error {
	if int32(hr) >= 0 {
		return nil
	}
	return fmt.Errorf("speak: %s: %w (0x%08X)", what, syscall.Errno(hr), uint32(hr))
}

// comCall calls vtable slot method of obj. uintptrescapes keeps the out parameters passed as uintptr alive and in
// place during the call (see audio.comCall).
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, method int, args ...uintptr) uintptr {
	fn := *(*uintptr)(unsafe.Add(*(*unsafe.Pointer)(obj), method*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

func release(obj unsafe.Pointer) {
	if obj != nil {
		comCall(obj, slotRelease)
	}
}

func coTaskString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return s
}

// coInit joins the multithreaded apartment on the current (locked) thread; uninit: CoUninitialize is owed.
func coInit() (uninit bool, err error) {
	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	switch {
	case int32(hr) >= 0:
		return true, nil
	case uint32(hr) == rpcEChangedMode:
		return false, nil
	}
	return false, hrErr("CoInitializeEx", hr)
}

func coCreate(clsid, iid *windows.GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, hrErr("CoCreateInstance "+clsid.String(), hr)
}

// sapi is the Windows Engine.
type sapi struct {
	calls  chan func(voice unsafe.Pointer) // run on the COM thread
	wake   chan struct{}                   // something was queued or stopped
	quit   chan struct{}
	exited chan struct{}
	once   sync.Once

	mu       sync.Mutex
	queue    []line
	stop     bool
	dropTo   uint64        // lines up to this one were stopped before they were spoken
	n        uint64        // lines queued so far
	finished uint64        // lines said (or dropped)
	idle     chan struct{} // closed while finished == n
	closed   bool
}

type line struct {
	seq  uint64
	text string
}

func newEngine() (Engine, error) {
	e := &sapi{calls: make(chan func(unsafe.Pointer)), wake: make(chan struct{}, 1), quit: make(chan struct{}),
		exited: make(chan struct{}), idle: make(chan struct{})}
	close(e.idle)
	ready := make(chan error, 1)
	go e.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return e, nil
}

// run is the COM thread: it owns the voice object, hands queued lines to SAPI (which speaks them on its own audio
// thread, in order) and watches for SAPI to be done.
func (e *sapi) run(ready chan<- error) {
	runtime.LockOSThread() // never unlocked: the thread ends with this goroutine, apartment and all
	defer close(e.exited)
	uninit, err := coInit()
	if err != nil {
		ready <- err
		return
	}
	if uninit {
		defer procCoUninitialize.Call()
	}
	voice, err := coCreate(&clsidSpVoice, &iidISpVoice)
	if err != nil {
		ready <- err
		return
	}
	defer release(voice)
	ready <- nil
	var given uint64 // the last line handed to SAPI (or dropped)
	busy := false    // SAPI has some of them still to say
	for {
		var poll <-chan time.Time
		if busy {
			poll = time.After(pollEvery)
		}
		select {
		case <-e.quit:
			comCall(voice, slotSpeak, 0, spfPurge, 0)
			return
		case f := <-e.calls:
			safe(func() { f(voice) })
		case <-e.wake:
		case <-poll:
		}
		e.mu.Lock()
		q, stop, dropTo := e.queue, e.stop, e.dropTo
		e.queue, e.stop = nil, false
		e.mu.Unlock()
		if stop { // purge SAPI's queue and cut the sentence being spoken; what Stop took off the queue is gone too
			comCall(voice, slotSpeak, 0, spfPurge, 0)
			given = max(given, dropTo)
		}
		for _, l := range q {
			given = l.seq
			if l.seq <= dropTo {
				continue
			}
			w, err := windows.UTF16PtrFromString(l.text)
			if err != nil {
				continue
			}
			// asynchronous: SAPI copies the text, queues it and returns; a failure leaves nothing to wait for
			comCall(voice, slotSpeak, uintptr(unsafe.Pointer(w)), spfSay, 0)
		}
		// WaitUntilDone(0): S_OK once SAPI has nothing left to say, S_FALSE while it speaks
		busy = comCall(voice, slotWaitUntilDone, 0) != sOK
		if !busy {
			e.finish(given)
		}
	}
}

// safe runs f; a panic in it is dropped instead of taking all of Orbit down.
func safe(f func()) {
	defer func() { recover() }()
	f()
}

// finish: every line up to seq is said.
func (e *sapi) finish(seq uint64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if seq > e.finished {
		e.finished = seq
	}
	e.idleIf()
}

// idleIf closes idle once every line is said (mu held).
func (e *sapi) idleIf() {
	if e.finished >= e.n {
		select {
		case <-e.idle:
		default:
			close(e.idle)
		}
	}
}

func (e *sapi) poke() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *sapi) Say(text string) {
	text = strings.TrimSpace(text)
	if r := []rune(text); len(r) > maxSentence {
		text = string(r[:maxSentence])
	}
	if text == "" {
		return
	}
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	if e.finished >= e.n { // was idle
		e.idle = make(chan struct{})
	}
	e.n++
	e.queue = append(e.queue, line{e.n, text})
	e.mu.Unlock()
	e.poke()
}

func (e *sapi) Stop() {
	e.mu.Lock()
	e.stop, e.dropTo, e.queue = true, e.n, nil
	e.mu.Unlock()
	e.poke()
}

func (e *sapi) Done() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.idle
}

func (e *sapi) Speaking() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.finished < e.n
}

// do runs f on the COM thread and waits for it.
func (e *sapi) do(f func(voice unsafe.Pointer) error) error {
	errc := make(chan error, 1)
	call := func(v unsafe.Pointer) {
		defer func() {
			if r := recover(); r != nil {
				errc <- fmt.Errorf("speak: panic: %v", r)
			}
		}()
		errc <- f(v)
	}
	select {
	case e.calls <- call:
	case <-e.exited:
		return errClosed
	}
	return <-errc
}

func (e *sapi) Voices() ([]Voice, error) {
	var out []Voice
	err := e.do(func(unsafe.Pointer) (err error) {
		out, err = voices(nil)
		return err
	})
	return out, err
}

func (e *sapi) SetVoice(id string) error {
	return e.do(func(voice unsafe.Pointer) error {
		if id == "" { // SetVoice(NULL): the default voice (Settings → Time & language → Speech)
			return hrErr("SetVoice", comCall(voice, slotSetVoice, 0))
		}
		found := false
		_, err := voices(func(v Voice, token unsafe.Pointer) bool {
			if v.ID != id {
				return false
			}
			found = true
			err := hrErr("SetVoice", comCall(voice, slotSetVoice, uintptr(token)))
			if err != nil {
				found = false
			}
			return true
		})
		if err != nil {
			return err
		}
		if !found {
			return ErrUnknownVoice
		}
		return nil
	})
}

func (e *sapi) SetRate(rate int) {
	r := int32(clampRate(rate))
	e.do(func(voice unsafe.Pointer) error {
		return hrErr("SetRate", comCall(voice, slotSetRate, uintptr(r)))
	})
}

func (e *sapi) Close() {
	e.once.Do(func() {
		e.mu.Lock()
		e.closed, e.queue = true, nil
		e.finished = e.n
		e.idleIf()
		e.mu.Unlock()
		close(e.quit)
		<-e.exited
	})
}

// listVoices lists the voices on a COM thread of its own.
func listVoices() ([]Voice, error) {
	var out []Voice
	var err error
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // never unlocked: the thread goes with the goroutine
		uninit, ierr := coInit()
		if ierr != nil {
			err = ierr
			return
		}
		if uninit {
			defer procCoUninitialize.Call()
		}
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("speak: panic: %v", r)
			}
		}()
		out, err = voices(nil)
	}()
	<-done
	return out, err
}

// voices enumerates SAPI's voice tokens (COM held). pick, if set, is shown each token while it's alive; true stops.
func voices(pick func(v Voice, token unsafe.Pointer) bool) ([]Voice, error) {
	cat, err := coCreate(&clsidSpTokenCategory, &iidISpTokenCategory)
	if err != nil {
		return nil, err
	}
	defer release(cat)
	id, _ := windows.UTF16PtrFromString(spcatVoices)
	if err := hrErr("SetId", comCall(cat, slotCatSetID, uintptr(unsafe.Pointer(id)), 0)); err != nil {
		return nil, err
	}
	var en unsafe.Pointer
	if err := hrErr("EnumTokens", comCall(cat, slotCatEnumTokens, 0, 0, uintptr(unsafe.Pointer(&en)))); err != nil {
		return nil, err
	}
	if en == nil {
		return nil, nil
	}
	defer release(en)
	out := []Voice{}
	for i := 0; i < 256; i++ {
		var tok unsafe.Pointer
		var got uint32
		if hr := comCall(en, slotEnumNext, 1, uintptr(unsafe.Pointer(&tok)), uintptr(unsafe.Pointer(&got))); hr != sOK || got == 0 || tok == nil {
			break
		}
		v := tokenVoice(tok)
		stop := v.ID != "" && pick != nil && pick(v, tok)
		release(tok)
		if v.ID != "" {
			out = append(out, v)
		}
		if stop {
			break
		}
	}
	return out, nil
}

// tokenVoice reads a voice token: its id, and Name and Language from its Attributes key.
func tokenVoice(tok unsafe.Pointer) Voice {
	var v Voice
	var p *uint16
	if comCall(tok, slotTokenGetID, uintptr(unsafe.Pointer(&p))) == sOK {
		v.ID = coTaskString(p)
	}
	v.Name = dataString(tok, "") // the token's default value: "Microsoft Zira Desktop - English (United States)"
	var attrs unsafe.Pointer
	key, _ := windows.UTF16PtrFromString("Attributes")
	if comCall(tok, slotOpenKey, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&attrs))) == sOK && attrs != nil {
		if n := dataString(attrs, "Name"); n != "" {
			v.Name = n
		}
		v.Lang = langName(dataString(attrs, "Language"))
		release(attrs)
	}
	return v
}

// dataString is ISpDataKey::GetStringValue (name "" = the key's default value); "" when missing.
func dataString(key unsafe.Pointer, name string) string {
	var np *uint16
	if name != "" {
		np, _ = windows.UTF16PtrFromString(name)
	}
	var p *uint16
	if comCall(key, slotGetStringValue, uintptr(unsafe.Pointer(np)), uintptr(unsafe.Pointer(&p))) != sOK {
		return ""
	}
	return coTaskString(p)
}

// langName turns a voice's Language attribute (hex LCIDs: "409", "409;9") into a tag ("en-US").
func langName(attr string) string {
	first, _, _ := strings.Cut(attr, ";")
	lcid, err := strconv.ParseUint(strings.TrimSpace(first), 16, 32)
	if err != nil || lcid == 0 {
		return ""
	}
	buf := make([]uint16, localeNameMaxLength)
	n, _, _ := procLCIDToLocaleName.Call(uintptr(lcid), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}
