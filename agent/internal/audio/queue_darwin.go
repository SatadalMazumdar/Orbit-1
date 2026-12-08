// SPDX-License-Identifier: GPL-3.0-or-later

package audio

// Audio streams on the Mac through Audio Queue Services (AudioToolbox, C API, macOS 10.5+): playing PCM16 on a
// device (StartRender: a phone's sound; StartPlayback: a remote mic into the virtual cable; Ring: the find tone on
// one accessory) and recording the mic (StartCapture: the remote mic). The queue converts between the stream's
// format and the device's. Its callbacks run on Audio Queue's own threads and call into Go (purego callbacks);
// they only copy bytes and hand the buffer back.

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"orbit/internal/cocoa"
)

// asbd is AudioStreamBasicDescription (40 bytes).
type asbd struct {
	SampleRate       float64
	FormatID         uint32
	FormatFlags      uint32
	BytesPerPacket   uint32
	FramesPerPacket  uint32
	BytesPerFrame    uint32
	ChannelsPerFrame uint32
	BitsPerChannel   uint32
	Reserved         uint32
}

// pcm16Format is interleaved signed 16-bit little-endian PCM of rate / channels.
func pcm16Format(rate, channels int) asbd {
	fb := uint32(2 * channels)
	return asbd{SampleRate: float64(rate), FormatID: fourCC("lpcm"),
		FormatFlags:    4 | 8, // kAudioFormatFlagIsSignedInteger | kAudioFormatFlagIsPacked
		BytesPerPacket: fb, FramesPerPacket: 1, BytesPerFrame: fb, ChannelsPerFrame: uint32(channels), BitsPerChannel: 16}
}

// AudioQueueBuffer's fields (offsets on 64-bit macOS): UInt32 capacity · void *data · UInt32 size.
const (
	aqbCapacity = 0
	aqbData     = 8
	aqbSize     = 16
)

var propCurrentDevice = fourCC("aqcd") // kAudioQueueProperty_CurrentDevice (CFStringRef: the device's UID)

var aq struct {
	once      sync.Once
	ok        bool
	newOutput func(f *asbd, cb, user, runLoop, mode uintptr, flags uint32, out *uintptr) int32
	newInput  func(f *asbd, cb, user, runLoop, mode uintptr, flags uint32, out *uintptr) int32
	alloc     func(q uintptr, size uint32, out *uintptr) int32
	enqueue   func(q, buf uintptr, nDescs uint32, descs uintptr) int32
	start     func(q, at uintptr) int32
	stop      func(q uintptr, immediate bool) int32
	dispose   func(q uintptr, immediate bool) int32
	setProp   func(q uintptr, id uint32, data unsafe.Pointer, size uint32) int32
	outCB     uintptr
	inCB      uintptr

	mu   sync.Mutex
	next uintptr
	live map[uintptr]*aqStream // by the callbacks' user data
}

// audioQueue binds Audio Queue Services and the two callbacks once.
func audioQueue() bool {
	aq.once.Do(func() {
		const at = "AudioToolbox"
		aq.ok = cocoa.Func(&aq.newOutput, at, "AudioQueueNewOutput") && cocoa.Func(&aq.newInput, at, "AudioQueueNewInput") &&
			cocoa.Func(&aq.alloc, at, "AudioQueueAllocateBuffer") && cocoa.Func(&aq.enqueue, at, "AudioQueueEnqueueBuffer") &&
			cocoa.Func(&aq.start, at, "AudioQueueStart") && cocoa.Func(&aq.stop, at, "AudioQueueStop") &&
			cocoa.Func(&aq.dispose, at, "AudioQueueDispose") && cocoa.Func(&aq.setProp, at, "AudioQueueSetProperty")
		if aq.ok {
			aq.outCB = purego.NewCallback(aqOutput)
			aq.inCB = purego.NewCallback(aqInput)
			aq.live = map[uintptr]*aqStream{}
		}
	})
	return aq.ok
}

// aqStream is one running queue: a player (queue, speech or tone) or a recorder (onPCM).
type aqStream struct {
	key   uintptr
	q     uintptr
	uid   string // the device ("" = the default)
	pcm   *pcmQueue
	talk  *speechQueue
	tone  *findTone
	onPCM func([]byte)

	stopOnce sync.Once
	stop     chan struct{}
	done     chan struct{}
}

func aqLookup(user uintptr) *aqStream {
	aq.mu.Lock()
	defer aq.mu.Unlock()
	return aq.live[user]
}

