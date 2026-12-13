// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RunCodingAdmin starts this Orbit.exe as `Orbit.exe coding-admin <args>` through Windows' UAC prompt and waits for
// it (Coding mode's CPU settings on a plan that refuses them without admin rights). args are GUIDs, numbers and
// "-" only (codingmode.ParseAdminArgs checks them again in the elevated process); anything else is refused here.
func RunCodingAdmin(args []string) error {
	for _, a := range args {
		if a == "" || strings.ContainsFunc(a, func(r rune) bool { return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r == '-') }) {
			return errors.New("coding-admin: bad argument")
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	err = runElevated(exe, "coding-admin "+strings.Join(args, " "), 2*time.Minute)
	if errors.Is(err, errUACDeclined) {
		return ErrCodingAdminDeclined
	}
	return err
}

// LoopbackPeerPID is the process at the client end of a loopback TCP connection (client → server, IPv4), from
// Windows' TCP table: who really called, whatever the request says.
func LoopbackPeerPID(client, server netip.AddrPort) (int, error) {
	if !client.Addr().Unmap().Is4() || !server.Addr().Unmap().Is4() || !client.Addr().Unmap().IsLoopback() {
		return 0, errors.New("only IPv4 loopback is supported")
	}
	pid, err := tcpOwnerPID(client, server)
	return int(pid), err
}
