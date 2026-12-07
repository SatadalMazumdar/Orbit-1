// SPDX-License-Identifier: GPL-3.0-or-later

package server

import "time"

// mirrorRate keeps a phone's screen close to real time (PROTOCOL 24, "Keeping up"). Orbit's framed capture stamps
// each picture with the phone's clock and how long it took to come out of the encoder; arrival minus both is the
// link's delay plus an unknown clock offset (a slow encoder isn't the link's fault: less bitrate won't help it), so its
// lowest value over the last minute is the delay of an empty link, and anything above it is what queues in adb,
// the phone's and this PC's network buffers (or in the phone's encoder). Pictures already in those buffers can't be dropped (adb is one
// TCP stream): the only cure is sending less. A queue that holds for a whole tick (every picture in it late, not
// one burst after a hiccup of the phone's encoder) cuts the bitrate to what the link delivered (deeper the longer
// the queue, so it drains); two calm seconds raise it again, up to what the viewer asked for. Pure: the stream feeds
// it the clock.
type mirrorRate struct {
	asked, kbps int

	base      offsetMin
	queue     time.Duration // the latest picture's queueing delay
	low       time.Duration // the lowest since the last tick: what held for the whole tick
	lowSet    bool
	win       time.Time // the delivery window's start
	winBytes  int
	deliv     int // kbps that arrived in the last window
	calm, cut time.Time
}

const (
	mirrorMinKbps   = 400
	mirrorQueueHigh = 150 * time.Millisecond // a queue this long is congestion
	mirrorQueueLow  = 60 * time.Millisecond  // below this the link keeps up
	mirrorQueueDeep = 600 * time.Millisecond // a backlog: cut to half of what arrives, so it drains quickly
	mirrorCutEvery  = 700 * time.Millisecond // at most one cut per this (the last one needs time to show)
	mirrorCalmRaise = 2 * time.Second        // this long without a queue raises the bitrate
	mirrorBaseSpan  = 30 * time.Second       // the empty-link delay is the lowest of the last 30–60 s
	mirrorDelivWin  = 500 * time.Millisecond // delivery rate window
)

// A framed capture repeats a still picture every 100 ms and sends an info packet each second, so silence means the
// link stalled. Tests shorten them.
var (
	mirrorStallInfo = 1500 * time.Millisecond // this quiet: the viewer says so instead of showing a frozen picture
	mirrorStallDead = 8 * time.Second         // this quiet: the connection is gone, connect again
)

// offsetMin is the lowest offset seen over the last one or two spans (offsets may be negative: two clocks).
type offsetMin struct {
	cur, prev       time.Duration
	hasCur, hasPrev bool
	at              time.Time
}

func (m *offsetMin) add(v time.Duration, now time.Time) {
	if now.Sub(m.at) >= mirrorBaseSpan {
		m.prev, m.hasPrev, m.cur, m.hasCur, m.at = m.cur, m.hasCur, 0, false, now
	}
	if !m.hasCur || v < m.cur {
		m.cur, m.hasCur = v, true
	}
}

func (m *offsetMin) get() (time.Duration, bool) {
	switch {
	case m.hasCur && m.hasPrev:
		return min(m.cur, m.prev), true
	case m.hasCur:
		return m.cur, true
	}
	return m.prev, m.hasPrev
}

func newMirrorRate(kbps int, now time.Time) mirrorRate {
	return mirrorRate{asked: kbps, kbps: kbps, win: now, calm: now}
}

// frame: a picture captured at the phone's capUs, taken from its encoder encMs later, arrived at now, n bytes.
func (r *mirrorRate) frame(capUs int64, encMs int, now time.Time, n int) {
	off := time.Duration(now.UnixMicro()-capUs)*time.Microsecond - time.Duration(encMs)*time.Millisecond
	r.base.add(off, now)
	b, _ := r.base.get()
	r.queue = max(0, off-b)
	if !r.lowSet || r.queue < r.low {
		r.low, r.lowSet = r.queue, true
	}
	r.winBytes += n
}

// tick runs the bitrate (every mirrorTick); true when kbps changed.
func (r *mirrorRate) tick(now time.Time) bool {
	if el := now.Sub(r.win); el >= mirrorDelivWin {
		r.deliv = int(int64(r.winBytes) * 8 * int64(time.Second) / 1000 / int64(el))
		r.win, r.winBytes = now, 0
	}
	peak := r.queue // no picture since the last tick: the latest one's queue still holds
	if r.lowSet {
		peak = r.low
	}
	r.lowSet = false
	old := r.kbps
	switch {
	case peak >= mirrorQueueHigh:
		r.calm = now
		if now.Sub(r.cut) < mirrorCutEvery {
			break
		}
		r.cut = now
		to := r.kbps * 3 / 4
		if r.deliv > 0 {
			k := 85
			if peak >= mirrorQueueDeep {
				k = 50
			}
			to = min(to, r.deliv*k/100)
		}
		r.kbps = max(mirrorMinKbps, min(r.kbps, to))
	case peak > mirrorQueueLow:
		r.calm = now // not calm, not congested: hold
	case now.Sub(r.calm) >= mirrorCalmRaise:
		r.calm = now
		r.kbps = min(r.asked, max(r.kbps*6/5, r.kbps+200))
	}
	return r.kbps != old
}
