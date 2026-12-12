// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"slices"
	"testing"

	"orbit/internal/audio"
	"orbit/internal/platform"
)

// PROTOCOL 29.7: the phone's earbuds are an output here → play there directly; a Bluetooth default moves away
// while a phone listens, and comes back.
func TestListenRoute(t *testing.T) {
	outs := []audio.Output{{ID: "spk", Name: "Speakers (Realtek)", Default: true}, {ID: "bud", Name: "Headphones (Buds Air 5)"}}
	oldO, oldS, oldR := audioOutputs, audioSetOutput, audioRenders
	t.Cleanup(func() { audioOutputs, audioSetOutput, audioRenders = oldO, oldS, oldR })
	audioOutputs = func() ([]audio.Output, error) { return outs, nil }
	audioSetOutput = func(id string) error {
		for i := range outs {
			outs[i].Default = outs[i].ID == id
		}
		return nil
	}
	audioRenders = func() []audio.Render { return []audio.Render{{ID: "bud", Addr: "0200000000A1"}} }

	if o, ok := sameOutput(outs, renderAddrs(), "02:00:00:00:00:a1", ""); !ok || o.ID != "bud" {
		t.Fatalf("by address %v %v", o, ok)
	}
	if o, ok := sameOutput(outs, renderAddrs(), "", "Buds Air 5"); !ok || o.ID != "bud" {
		t.Fatalf("by name %v %v", o, ok)
	}
	if _, ok := sameOutput(outs, renderAddrs(), "11:22:33:44:55:66", "Pixel Buds"); ok {
		t.Fatal("matched other earbuds")
	}

	e := newEnv(t, nil)
	name, ok := e.srv.listenDirect("android-1", "02:00:00:00:00:A1", "")
	if !ok || name != "Headphones (Buds Air 5)" || !outs[1].Default {
		t.Fatalf("direct %q %v %+v", name, ok, outs)
	}
	if !e.srv.plink().stopLink("android-1", "listen", "") || !outs[0].Default {
		t.Fatalf("stop didn't switch back %+v", outs)
	}

	audioSetOutput("bud") // this PC plays on the earbuds; a phone listens to something else
	undo := listenAway()
	if !outs[0].Default {
		t.Fatalf("away %+v", outs)
	}
	undo()
	if !outs[1].Default {
		t.Fatalf("away undo %+v", outs)
	}
}

// A phone listening to this PC's sound shows like a screen session does: a security notification and the share
// banner ("… is listening to this PC's sound", with Stop), gone when the link ends (dashboard-media 2).
func TestListenShowsOnThisPC(t *testing.T) {
	outs := []audio.Output{{ID: "spk", Name: "Speakers", Default: true}, {ID: "bud", Name: "Headphones (Buds)"}}
	oldO, oldS, oldR := audioOutputs, audioSetOutput, audioRenders
	t.Cleanup(func() { audioOutputs, audioSetOutput, audioRenders = oldO, oldS, oldR })
	audioOutputs = func() ([]audio.Output, error) { return outs, nil }
	audioSetOutput = func(id string) error {
		for i := range outs {
			outs[i].Default = outs[i].ID == id
		}
		return nil
	}
	audioRenders = func() []audio.Render { return []audio.Render{{ID: "bud", Addr: "0200000000A1"}} }
	b := stubBanner(t)
	e := newEnv(t, nil)
	e.phoneAuth(t, "android-1")
	e.rename("android-1", "Pixel")
	if _, ok := e.srv.listenDirect("android-1", "02:00:00:00:00:A1", ""); !ok {
		t.Fatal("not direct")
	}
	if got := b.get(); got != "Pixel is listening to this PC's sound" {
		t.Fatalf("banner %q", got)
	}
	e.desk.mu.Lock()
	notes := slices.Clone(e.desk.notes)
	e.desk.mu.Unlock()
	if !slices.ContainsFunc(notes, func(n platform.Note) bool {
		return n.Security && n.Device == "Pixel" && n.Title == "Is listening to this PC's sound"
	}) {
		t.Fatalf("no security notification: %+v", notes)
	}
	// the phone stops: the banner goes
	e.srv.plink().stopLink("android-1", "listen", "")
	if got := b.get(); got != "" {
		t.Fatalf("banner after stop %q", got)
	}
	// the banner's Stop ends it too
	e.srv.listenDirect("android-1", "02:00:00:00:00:A1", "")
	b.mu.Lock()
	stop := b.onStop
	b.mu.Unlock()
	stop()
	if _, on := e.srv.plink().running("android-1", "listen"); on || b.get() != "" || !outs[0].Default {
		t.Fatalf("Stop on the banner: running %v, banner %q, outputs %+v", on, b.get(), outs)
	}
}
