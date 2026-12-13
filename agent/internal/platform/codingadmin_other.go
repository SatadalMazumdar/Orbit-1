// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package platform

import "net/netip"

// RunCodingAdmin: Windows only (Coding mode's elevated CPU settings).
func RunCodingAdmin(args []string) error { return ErrUnsupported }

// LoopbackPeerPID: Windows only; elsewhere the caller's pid can't be verified.
func LoopbackPeerPID(client, server netip.AddrPort) (int, error) { return 0, ErrUnsupported }
