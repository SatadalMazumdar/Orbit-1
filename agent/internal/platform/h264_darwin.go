// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"errors"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"

	"orbit/internal/cocoa"
)

// H.264 encoding through VideoToolbox (PROTOCOL 20.6), the Mac's counterpart of h264_windows.go: a real-time
// compression session on the hardware encoder (Apple silicon's media engine, an Intel Mac's GPU) with low-latency
// rate control when it has it, else Apple's software encoder. No frame reordering (no B-frames), one access unit out
// per frame in: Encode waits for the frame (VTCompressionSessionCompleteFrames). Out comes Annex B with SPS and PPS
// before every IDR, BT.709 limited range like the Windows encoder.

const (
	vtCodecH264 = 0x61766331 // kCMVideoCodecType_H264 ('avc1')
	vtNV12      = 0x34323076 // kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange ('420v')
	vtKeyEvery  = 3600       // seconds between forced IDRs at most (the stream asks for them when it needs one)
)

var vt struct {
	once sync.Once
	err  error

	create     func(alloc uintptr, w, h int32, codec uint32, spec, srcAttrs, dataAlloc, cb, refcon uintptr, out *uintptr) int32
	setProp    func(sess, key, val uintptr) int32                                                      // VTSessionSetProperty
	copyProp   func(sess, key, alloc uintptr, out *uintptr) int32                                      // VTSessionCopyProperty
	prepare    func(sess uintptr) int32                                                                // VTCompressionSessionPrepareToEncodeFrames
	encode     func(sess, pb uintptr, pts, dur cmTime, props uintptr, flags *uint32, h uintptr) int32  // …EncodeFrameWithOutputHandler
	complete   func(sess uintptr, until cmTime) int32                                                  // VTCompressionSessionCompleteFrames
	invalidate func(sess uintptr)                                                                      // VTCompressionSessionInvalidate
	pool       func(sess uintptr) uintptr                                                              // VTCompressionSessionGetPixelBufferPool
	poolBuffer func(alloc, pool uintptr, out *uintptr) int32                                           // CVPixelBufferPoolCreatePixelBuffer
	pbCreate   func(alloc uintptr, w, h uint64, format uint32, attrs uintptr, out *uintptr) int32      // CVPixelBufferCreate
	planeBase  func(pb uintptr, plane uint64) uintptr                                                  // CVPixelBufferGetBaseAddressOfPlane
	planeBPR   func(pb uintptr, plane uint64) uint64                                                   // CVPixelBufferGetBytesPerRowOfPlane
	dataBuffer func(sbuf uintptr) uintptr                                                              // CMSampleBufferGetDataBuffer
	dataLen    func(bb uintptr) uint64                                                                 // CMBlockBufferGetDataLength
	copyBytes  func(bb uintptr, off, n uint64, dst unsafe.Pointer) int32                               // CMBlockBufferCopyDataBytes
	formatDesc func(sbuf uintptr) uintptr                                                              // CMSampleBufferGetFormatDescription
	paramSet   func(desc uintptr, i uint64, p *uintptr, n *uint64, count *uint64, nalLen *int32) int32 // CMVideoFormatDescriptionGetH264ParameterSetAtIndex
	cfRelease  func(obj uintptr)
}

func loadVT() error {
	vt.once.Do(func() {
		if err := loadSCK(); err != nil { // CVPixelBuffer locking, CMSampleBuffer attachments
			vt.err = err
			return
		}
		need := func(f any, fw, name string) {
			if !cocoa.Func(f, fw, name) && vt.err == nil {
				vt.err = fmt.Errorf("video encoder: %s is missing on this macOS", name)
			}
		}
		const tb, cm, cv = "VideoToolbox", "CoreMedia", "CoreVideo"
		need(&vt.create, tb, "VTCompressionSessionCreate")
		need(&vt.setProp, tb, "VTSessionSetProperty")
		need(&vt.copyProp, tb, "VTSessionCopyProperty")
		need(&vt.prepare, tb, "VTCompressionSessionPrepareToEncodeFrames")
		need(&vt.encode, tb, "VTCompressionSessionEncodeFrameWithOutputHandler")
		need(&vt.complete, tb, "VTCompressionSessionCompleteFrames")
		need(&vt.invalidate, tb, "VTCompressionSessionInvalidate")
		need(&vt.pool, tb, "VTCompressionSessionGetPixelBufferPool")
		need(&vt.poolBuffer, cv, "CVPixelBufferPoolCreatePixelBuffer")
		need(&vt.pbCreate, cv, "CVPixelBufferCreate")
		need(&vt.planeBase, cv, "CVPixelBufferGetBaseAddressOfPlane")
		need(&vt.planeBPR, cv, "CVPixelBufferGetBytesPerRowOfPlane")
		need(&vt.dataBuffer, cm, "CMSampleBufferGetDataBuffer")
		need(&vt.dataLen, cm, "CMBlockBufferGetDataLength")
		need(&vt.copyBytes, cm, "CMBlockBufferCopyDataBytes")
		need(&vt.formatDesc, cm, "CMSampleBufferGetFormatDescription")
		need(&vt.paramSet, cm, "CMVideoFormatDescriptionGetH264ParameterSetAtIndex")
		need(&vt.cfRelease, "CoreFoundation", "CFRelease")
	})
	return vt.err
}

