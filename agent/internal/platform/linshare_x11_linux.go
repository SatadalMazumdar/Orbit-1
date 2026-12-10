// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// The X11 connection of shared mouse and keyboard (linsharex11.go speaks the protocol): opened on first use, kept,
// dropped on an error and opened again at most every two seconds. Its last error is what ShareNeeds tells the
// person ("linux-x11").

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	lxXWait    = time.Second     // one round trip at most
	lxXRetry   = 2 * time.Second // a failed connection is tried again after this
	lxXAuthMax = 1 << 20
)

var lxX struct {
	sync.Mutex
	c      *xwConn
	err    string
	next   time.Time
	hidden bool
}

// lxXDial connects to DISPLAY with the cookie from XAUTHORITY (or ~/.Xauthority).
func lxXDial() (*xwConn, error) {
	importSessionEnv()
	d, err := xwParseDisplay(os.Getenv("DISPLAY"))
	if err != nil {
		return nil, err
	}
	var c net.Conn
	if d.Network == "unix" {
		c, err = net.DialTimeout("unix", d.Addr, lxXWait)
		if err != nil && strings.HasPrefix(d.Addr, "/tmp/.X11-unix/") {
			c, err = net.DialTimeout("unix", "@"+d.Addr, lxXWait) // the abstract socket of the same name
		}
	} else {
		c, err = net.DialTimeout("tcp", d.Addr, lxXWait)
	}
	if err != nil {
		return nil, errors.New("no X display at " + os.Getenv("DISPLAY"))
	}
	var name string
	var data []byte
	file := os.Getenv("XAUTHORITY")
	if file == "" {
		if home, err := os.UserHomeDir(); err == nil {
			file = filepath.Join(home, ".Xauthority")
		}
	}
	if file != "" {
		if st, err := os.Stat(file); err == nil && st.Size() <= lxXAuthMax {
			if b, err := os.ReadFile(file); err == nil {
				host, _ := os.Hostname()
				name, data, _ = xwAuth(b, d.Number, host)
			}
		}
	}
	x, err := xwHandshake(c, name, data, lxXWait)
	if err != nil {
		c.Close()
		return nil, err
	}
	return x, nil
}

// lxXDo runs f on the connection (opening it when needed). The lock is held: f is one short request.
func lxXDo(f func(x *xwConn) error) error {
	lxX.Lock()
	defer lxX.Unlock()
	if lxX.c == nil {
		if time.Now().Before(lxX.next) {
			return errors.New(lxX.err)
		}
		x, err := lxXDial()
		if err != nil {
			lxX.err, lxX.next = shortXErr(err), time.Now().Add(lxXRetry)
			return err
		}
		lxX.c, lxX.err, lxX.hidden = x, "", false
	}
	if err := f(lxX.c); err != nil {
		var xe *xwError
		if errors.As(err, &xe) {
			return err // the request failed, the connection is fine
		}
		lxX.c.Close()
		lxX.c, lxX.err, lxX.next, lxX.hidden = nil, shortXErr(err), time.Now().Add(lxXRetry), false
		return err
	}
	return nil
}

func shortXErr(err error) string {
	s := err.Error()
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// lxXErr is the last error reaching the display ("" = connected, or not tried).
func lxXErr() string {
	lxX.Lock()
	defer lxX.Unlock()
	if lxX.c != nil {
		return ""
	}
	return lxX.err
}

// lxXCursor hides or shows the pointer (paired: XFIXES counts hides per connection).
func lxXCursor(hide bool) {
	lxXDo(func(x *xwConn) error {
		if lxX.hidden == hide {
			return nil
		}
		if err := x.HideCursor(hide); err != nil {
			var xe *xwError
			if errors.As(err, &xe) || strings.Contains(err.Error(), "XFIXES") {
				return nil // no XFIXES: the pointer just stays visible
			}
			return err
		}
		lxX.hidden = hide
		return nil
	})
}
