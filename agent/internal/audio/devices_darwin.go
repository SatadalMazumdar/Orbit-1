// SPDX-License-Identifier: GPL-3.0-or-later

package audio

// The Mac's audio devices for the dashboard (GET /api/audio, PUT /api/audio/default), ringing an accessory and the
// virtual cable: every Core Audio device as one or two endpoints (macaudio.go), read through the HAL (no
// permission needed).

import (
	"slices"
	"strings"
	"unsafe"
)

var (
	scopeInput = fourCC("inpt")

	propDefaultInput = fourCC("dIn ") // kAudioHardwarePropertyDefaultInputDevice

	transportBuiltIn   = fourCC("bltn")
	transportBluetooth = fourCC("blue")
	transportBLE       = fourCC("blea")
	transportAggregate = fourCC("grup")
	transportAutoAgg   = fourCC("fgrp")
)

// devList is every Core Audio device with its id.
func devList() ([]uint32, []macDev, error) {
	if !coreAudio() {
		return nil, nil, errUnsupported
	}
	a := propAddr{propDevices, scopeGlobal, 0}
	var size uint32
	if err := osErr("list devices", ca.getSize(systemObject, &a, 0, nil, &size)); err != nil {
		return nil, nil, err
	}
	ids := make([]uint32, size/4)
	if len(ids) == 0 {
		return nil, nil, nil
	}
	if err := osErr("list devices", ca.get(systemObject, &a, 0, nil, &size, unsafe.Pointer(&ids[0]))); err != nil {
		return nil, nil, err
	}
	ids = ids[:size/4]
	defIn, _ := getU32(systemObject, propAddr{propDefaultInput, scopeGlobal, 0})
	defOut, _ := getU32(systemObject, propAddr{propDefaultOutput, scopeGlobal, 0})
	streams := func(d, scope uint32) bool {
		st := propAddr{propStreams, scope, 0}
		var n uint32
		return ca.getSize(d, &st, 0, nil, &n) == 0 && n > 0
	}
	devs := make([]macDev, len(ids))
	for i, d := range ids {
		t, _ := getU32(d, propAddr{propTransport, scopeGlobal, 0})
		h, _ := getU32(d, propAddr{propHidden, scopeGlobal, 0})
		devs[i] = macDev{uid: getString(d, propAddr{propUID, scopeGlobal, 0}), name: getString(d, propAddr{propName, scopeGlobal, 0}),
			in: streams(d, scopeInput), out: streams(d, scopeOutput), virtual: t == transportVirtual,
			bt: t == transportBluetooth || t == transportBLE, builtIn: t == transportBuiltIn, hidden: h != 0,
			aggregate: t == transportAggregate || t == transportAutoAgg, defIn: d == defIn, defOut: d == defOut}
	}
	return ids, devs, nil
}

// devByUID is the device id of uid, with flow's streams ("render" / "capture").
func devByUID(uid, flow string) (uint32, macDev, error) {
	ids, devs, err := devList()
	if err != nil {
		return 0, macDev{}, err
	}
	for i, d := range devs {
		if d.uid == uid && !d.hidden && (flow == "render" && d.out || flow == "capture" && d.in) {
			return ids[i], d, nil
		}
	}
	return 0, macDev{}, ErrUnknownEndpoint
}

// Groups lists the Mac's playback and recording devices grouped like Windows' physical devices (macGroups).
func Groups() ([]Group, error) {
	_, devs, err := devList()
	if err != nil {
		return nil, err
	}
	return macGroups(devs), nil
}

// SetDefault makes endpoint id (one of Groups) the default playback device or the default microphone (the
// alert sound device is left alone, as SetOutput does).
func SetDefault(id string) error {
	flow, uid, ok := macEndpoint(id)
	if !ok {
		return ErrUnknownEndpoint
	}
	dev, _, err := devByUID(uid, flow)
	if err != nil {
		return err
	}
	prop := propDefaultOutput
	if flow == "capture" {
		prop = propDefaultInput
	}
	return setU32(systemObject, propAddr{prop, scopeGlobal, 0}, dev)
}

// VirtualMic finds the virtual cable a remote mic plays into (macVirtualMic: BlackHole and the like, installed by
// the user); its id is the cable's playback side. "" when none is installed.
func VirtualMic() (id, name string) {
	_, devs, err := devList()
	if err != nil {
		return "", ""
	}
	if d, ok := macVirtualMic(devs); ok {
		return macOut + d.uid, d.name
	}
	return "", ""
}

// MicName is the name of the microphone StartCapture("") records (the default input device).
func MicName() string {
	if !coreAudio() {
		return ""
	}
	dev, err := getU32(systemObject, propAddr{propDefaultInput, scopeGlobal, 0})
	if err != nil || dev == 0 {
		return ""
	}
	return getString(dev, propAddr{propName, scopeGlobal, 0})
}

// HasOutput reports whether there is a default playback device.
func HasOutput() bool {
	dev, err := defaultOutput()
	return err == nil && dev != 0
}

// Renders lists the playback devices a ring could use (no virtual or aggregate ones), with the Bluetooth address
// of a Bluetooth device (from its UID).
func Renders() []Render {
	_, devs, err := devList()
	if err != nil {
		return nil
	}
	var out []Render
	for _, d := range devs {
		if !d.out || d.hidden || d.virtual || d.aggregate || d.uid == "" || !pickable(d.name, "", "", "") {
			continue
		}
		r := Render{ID: macOut + d.uid, Name: d.name}
		if d.bt {
			r.Addr = macBTAddr(d.uid)
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Render) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// renderUID is the device UID of playback endpoint id ("" = the default output), checked against the devices.
func renderUID(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	flow, uid, ok := macEndpoint(id)
	if !ok || flow != "render" {
		return "", ErrUnknownEndpoint
	}
	if _, _, err := devByUID(uid, flow); err != nil {
		return "", err
	}
	return uid, nil
}

// captureUID is the device UID of recording endpoint id ("" = the default input), checked against the devices.
func captureUID(id string) (string, error) {
	if id == "" {
		return "", nil
	}
	flow, uid, ok := macEndpoint(id)
	if !ok || flow != "capture" {
		return "", ErrUnknownEndpoint
	}
	if _, _, err := devByUID(uid, flow); err != nil {
		return "", err
	}
	return uid, nil
}
