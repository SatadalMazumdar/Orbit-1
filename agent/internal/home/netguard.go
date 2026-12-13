// SPDX-License-Identifier: GPL-3.0-or-later

package home

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// Where Home may connect. Devices (Tuya, cameras, a Hue bridge) are on the home network only. A Home Assistant the
// user names may also be on this PC or on the internet (their own domain), but never on a link-local address (where
// cloud metadata services answer) or a multicast one. The check runs on the address actually dialled, after DNS,
// so a name can't be pointed somewhere else between the check and the connection.

// metadataAddr reports the cloud metadata services' addresses (169.254.169.254, fd00:ec2::254).
func metadataAddr(a netip.Addr) bool {
	a = a.Unmap()
	return a == netip.MustParseAddr("169.254.169.254") || a == netip.MustParseAddr("fd00:ec2::254")
}

// LANAddr: a private or link-local address that isn't a metadata service.
func LANAddr(a netip.Addr) bool {
	a = a.Unmap()
	return (a.IsPrivate() || a.IsLinkLocalUnicast()) && !metadataAddr(a)
}

// PublicOK: an address a user-named server (Home Assistant) may have: the home network, this PC, or the internet;
// not link-local (metadata services live there), multicast or unspecified.
func PublicOK(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsValid() && !metadataAddr(a) && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast() && !a.IsMulticast() &&
		!a.IsUnspecified() && !a.IsInterfaceLocalMulticast()
}

// errBlocked is a refused address.
var errBlocked = errors.New("Home doesn't connect to that address")

// GuardedDialer is a dialer that only connects to addresses ok accepts (checked on the resolved address).
func GuardedDialer(ok func(netip.Addr) bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !ok(ap.Addr()) {
				return errBlocked
			}
			return nil
		}}
	return d.DialContext
}
