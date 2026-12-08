// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"testing"
	"time"
)

// feed sends frames at fps for d: each captured at the phone clock (another origin) and arriving delay later.
func feed(r *mirrorRate, now *time.Time, d time.Duration, bytes int, delay func(i int) time.Duration) {
	const origin = 7_000_000_000 // µs between the two clocks
	for i := 0; i < int(d/(20*time.Millisecond)); i++ {
		*now = now.Add(20 * time.Millisecond)
		capUs := now.Add(-delay(i)).UnixMicro() - origin
		r.frame(capUs, 0, *now, bytes)
		if i%12 == 11 {
			r.tick(*now)
		}
	}
	r.tick(*now)
}

func TestMirrorRateSteady(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newMirrorRate(6000, now)
	feed(&r, &now, 10*time.Second, 10000, func(int) time.Duration { return 30 * time.Millisecond })
	if r.kbps != 6000 || r.queue != 0 {
		t.Errorf("a steady link: %d kbps, queue %v", r.kbps, r.queue)
	}
}

func TestMirrorRateCutsAndRecovers(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newMirrorRate(6000, now)
	feed(&r, &now, 2*time.Second, 10000, func(int) time.Duration { return 30 * time.Millisecond }) // 4 Mbit/s arrives
	// the link carries less: each picture 10 ms later than the one before
	feed(&r, &now, 600*time.Millisecond, 10000, func(i int) time.Duration { return 30*time.Millisecond + time.Duration(i)*10*time.Millisecond })
	if r.kbps >= 6000 {
		t.Fatalf("no cut for a %v queue", r.queue)
	}
	if r.kbps > 4000*85/100 {
		t.Errorf("cut to %d, more than 85%% of the 4000 kbps that arrived", r.kbps)
	}
	cut := r.kbps
	// a long backlog: cut deeper (half of what arrives) — but not twice within mirrorCutEvery
	r.frame(now.Add(-2*time.Second).UnixMicro()-7_000_000_000, 0, now, 10000)
	r.tick(now.Add(100 * time.Millisecond))
	if r.kbps != cut {
		t.Errorf("cut again within %v: %d", mirrorCutEvery, r.kbps)
	}
	now = now.Add(time.Second)
	r.frame(now.Add(-2*time.Second).UnixMicro()-7_000_000_000, 0, now, 10000)
	r.tick(now)
	if r.kbps >= cut {
		t.Errorf("no second cut for a 2 s backlog: %d", r.kbps)
	}
	// the backlog drains: calm raises it again, never past what was asked
	feed(&r, &now, 60*time.Second, 10000, func(int) time.Duration { return 30 * time.Millisecond })
	if r.kbps != 6000 {
		t.Errorf("not back to what was asked: %d", r.kbps)
	}
}

func TestMirrorRateFloor(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newMirrorRate(2000, now)
	feed(&r, &now, 30*time.Second, 100, func(i int) time.Duration { return time.Duration(i) * 20 * time.Millisecond })
	if r.kbps != mirrorMinKbps {
		t.Errorf("floor: %d", r.kbps)
	}
}

func TestOffsetMin(t *testing.T) {
	var m offsetMin
	now := time.Unix(0, 0)
	if _, ok := m.get(); ok {
		t.Fatal("empty window has a value")
	}
	m.add(-5*time.Second, now) // two clocks: offsets may be negative
	m.add(-4*time.Second, now.Add(time.Second))
	if v, _ := m.get(); v != -5*time.Second {
		t.Errorf("min %v", v)
	}
	m.add(-3*time.Second, now.Add(mirrorBaseSpan))
	if v, _ := m.get(); v != -5*time.Second { // the previous span still counts
		t.Errorf("min after one span %v", v)
	}
	m.add(-3*time.Second, now.Add(2*mirrorBaseSpan))
	if v, _ := m.get(); v != -3*time.Second {
		t.Errorf("min after two spans %v", v)
	}
}

func TestLinkKind(t *testing.T) {
	for serial, want := range map[string]string{
		"100.64.9.1:41237":                      "tailscale",
		"192.168.1.37:42319":                    "wifi",
		"127.0.0.1:5555":                        "local",
		"emulator-5554":                         "local",
		"R58M123ABC":                            "usb",
		"adb-DIJB-9LXs7n._adb-tls-connect._tcp": "wifi",
	} {
		if got := linkKind(serial); got != want {
			t.Errorf("linkKind(%q) = %q, want %q", serial, got, want)
		}
	}
}

// One late burst (the phone's encoder hiccuped, then caught up) isn't congestion: no cut.
func TestMirrorRateIgnoresBurst(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newMirrorRate(6000, now)
	feed(&r, &now, 2*time.Second, 10000, func(int) time.Duration { return 30 * time.Millisecond })
	feed(&r, &now, 2*time.Second, 10000, func(i int) time.Duration {
		if i >= 30 && i < 34 { // four pictures 400 ms late
			return 430 * time.Millisecond
		}
		return 30 * time.Millisecond
	})
	if r.kbps != 6000 {
		t.Errorf("cut to %d for one late burst", r.kbps)
	}
}

// A slow encoder (each picture longer inside it, by the capture's own count) isn't a slow link: no cut.
func TestMirrorRateSlowEncoder(t *testing.T) {
	now := time.Unix(1000, 0)
	r := newMirrorRate(6000, now)
	for i := 0; i < 300; i++ {
		now = now.Add(20 * time.Millisecond)
		enc := 30 + (i%50)*6 // 30–324 ms in the encoder
		r.frame(now.Add(-time.Duration(enc+20)*time.Millisecond).UnixMicro()-7_000_000_000, enc, now, 10000)
		if i%12 == 11 {
			r.tick(now)
		}
	}
	if r.kbps != 6000 || r.queue > time.Millisecond {
		t.Errorf("cut to %d (queue %v) for the encoder's own delay", r.kbps, r.queue)
	}
}