// vtKey is a VideoToolbox / CoreVideo string constant (CFStringRef); 0 when this macOS lacks it.
func vtKey(fw, name string) uintptr { return uintptr(cocoa.StringConst(fw, name)) }

func nsBool(b bool) ID     { return cocoa.Send(cocoa.Class("NSNumber"), "numberWithBool:", b) }
func nsInt(v int64) ID     { return cocoa.Send(cocoa.Class("NSNumber"), "numberWithLongLong:", v) }
func nsFloat(v float64) ID { return cocoa.Send(cocoa.Class("NSNumber"), "numberWithDouble:", v) }

// vtDict is an autoreleased NSDictionary (a CFDictionary) of the pairs whose key exists on this macOS.
func vtDict(kv ...ID) ID {
	var keys, vals []ID
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i] != 0 && kv[i+1] != 0 {
			keys, vals = append(keys, kv[i]), append(vals, kv[i+1])
		}
	}
	if len(keys) == 0 {
		return cocoa.Send(cocoa.Class("NSDictionary"), "dictionary")
	}
	return cocoa.Send(cocoa.Class("NSDictionary"), "dictionaryWithObjects:forKeys:count:",
		unsafe.Pointer(&vals[0]), unsafe.Pointer(&keys[0]), uint64(len(keys)))
}

type vtEncoder struct {
	o       EncoderOptions
	sess    uintptr
	handler objc.Block
	info    EncoderInfo

	mu  sync.Mutex // the output handler's results
	out []byte
	err error
}

