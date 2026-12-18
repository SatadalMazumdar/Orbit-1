// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/model"
	"orbit/internal/platform"
	"orbit/internal/sharemouse"
)

// brightFakes replaces the operating system's part of the brightness keys for one test.
type brightFakes struct {
	mu    sync.Mutex
	own   bool
	steps []int
	slow  chan struct{} // not nil: each change waits for a value
}

func useBrightFakes(t *testing.T) *brightFakes {
	t.Helper()
	b := &brightFakes{own: true}
	oOwn, oStep := brightOwn, brightStep
	brightOwn = func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.own }
	brightStep = func(n int) (platform.BrightResult, error) {
		b.mu.Lock()
		b.steps = append(b.steps, n)
		slow := b.slow
		b.mu.Unlock()
		if slow != nil {
			<-slow
		}
		return platform.BrightResult{Screen: "Test screen", Level: 0.5, How: platform.BrightDDC}, nil
	}
	t.Cleanup(func() { brightOwn, brightStep = oOwn, oStep })
	return b
}

func (b *brightFakes) all() []int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]int(nil), b.steps...)
}

// The keys are left alone on the built-in screen and with the switch off, change the monitor the pointer is on
// here, and go to the PC the mouse is on.
func TestBrightKeysFollowThePointer(t *testing.T) {
	bf := useBrightFakes(t)
	h := &fakeShareHost{}
	var bURL atomic.Pointer[string]
	bURL.Store(new(string))
	useShareHost(t, h, func() []model.Device {
		host, port, _ := net.SplitHostPort(strings.TrimPrefix(*bURL.Load(), "http://"))
		p, _ := strconv.Atoi(port)
		return []model.Device{{ID: "lap1", Name: "Laptop", Kind: "laptop", OS: "windows", Source: "agent", Agent: true, Online: true, Host: host, Port: p}}
	})
	b := newShareFeat(t, &fakeScreen{})
	u := dragPeerServer(t, b, "lap1").URL
	bURL.Store(&u)
	a := newShareFeat(t, &fakeScreen{})
	a.srv.opt.Client = http.DefaultClient
	a.cfg.Update(func(c *config.Config) error {
		c.ShareMouse.On = true
		c.ShareMouse.Places = []config.SharePlace{{ID: "lap1", Screen: 0, Edge: "top", At: 200}}
		return nil
	})

	// Here, on the built-in screen: the system's.
	if a.srv.brightKey(true) || len(bf.all()) != 0 {
		t.Fatalf("a press on the built-in screen was taken: %v", bf.all())
	}
	// Here, on an external monitor: taken, and that monitor changes.
	bf.mu.Lock()
	bf.own = false
	bf.mu.Unlock()
	if !a.srv.brightKey(false) {
		t.Fatal("a press on an external monitor was left to the system")
	}
	waitUntil(t, func() bool { got := bf.all(); return len(got) == 1 && got[0] == -1 })
	// The switch off: the system's again.
	a.cfg.Update(func(c *config.Config) error { c.ShareMouse.BrightOff = true; return nil })
	if a.srv.brightKey(true) {
		t.Fatal("a press was taken with the switch off")
	}
	a.cfg.Update(func(c *config.Config) error { c.ShareMouse.BrightOff = false; return nil })

	// A held key: presses add up while the monitor is busy, and no change is bigger than brightMaxSteps.
	waitUntil(t, func() bool { bs := a.srv.brightSt(); bs.mu.Lock(); defer bs.mu.Unlock(); return !bs.running })
	slow := make(chan struct{})
	bf.mu.Lock()
	bf.slow = slow
	bf.mu.Unlock()
	a.srv.brightKey(true)
	waitUntil(t, func() bool { return len(bf.all()) == 2 }) // the monitor is busy with this one
	for range 9 {
		a.srv.brightKey(true)
	}
	slow <- struct{}{}
	waitUntil(t, func() bool { return len(bf.all()) == 3 })
	bf.mu.Lock()
	bf.slow = nil
	bf.mu.Unlock()
	slow <- struct{}{}
	if got := bf.all(); got[1] != 1 || got[2] != brightMaxSteps {
		t.Fatalf("a held key changed the monitor by %v, want 1 then %d", got[1:], brightMaxSteps)
	}
	waitUntil(t, func() bool { bs := a.srv.brightSt(); bs.mu.Lock(); defer bs.mu.Unlock(); return !bs.running })

	// The mouse on the other PC: the press goes there, whatever screen the pointer was left on here.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h.mu.Lock()
	h.pos = sharemouse.Point{X: 800, Y: 600}
	h.mu.Unlock()
	go a.srv.watchShareMouse(ctx)
	st := a.srv.smState()
	waitUntil(t, func() bool {
		a.srv.shareKick()
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.running && len(st.current) == 1
	})
	waitUntil(t, func() bool { l, _ := st.links["lap1"].(*pcLink); return l != nil && l.state() == "ready" })
	h.mu.Lock()
	h.pos = sharemouse.Point{X: 220, Y: 0}
	h.mu.Unlock()
	waitUntil(t, func() bool { ph, id := st.m.Where(); return ph == sharemouse.Away && id == "lap1" })
	bf.mu.Lock()
	bf.own, bf.steps = true, nil
	bf.mu.Unlock()
	if !a.srv.brightKey(false) {
		t.Fatal("a press with the mouse on the other PC was left to this PC's screen")
	}
	waitUntil(t, func() bool { got := bf.all(); return len(got) == 1 && got[0] == -1 })

	// The other PC's switch off: it changes no screen for this PC's keys.
	b.cfg.Update(func(c *config.Config) error { c.ShareMouse.BrightOff = true; return nil })
	a.srv.brightKey(true)
	time.Sleep(100 * time.Millisecond)
	if got := bf.all(); len(got) != 1 {
		t.Fatalf("a PC with its switch off changed a screen: %v", got)
	}
	b.cfg.Update(func(c *config.Config) error { c.ShareMouse.BrightOff = false; return nil })

	// A PC with an older Orbit: this PC's own screen, as before.
	l := st.links["lap1"].(*pcLink)
	l.peerV.Store(shareHelloDrag)
	if a.srv.brightKey(true) {
		t.Fatal("a press was taken for a PC that doesn't understand it")
	}
	time.Sleep(50 * time.Millisecond)
	if got := bf.all(); len(got) != 1 {
		t.Fatalf("a screen changed for a PC that doesn't understand: %v", got)
	}
}
