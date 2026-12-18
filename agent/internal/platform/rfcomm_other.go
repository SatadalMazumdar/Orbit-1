// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows && !darwin && !linux

package platform

import (
	"context"
	"net"
)

// BTAddr is a Bluetooth device address as net.Addr ("AA:BB:CC:DD:EE:FF").
type BTAddr string

func (a BTAddr) Network() string { return "bluetooth" }
func (a BTAddr) String() string  { return string(a) }

// ListenRFCOMM: Bluetooth serving exists on Windows and the Mac only.
func ListenRFCOMM(uuid, name string) (net.Listener, error) {
	return nil, ErrUnsupported
}

// BluetoothRadioAddr: no radio here.
func BluetoothRadioAddr() string { return "" }

// BluetoothRadio: no radio here.
func BluetoothRadio() BTRadio { return BTRadio{} }

// BondedPhones: none here.
func BondedPhones(ctx context.Context) ([]BTDevice, error) { return nil, ErrUnsupported }
