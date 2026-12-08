// SPDX-License-Identifier: GPL-3.0-or-later

package platform

import (
	"fmt"
	"time"

	"orbit/internal/cocoa"
)

// The Mac island's clock (island.showTime; the shape and the style's parsing in islandclockmac.go). Each display's
// resting shape shows it while the island is on, nothing else is drawn there (a card, wings, a call) and no
// full-screen app covers it. The label's text changes on the minute without a rebuild (mxClockTick).

// mxClock is the clock's main-thread state: the user's style (read at most once a minute, like the Windows bar's)
// and what each display's resting shape was built with.
var mxClock struct {
	at    time.Time
	style clockStyle
	built map[*mxDisp]mxClockBuilt
}

// mxClockBuilt is a display's resting content: what it was built for (mxClockSig, "" = no clock), its box and its
// time label (retained; 0 = none).
type mxClockBuilt struct {
	sig   string
	box   ID
	label ID
}

// mxClockStyleNow is the user's time style (System Settings → General → Date & Time: the 24-hour switch, and the
// region's format): NSDateFormatter's short time style; unreadable = the 24-hour clock.
func mxClockStyleNow(now time.Time) clockStyle {
	if !mxClock.at.IsZero() && now.Sub(mxClock.at) < time.Minute && now.After(mxClock.at) {
		return mxClock.style
	}
	f := ""
	cocoa.Pool(func() {
		df := cocoa.New("NSDateFormatter")
		if df == 0 {
			return
		}
		cocoa.Send(df, "setLocale:", cocoa.Send(cocoa.Class("NSLocale"), "autoupdatingCurrentLocale"))
		cocoa.Send(df, "setDateStyle:", uint64(0)) // NSDateFormatterNoStyle
		cocoa.Send(df, "setTimeStyle:", uint64(1)) // NSDateFormatterShortStyle
		f = cocoa.GoString(cocoa.Send(df, "dateFormat"))
		cocoa.Release(df)
	})
	mxClock.at, mxClock.style = now, clockStyleICU(f)
	return mxClock.style
}

// mxClockShows: d's resting shape shows the time (the setting is on, and neither a call nor a full-screen app is
// there).
func mxClockShows(d *mxDisp) bool {
	return mxw.prefs.On && mxw.prefs.ShowTime && !d.callOn && !d.quiet
}

// mxRestShape is d's resting shape: the clock's while it shows there, else behind the notch (swelling while the
// pointer rests there) or the invisible pill.
func mxRestShape(d *mxDisp) iRect {
	if mxClockShows(d) {
		return mxClockRect(d.tuck, mxClockStyleNow(time.Now()))
	}
	return d.tuck.rest(d.zone.resting())
}

// mxClockSig is what d's clock is built from ("" = no clock there): its style and shape.
func mxClockSig(d *mxDisp) string {
	if !mxClockShows(d) {
		return ""
	}
	c := mxClockStyleNow(time.Now())
	return fmt.Sprintf("%+v %v %v", c, mxClockRect(d.tuck, c), d.tuck.Pill)
}

// mxClockStale: d's resting content isn't what it should show now (the clock came, went or changed style, or other
// content replaced it).
func mxClockStale(d *mxDisp) bool {
	b := mxClock.built[d]
	want := mxClockSig(d)
	if b.sig != want {
		return true
	}
	if want == "" {
		return false
	}
	i := d.p.boxes.current()
	return i < 0 || d.p.boxes[i].view != b.box
}

// mxClockFill puts the time in box, d's new resting content (from mxRestBuild), when the clock shows there, and
// remembers what it was built with.
func mxClockFill(d *mxDisp, box ID) {
	if mxClock.built == nil {
		mxClock.built = map[*mxDisp]mxClockBuilt{}
	}
	if old := mxClock.built[d]; old.label != 0 {
		cocoa.Release(old.label)
	}
	b := mxClockBuilt{sig: mxClockSig(d), box: box}
	if b.sig != "" {
		now := time.Now()
		c := mxClockStyleNow(now)
		r := mxClockRect(d.tuck, c)
		x, w, centred := mxClockLabel(d.tuck, r.w())
		align := int64(1) // right (NSTextAlignment on macOS: 1 right, 2 centre)
		if centred {
			align = 2
		}
		b.label = cocoa.Retain(mxLabel(box, mxFr(x, (r.h()-16)/2, w, 16), islandClock(now, c), mxWingsText, mxSemibold,
			cocoa.RGB(0xF5, 0xF5, 0xF7), true, align))
	}
	mxClock.built[d] = b
}

// mxClockTick shows the time at now in every clock built (a label replaced since keeps its own copy, unseen).
func mxClockTick(now time.Time) {
	for _, b := range mxClock.built {
		if b.label != 0 {
			cocoa.Send(b.label, "setStringValue:", cocoa.String(islandClock(now, mxClockStyleNow(now))))
		}
	}
}

// mxClockNext is when the clock next changes (0 = no clock shows).
func mxClockNext(now time.Time) time.Duration {
	for d, b := range mxClock.built {
		if b.label != 0 && mxClockShows(d) {
			return clockNextTick(now)
		}
	}
	return 0
}