// aqOutput is AudioQueueOutputCallback: fill the buffer the queue handed back and enqueue it again.
func aqOutput(user, q, buf uintptr) {
	defer cocoa.Recover("audio queue")
	s := aqLookup(user)
	if s == nil {
		return // stopping: the buffer stays with the queue, which is disposed
	}
	s.fill(buf)
	aq.enqueue(q, buf, 0, 0)
}

// aqInput is AudioQueueInputCallback: hand the recorded bytes to onPCM (a copy) and enqueue the buffer again.
func aqInput(user, q, buf, start, n, descs uintptr) {
	defer cocoa.Recover("audio queue")
	s := aqLookup(user)
	if s == nil {
		return
	}
	if size := *(*uint32)(cocoa.Ptr(buf + aqbSize)); size > 0 {
		data := *(*uintptr)(cocoa.Ptr(buf + aqbData))
		s.onPCM(append([]byte(nil), unsafe.Slice((*byte)(cocoa.Ptr(data)), size)...))
	}
	aq.enqueue(q, buf, 0, 0)
}

// fill writes the next buffer's worth of sound into buf.
func (s *aqStream) fill(buf uintptr) {
	capacity := *(*uint32)(cocoa.Ptr(buf + aqbCapacity))
	data := unsafe.Slice((*byte)(cocoa.Ptr(*(*uintptr)(cocoa.Ptr(buf + aqbData)))), capacity)
	switch {
	case s.tone != nil:
		copy(data, s.tone.bytes(int(capacity)/2))
	case s.talk != nil: // a speech player (speech_darwin.go)
		s.talk.pull(data, time.Now())
	default:
		s.pcm.pull(data)
	}
	*(*uint32)(cocoa.Ptr(buf + aqbSize)) = capacity
}

// aqStart opens a queue of format f on device uid ("" = the default): a player when input is false (its nbuf
// buffers of bufBytes primed from s), else a recorder. It returns once the queue runs.
func aqStart(s *aqStream, f asbd, input bool, nbuf int, bufBytes uint32) error {
	if !audioQueue() {
		return errUnsupported
	}
	s.stop, s.done = make(chan struct{}), make(chan struct{})
	aq.mu.Lock()
	aq.next++
	s.key = aq.next
	aq.live[s.key] = s
	aq.mu.Unlock()
	fail := func(what string, st int32) error {
		aq.mu.Lock()
		delete(aq.live, s.key)
		aq.mu.Unlock()
		if s.q != 0 {
			aq.dispose(s.q, true)
		}
		close(s.done)
		return osErr(what, st)
	}
	var st int32
	if input {
		st = aq.newInput(&f, aq.inCB, s.key, 0, 0, 0, &s.q)
	} else {
		st = aq.newOutput(&f, aq.outCB, s.key, 0, 0, 0, &s.q)
	}
	if st != 0 {
		return fail("new audio queue", st)
	}
	if s.uid != "" {
		cocoa.Pool(func() {
			cf := cocoa.String(s.uid)
			st = aq.setProp(s.q, propCurrentDevice, unsafe.Pointer(&cf), uint32(unsafe.Sizeof(cf)))
		})
		if st != 0 {
			return fail("choose the device", st)
		}
	}
	for range nbuf {
		var buf uintptr
		if st = aq.alloc(s.q, bufBytes, &buf); st != 0 {
			return fail("allocate a buffer", st)
		}
		if !input {
			s.fill(buf)
		}
		if st = aq.enqueue(s.q, buf, 0, 0); st != 0 {
			return fail("enqueue a buffer", st)
		}
	}
	if st = aq.start(s.q, 0); st != 0 {
		return fail("start", st)
	}
	go s.watch()
	return nil
}

// watch ends the stream when its device goes away (the queue then plays or records nothing).
func (s *aqStream) watch() {
	if s.uid == "" {
		return
	}
	t := time.NewTicker(time.Second)
	defer t.Stop()
	flow := "render"
	if s.onPCM != nil {
		flow = "capture"
	}
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			if _, _, err := devByUID(s.uid, flow); errors.Is(err, ErrUnknownEndpoint) {
				log.Printf("audio: %s device gone, stopping", flow)
				go s.Stop()
				return
			}
		}
	}
}

// Stop ends the stream and frees the queue (its callbacks find nothing from then on).
func (s *aqStream) Stop() {
	s.stopOnce.Do(func() {
		close(s.stop)
		aq.mu.Lock()
		delete(aq.live, s.key)
		aq.mu.Unlock()
		aq.stop(s.q, true)
		aq.dispose(s.q, true)
		close(s.done)
	})
	<-s.done
}

func (s *aqStream) Done() <-chan struct{} { return s.done }