// OpenH264 opens a VideoToolbox H.264 session: the hardware encoder with low-latency rate control, the hardware
// encoder alone, then (or with o.Software) Apple's software encoder.
func OpenH264(o EncoderOptions) (VideoEncoder, error) {
	if o.W <= 0 || o.H <= 0 || o.W%2 != 0 || o.H%2 != 0 || o.FPS <= 0 {
		return nil, errors.New("invalid encoder options")
	}
	if err := loadVT(); err != nil {
		return nil, err
	}
	e := &vtEncoder{o: o}
	e.handler = cocoa.Block(func(_ objc.Block, status int32, flags uint32, sbuf uintptr) {
		defer cocoa.Recover("video encoder")
		e.output(status, sbuf)
	})
	const spec = "VideoToolbox"
	enableHW := ID(vtKey(spec, "kVTVideoEncoderSpecification_EnableHardwareAcceleratedVideoEncoder"))
	requireHW := ID(vtKey(spec, "kVTVideoEncoderSpecification_RequireHardwareAcceleratedVideoEncoder"))
	lowLatency := ID(vtKey(spec, "kVTVideoEncoderSpecification_EnableLowLatencyRateControl"))
	type attempt struct {
		name string
		hw   bool
		spec func() ID
	}
	var tries []attempt
	if !o.Software {
		tries = append(tries,
			attempt{"VideoToolbox H.264 (hardware, low latency)", true, func() ID { return vtDict(requireHW, nsBool(true), lowLatency, nsBool(true)) }},
			attempt{"VideoToolbox H.264 (hardware)", true, func() ID { return vtDict(requireHW, nsBool(true)) }})
	}
	tries = append(tries, attempt{"VideoToolbox H.264 (software)", false, func() ID { return vtDict(enableHW, nsBool(false)) }})
	var errs []error
	for _, t := range tries {
		var err error
		cocoa.Pool(func() { err = e.open(t.spec()) })
		if err == nil {
			e.info = EncoderInfo{Name: t.name, Hardware: e.usingHardware(t.hw)}
			return e, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", t.name, err))
		e.teardown()
	}
	e.handler.Release()
	return nil, errors.Join(errs...)
}

func (e *vtEncoder) open(spec ID) error {
	src := vtDict(
		ID(vtKey("CoreVideo", "kCVPixelBufferPixelFormatTypeKey")), nsInt(vtNV12),
		ID(vtKey("CoreVideo", "kCVPixelBufferWidthKey")), nsInt(int64(e.o.W)),
		ID(vtKey("CoreVideo", "kCVPixelBufferHeightKey")), nsInt(int64(e.o.H)))
	if st := vt.create(0, int32(e.o.W), int32(e.o.H), vtCodecH264, uintptr(spec), uintptr(src), 0, 0, 0, &e.sess); st != 0 || e.sess == 0 {
		e.sess = 0
		return fmt.Errorf("VTCompressionSessionCreate: error %d", st)
	}
	const tb = "VideoToolbox"
	set := func(key string, v ID) int32 {
		k := vtKey(tb, key)
		if k == 0 || v == 0 {
			return -1
		}
		return vt.setProp(e.sess, k, uintptr(v))
	}
	set("kVTCompressionPropertyKey_RealTime", nsBool(true))
	if set("kVTCompressionPropertyKey_AllowFrameReordering", nsBool(false)) != 0 {
		return errors.New("the encoder can't turn off frame reordering")
	}
	for _, p := range []string{"kVTProfileLevel_H264_High_AutoLevel", "kVTProfileLevel_H264_Main_AutoLevel", "kVTProfileLevel_H264_Baseline_AutoLevel"} {
		if set("kVTCompressionPropertyKey_ProfileLevel", cocoa.StringConst(tb, p)) == 0 {
			break
		}
	}
	set("kVTCompressionPropertyKey_ExpectedFrameRate", nsInt(int64(e.o.FPS)))
	set("kVTCompressionPropertyKey_MaxKeyFrameInterval", nsInt(int64(e.o.FPS*vtKeyEvery)))
	set("kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration", nsInt(vtKeyEvery))
	const cvk = "CoreVideo"
	set("kVTCompressionPropertyKey_ColorPrimaries", cocoa.StringConst(cvk, "kCVImageBufferColorPrimaries_ITU_R_709_2"))
	set("kVTCompressionPropertyKey_TransferFunction", cocoa.StringConst(cvk, "kCVImageBufferTransferFunction_ITU_R_709_2"))
	set("kVTCompressionPropertyKey_YCbCrMatrix", cocoa.StringConst(cvk, "kCVImageBufferYCbCrMatrix_ITU_R_709_2"))
	e.setRate(e.o.Kbps)
	if st := vt.prepare(e.sess); st != 0 {
		return fmt.Errorf("VTCompressionSessionPrepareToEncodeFrames: error %d", st)
	}
	return nil
}

// usingHardware asks the session whether it runs on the hardware encoder (guess when it can't tell).
func (e *vtEncoder) usingHardware(guess bool) bool {
	k := vtKey("VideoToolbox", "kVTCompressionPropertyKey_UsingHardwareAcceleratedVideoEncoder")
	var v uintptr
	if k == 0 || vt.copyProp(e.sess, k, 0, &v) != 0 || v == 0 {
		return guess
	}
	defer vt.cfRelease(v)
	return cocoa.Get[bool](ID(v), "boolValue")
}

// setRate sets the average bitrate and caps any one second at 1.5× it (keeps a scroll or a key frame from bursting
// far above what the path carries; the Windows encoder's VBV does the same).
func (e *vtEncoder) setRate(kbps int) error {
	kbps = max(kbps, 1)
	var st int32
	cocoa.Pool(func() {
		if k := vtKey("VideoToolbox", "kVTCompressionPropertyKey_AverageBitRate"); k != 0 {
			st = vt.setProp(e.sess, k, uintptr(nsInt(int64(kbps)*1000)))
		}
		if k := vtKey("VideoToolbox", "kVTCompressionPropertyKey_DataRateLimits"); k != 0 {
			limits := cocoa.Array(nsInt(int64(kbps)*1000*3/16), nsFloat(1)) // bytes per second: 1.5 × kbps / 8
			vt.setProp(e.sess, k, uintptr(limits))
		}
	})
	if st != 0 {
		return fmt.Errorf("AverageBitRate: error %d", st)
	}
	return nil
}

func (e *vtEncoder) Info() EncoderInfo { return e.info }

func (e *vtEncoder) SetBitrate(kbps int) error {
	if e.sess == 0 {
		return errors.New("encoder closed")
	}
	e.o.Kbps = kbps
	return e.setRate(kbps)
}

// Encode compresses one NV12 frame and waits for its access unit.
func (e *vtEncoder) Encode(nv12 []byte, at time.Duration, key bool) ([]byte, error) {
	if e.sess == 0 {
		return nil, errors.New("encoder closed")
	}
	w, h := e.o.W, e.o.H
	if len(nv12) < w*h*3/2 {
		return nil, errors.New("short NV12 frame")
	}
	pb, err := e.pixelBuffer()
	if err != nil {
		return nil, err
	}
	defer vt.cfRelease(pb)
	if sck.lock(pb, 0) != 0 {
		return nil, errors.New("CVPixelBufferLockBaseAddress failed")
	}
	for plane, rows := range []int{h, h / 2} {
		base, bpr := vt.planeBase(pb, uint64(plane)), int(vt.planeBPR(pb, uint64(plane)))
		if base == 0 || bpr < w {
			sck.unlock(pb, 0)
			return nil, errors.New("the encoder's pixel buffer has no memory")
		}
		dst := unsafe.Slice((*byte)(cocoa.Ptr(base)), bpr*rows)
		src := nv12[plane*w*h:]
		for y := 0; y < rows; y++ {
			copy(dst[y*bpr:y*bpr+w], src[y*w:y*w+w])
		}
	}
	sck.unlock(pb, 0)

	e.mu.Lock()
	e.out, e.err = nil, nil
	e.mu.Unlock()
	pts := cmTime{Value: at.Microseconds(), Timescale: 1_000_000, Flags: 1}
	var st int32
	cocoa.Pool(func() {
		props := uintptr(0)
		if key {
			props = uintptr(vtDict(ID(vtKey("VideoToolbox", "kVTEncodeFrameOptionKey_ForceKeyFrame")), nsBool(true)))
		}
		var flags uint32
		st = vt.encode(e.sess, pb, pts, cmTime{}, props, &flags, uintptr(e.handler))
		if st == 0 {
			st = vt.complete(e.sess, pts)
		}
	})
	if st != 0 {
		return nil, fmt.Errorf("VTCompressionSessionEncodeFrame: error %d", st)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.err != nil {
		return nil, e.err
	}
	return e.out, nil // nil: the encoder dropped the frame
}

// pixelBuffer is an NV12 buffer from the session's pool (CFRelease it).
func (e *vtEncoder) pixelBuffer() (uintptr, error) {
	var pb uintptr
	if pool := vt.pool(e.sess); pool != 0 && vt.poolBuffer(0, pool, &pb) == 0 && pb != 0 {
		return pb, nil
	}
	if st := vt.pbCreate(0, uint64(e.o.W), uint64(e.o.H), vtNV12, 0, &pb); st != 0 || pb == 0 {
		return 0, fmt.Errorf("CVPixelBufferCreate: error %d", st)
	}
	return pb, nil
}

// output is the session's output handler: the access unit as Annex B, SPS and PPS before an IDR.
func (e *vtEncoder) output(status int32, sbuf uintptr) {
	var au []byte
	var err error
	switch {
	case status != 0:
		err = fmt.Errorf("the encoder failed: error %d", status)
	case sbuf != 0:
		au, err = vtAnnexB(sbuf)
	}
	e.mu.Lock()
	e.out, e.err = au, err
	e.mu.Unlock()
}

// vtAnnexB converts an encoded sample (AVCC: length-prefixed NAL units) into an Annex B access unit; an IDR gets the
// format's SPS and PPS in front.
func vtAnnexB(sbuf uintptr) ([]byte, error) {
	bb := vt.dataBuffer(sbuf)
	if bb == 0 {
		return nil, nil
	}
	n := vt.dataLen(bb)
	if n == 0 {
		return nil, nil
	}
	avcc := make([]byte, n)
	if st := vt.copyBytes(bb, 0, n, unsafe.Pointer(&avcc[0])); st != 0 {
		return nil, fmt.Errorf("CMBlockBufferCopyDataBytes: error %d", st)
	}
	desc := vt.formatDesc(sbuf)
	nalLen := int32(4)
	var params [][]byte
	if desc != 0 {
		var count uint64
		if vt.paramSet(desc, 0, nil, nil, &count, &nalLen) == 0 {
			for i := uint64(0); i < count; i++ {
				var p uintptr
				var size uint64
				if vt.paramSet(desc, i, &p, &size, nil, nil) == 0 && p != 0 && size > 0 {
					params = append(params, unsafe.Slice((*byte)(cocoa.Ptr(p)), size))
				}
			}
		}
	}
	if nalLen != 4 {
		return nil, fmt.Errorf("the encoder wrote %d-byte NAL lengths", nalLen)
	}
	au := avccToAnnexB(nil, avcc)
	if au == nil {
		return nil, errors.New("the encoder wrote a malformed access unit")
	}
	if IsKeyAU(au) && !hasNAL(au, 7) {
		var head []byte
		for _, p := range params {
			head = append(append(head, 0, 0, 0, 1), p...)
		}
		au = append(head, au...)
	}
	return au, nil
}

func (e *vtEncoder) teardown() {
	if e.sess != 0 {
		vt.complete(e.sess, cmTime{})
		vt.invalidate(e.sess)
		vt.cfRelease(e.sess)
		e.sess = 0
	}
}

func (e *vtEncoder) Close() {
	if e.sess == 0 {
		return
	}
	e.teardown()
	e.handler.Release()
}
