// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package speak

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The natural voice's playback: winmm's waveOut on the default playback device (WAVE_MAPPER), 16-bit mono at the
// voice's rate, no cgo. Each sentence is one buffer queued behind the last, so sentences play back to back; the
// device marks a buffer done once it has been played. waveOutReset cuts the sound at once and returns every buffer.
// Buffers (header and samples) are LocalAlloc'd, not Go memory: the device holds on to them after the call. Nothing
// here changes the volume or any other audio setting.

var (
	winmm                    = windows.NewLazySystemDLL("winmm.dll")
	procWaveOutOpen          = winmm.NewProc("waveOutOpen")
	procWaveOutClose         = winmm.NewProc("waveOutClose")
	procWaveOutPrepareHeader = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepare     = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite         = winmm.NewProc("waveOutWrite")
	procWaveOutReset         = winmm.NewProc("waveOutReset")
	procWaveOutGetPosition   = winmm.NewProc("waveOutGetPosition")
)

const (
	waveMapper  = 0xFFFFFFFF // WAVE_MAPPER: the default playback device
	callbackNul = 0          // CALLBACK_NULL: done buffers are seen by their flag
	whdrDone    = 0x1        // WHDR_DONE
	timeSamples = 0x2        // TIME_SAMPLES
	hdrSize     = unsafe.Sizeof(waveHdr{})
)

// waveFormat is WAVEFORMATEX (18 bytes used; cbSize 0).
type waveFormat struct {
	tag, channels         uint16
	rate, bytesPerSec     uint32
	blockAlign, bits, ext uint16
}

// waveHdr is WAVEHDR (x64: 48 bytes).
type waveHdr struct {
	data     uintptr
	length   uint32
	recorded uint32
	user     uintptr
	flags    uint32
	loops    uint32
	next     uintptr
	reserved uintptr
}

var _ [48 - hdrSize]byte
var _ [hdrSize - 48]byte

// mmTime is MMTIME read as TIME_SAMPLES.
type mmTime struct {
	kind    uint32
	samples uint32
	_       uint32
}

func mmErr(what string, r uintptr) error {
	if r == 0 {
		return nil
	}
	return fmt.Errorf("speak: %s: error %d", what, r)
}

// waveOut is an open device.
type waveOut struct {
	mu   sync.Mutex
	h    uintptr
	bufs []uintptr // queued buffers (header, then samples), oldest first
}

func openDevice(rate int) (player, error) {
	wf := waveFormat{tag: 1, channels: 1, rate: uint32(rate), bytesPerSec: uint32(rate * 2), blockAlign: 2, bits: 16}
	var h uintptr
	r, _, _ := procWaveOutOpen.Call(uintptr(unsafe.Pointer(&h)), waveMapper, uintptr(unsafe.Pointer(&wf)), 0, 0, callbackNul)
	if err := mmErr("waveOutOpen", r); err != nil {
		return nil, err
	}
	return &waveOut{h: h}, nil
}

// hdr is the header at the start of buffer b.
func hdr(b uintptr) *waveHdr { return (*waveHdr)(*(*unsafe.Pointer)(unsafe.Pointer(&b))) }

func (w *waveOut) Play(pcm []int16) error {
	if len(pcm) == 0 {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.h == 0 {
		return errors.New("speak: the device is closed")
	}
	w.reap()
	n := len(pcm) * 2
	b, err := windows.LocalAlloc(windows.LPTR, uint32(int(hdrSize)+n))
	if err != nil {
		return err
	}
	h := hdr(b)
	h.data, h.length = b+hdrSize, uint32(n)
	copy(unsafe.Slice((*int16)(unsafe.Add(unsafe.Pointer(h), hdrSize)), len(pcm)), pcm)
	if err := mmErr("waveOutPrepareHeader", w.call(procWaveOutPrepareHeader, b)); err != nil {
		windows.LocalFree(windows.Handle(b))
		return err
	}
	if err := mmErr("waveOutWrite", w.call(procWaveOutWrite, b)); err != nil {
		w.call(procWaveOutUnprepare, b)
		windows.LocalFree(windows.Handle(b))
		return err
	}
	w.bufs = append(w.bufs, b)
	return nil
}

func (w *waveOut) call(p *windows.LazyProc, b uintptr) uintptr {
	r, _, _ := p.Call(w.h, b, hdrSize)
	return r
}

// reap frees the buffers the device is done with (mu held); they finish in order.
func (w *waveOut) reap() {
	for len(w.bufs) > 0 {
		b := w.bufs[0]
		if atomic.LoadUint32(&hdr(b).flags)&whdrDone == 0 {
			return
		}
		w.call(procWaveOutUnprepare, b)
		windows.LocalFree(windows.Handle(b))
		w.bufs = w.bufs[1:]
	}
}

func (w *waveOut) Busy() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.reap()
	return len(w.bufs) > 0
}

func (w *waveOut) Reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.h != 0 {
		procWaveOutReset.Call(w.h) // stops at once and marks every buffer done
		w.reap()
	}
}

// position is how many samples have been played since the device was opened or reset (tests).
func (w *waveOut) position() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	t := mmTime{kind: timeSamples}
	if w.h == 0 {
		return 0
	}
	procWaveOutGetPosition.Call(w.h, uintptr(unsafe.Pointer(&t)), unsafe.Sizeof(t))
	return int(t.samples)
}

func (w *waveOut) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.h == 0 {
		return
	}
	procWaveOutReset.Call(w.h)
	w.reap()
	procWaveOutClose.Call(w.h)
	w.h = 0
}