// Write queues PCM for playback; dropped while the player is behind (more than its queue holds).
func (s *aqStream) Write(pcm []byte) {
	if s.pcm != nil {
		s.pcm.push(pcm)
	}
}

// Player queues: at most 160 ms waits (network jitter), 60 ms are gathered before playing starts and after a gap
// (Windows' netTarget / netPrime). Buffers hold 20 ms each, three in the queue.
const (
	aqQueued = 160 * time.Millisecond
	aqPrime  = 60 * time.Millisecond
	aqBuf    = 20 * time.Millisecond
	aqBufs   = 3
)

func bytesFor(d time.Duration, rate, channels int) int {
	return int(int64(rate)*int64(d)/int64(time.Second)) * 2 * channels
}

// startPlayer plays rate / channels PCM16 on device uid ("" = the default output).
func startPlayer(uid string, rate, channels int) (*aqStream, error) {
	s := &aqStream{uid: uid, pcm: newPCMQueue(bytesFor(aqQueued, rate, channels), bytesFor(aqPrime, rate, channels))}
	if err := aqStart(s, pcm16Format(rate, channels), false, aqBufs, uint32(bytesFor(aqBuf, rate, channels))); err != nil {
		return nil, err
	}
	return s, nil
}

// StartRender plays PCM16LE of rate / channels written with Write on playback endpoint id ("" = the default
// output) until Stop. id must be one of the Mac's devices. Writes are dropped while the player is behind; at most
// 160 ms is queued.
func StartRender(id string, rate, channels int) (Player, error) {
	if rate < 8000 || rate > 192000 || channels < 1 || channels > 2 {
		return nil, errors.New("audio: unsupported render format")
	}
	uid, err := renderUID(id)
	if err != nil {
		return nil, err
	}
	p, err := startPlayer(uid, rate, channels)
	if err != nil {
		return nil, fmt.Errorf("audio: render: %w", err)
	}
	return p, nil
}

// StartPlayback plays 16 kHz mono PCM16 written with Write on playback endpoint id (the virtual cable,
// VirtualMic) until Stop.
func StartPlayback(id string) (Player, error) {
	uid, err := renderUID(id)
	if err != nil {
		return nil, err
	}
	if uid == "" {
		return nil, ErrUnknownEndpoint
	}
	p, err := startPlayer(uid, 16000, 1)
	if err != nil {
		return nil, fmt.Errorf("audio: playback: %w", err)
	}
	return p, nil
}

// StartCapture records the mic id ("" = the default input device) as 16 kHz mono PCM16 (the queue converts) and
// calls onPCM with each 20 ms packet (a fresh slice) on Audio Queue's thread; onPCM must not block. macOS asks for
// the Microphone permission the first time; denied, the packets are silence.
func StartCapture(id string, onPCM func([]byte)) (Stream, error) {
	uid, err := captureUID(id)
	if err != nil {
		return nil, err
	}
	s := &aqStream{uid: uid, onPCM: onPCM}
	if err := aqStart(s, pcm16Format(16000, 1), true, 4, uint32(bytesFor(aqBuf, 16000, 1))); err != nil {
		return nil, fmt.Errorf("audio: capture: %w", err)
	}
	return s, nil
}

// The find tone plays at this rate (mono): its beeps reach 3.15 kHz.
const ringRate = 48000

var rings = struct {
	sync.Mutex
	m map[string]*aqStream
}{m: map[string]*aqStream{}}

// Ring plays the find tone on playback endpoint id for at most d, on that device only (the default output, the
// volume and mute stay as they are). key names the ring for StopRing; ringing the same key again restarts it.
func Ring(key, id string, d time.Duration) error {
	StopRing(key)
	uid, err := renderUID(id)
	if err != nil {
		return err
	}
	if uid == "" {
		return ErrUnknownEndpoint
	}
	s := &aqStream{uid: uid, tone: &findTone{rate: ringRate}}
	if err := aqStart(s, pcm16Format(ringRate, 1), false, aqBufs, uint32(bytesFor(aqBuf, ringRate, 1))); err != nil {
		return fmt.Errorf("couldn't play on that device: %w", err)
	}
	rings.Lock()
	rings.m[key] = s
	rings.Unlock()
	go func() {
		select {
		case <-time.After(d):
			s.Stop()
		case <-s.done:
		}
		rings.Lock()
		if rings.m[key] == s {
			delete(rings.m, key)
		}
		rings.Unlock()
	}()
	return nil
}

// StopRing stops the ring named key; it reports whether one was playing.
func StopRing(key string) bool {
	rings.Lock()
	s := rings.m[key]
	delete(rings.m, key)
	rings.Unlock()
	if s == nil {
		return false
	}
	s.Stop()
	return true
}
