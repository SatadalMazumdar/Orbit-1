// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"context"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// BLE advertisement signal strength (docs/PRESENCE.md 1, walk-away lock in docs/PROTOCOL.md 16) through WinRT's
// Windows.Devices.Bluetooth.Advertisement.BluetoothLEAdvertisementWatcher, in passive mode: Orbit only listens to
// advertisements nearby devices broadcast anyway and keeps, for the scan's length, each sender's address and
// RSSI. Nothing is sent, nothing is stored, payloads aren't read. For a device paired with this PC Windows
// reports its identity address (it resolves the random private addresses of LE-bonded devices), so the readings
// can be matched against PairedBluetooth's IDs. Interface ids and vtable slots are from
// windows.devices.bluetooth.advertisement.h (slots 0–5 are IUnknown + IInspectable).

const (
	slotBLEWatcherPutScanningMode = 12 // IBluetoothLEAdvertisementWatcher
	slotBLEWatcherStart           = 17
	slotBLEWatcherStop            = 18
	slotBLEWatcherAddReceived     = 19
	slotBLEWatcherRemoveReceived  = 20
	slotBLEArgsRSSI               = 6 // IBluetoothLEAdvertisementReceivedEventArgs
	slotBLEArgsAddress            = 7

	bleScanningModePassive = 0
	bleMaxScan             = 30 * time.Second
)

var (
	iidIBLEWatcher = mustGUID("{A6AC336F-F3D3-4297-8D6C-C81EA6623F40}")
	// TypedEventHandler<BluetoothLEAdvertisementWatcher, BluetoothLEAdvertisementReceivedEventArgs>: the
	// parameterised interface id WinRT derives from its signature (the pinterface SHA-1 of
	// "pinterface({9de1c534-…};rc(…BluetoothLEAdvertisementWatcher;{a6ac336f-…});rc(…ReceivedEventArgs;{27987ddf-…}))").
	iidBLEReceivedHandler = mustGUID("{90EB4ECA-D465-5EA0-A61C-033C8C5ECEF2}")
	iidIAgileObject       = mustGUID("{94EA2B94-E9CC-49E0-C0FF-EE64CA8F5B90}")

	bleMu   sync.Mutex // one scan at a time
	bleSink struct {
		sync.Mutex
		readings map[string][]int
	}
	bleHandlerObj  comObject
	bleHandlerVtbl [6]uintptr
	bleHandlerOnce sync.Once
)

// bleHandler is the Received delegate: a static Go COM object (AddRef/Release no-ops) whose Invoke runs on a
// WinRT thread-pool thread and records (address, RSSI) into bleSink while a scan is on.
func bleHandler() *comObject {
	bleHandlerOnce.Do(func() {
		one := syscall.NewCallback(func(this uintptr) uintptr { return 1 })
		qi := syscall.NewCallback(func(this unsafe.Pointer, riid *windows.GUID, out *unsafe.Pointer) uintptr {
			if *riid != iidIUnknown && *riid != iidBLEReceivedHandler && *riid != iidIAgileObject {
				*out = nil
				return eNoInterface
			}
			*out = this
			return 0
		})
		invoke := syscall.NewCallback(func(this, sender, args unsafe.Pointer) uintptr {
			if args == nil {
				return 0
			}
			var rssi int16
			var addr uint64
			if int32(comCall(args, slotBLEArgsRSSI, uintptr(unsafe.Pointer(&rssi)))) < 0 ||
				int32(comCall(args, slotBLEArgsAddress, uintptr(unsafe.Pointer(&addr)))) < 0 || addr == 0 {
				return 0
			}
			bleSink.Lock()
			if bleSink.readings != nil && rssi < 0 && rssi > -127 {
				k := bleAddrKey(addr)
				if r := bleSink.readings[k]; len(r) < 512 {
					bleSink.readings[k] = append(r, int(rssi))
				}
			}
			bleSink.Unlock()
			return 0
		})
		bleHandlerVtbl = [6]uintptr{qi, one, one, invoke}
		bleHandlerObj.vtbl = &bleHandlerVtbl
	})
	return &bleHandlerObj
}

// bleAddrKey is the 48-bit address as 12 upper-case hex digits, the form of BTDevice.ID after "bt:".
func bleAddrKey(a uint64) string { return fmt.Sprintf("%012X", a&0xFFFFFFFFFFFF) }

// BLERSSI listens to BLE advertisements for d (at most 30 s, or until ctx ends) and returns every RSSI reading
// (dBm) per sender address (12 hex digits, as in BTDevice.ID). ErrUnsupported without a Bluetooth LE radio.
func BLERSSI(ctx context.Context, d time.Duration) (map[string][]int, error) {
	d = min(d, bleMaxScan)
	bleMu.Lock()
	defer bleMu.Unlock()
	var out map[string][]int
	err := withWinRT(func() error {
		cls, err := newHString("Windows.Devices.Bluetooth.Advertisement.BluetoothLEAdvertisementWatcher")
		if err != nil {
			return err
		}
		var obj unsafe.Pointer
		hr, _, _ := procRoActivateInstance.Call(uintptr(cls), uintptr(unsafe.Pointer(&obj)))
		cls.free()
		if err := hrErr("RoActivateInstance BluetoothLEAdvertisementWatcher", hr); err != nil {
			return err
		}
		defer release(obj)
		w, err := queryInterface(obj, &iidIBLEWatcher)
		if err != nil {
			return err
		}
		defer release(w)
		comCall(w, slotBLEWatcherPutScanningMode, bleScanningModePassive)
		var token int64
		if err := hrErr("BluetoothLEAdvertisementWatcher.add_Received",
			comCall(w, slotBLEWatcherAddReceived, uintptr(unsafe.Pointer(bleHandler())), uintptr(unsafe.Pointer(&token)))); err != nil {
			return err
		}
		defer comCall(w, slotBLEWatcherRemoveReceived, uintptr(token))
		bleSink.Lock()
		bleSink.readings = map[string][]int{}
		bleSink.Unlock()
		defer func() {
			bleSink.Lock()
			out, bleSink.readings = bleSink.readings, nil
			bleSink.Unlock()
		}()
		if hr := comCall(w, slotBLEWatcherStart); int32(hr) < 0 {
			// No LE radio, radio off, or Bluetooth access denied (the watcher then reports Aborted).
			return fmt.Errorf("%w: %v", ErrUnsupported, hrErr("BluetoothLEAdvertisementWatcher.Start", hr))
		}
		defer comCall(w, slotBLEWatcherStop)
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
		case <-t.C:
		}
		return nil
	})
	return out, err
}
