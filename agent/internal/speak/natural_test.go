// SPDX-License-Identifier: GPL-3.0-or-later

package speak

import (
	"errors"
	"math"
	"slices"
	"sync"
	"testing"
	"time"
)

// fakeSynth makes 10 ms of audio per character of text; while gate is set, each sentence waits for a value from it.
type fakeSynth struct {
	mu     sync.Mutex
	gate   chan struct{}
	made   []string
	sids   []int
	speeds []float32
	closed bool
}

const fakeRate = 1000

func (f *fakeSynth) SampleRate() int { return fakeRate }

func (f *fakeSynth) Generate(text string, sid int, speed float32) ([]float32, error) {
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.made, f.sids, f.speeds = append(f.made, text), append(f.sids, sid), append(f.speeds, speed)
	if text == "fail" {
		return nil, errors.New("no")
	}
	return make([]float32, len(text)*fakeRate/100), nil
}

func (f *fakeSynth) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

// fakeDevice plays in real time: a sentence is heard for as long as it is.
type fakeDevice struct {
	mu     sync.Mutex
	end    time.Time
	played []int // samples of each sentence handed over
	starts []time.Time
	resets int
	closed bool
}

func (d *fakeDevice) Play(pcm []int16) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	start := now
	if d.end.After(now) {
		start = d.end
	}
	d.end = start.Add(time.Duration(len(pcm)) * time.Second / fakeRate)
	d.played, d.starts = append(d.played, len(pcm)), append(d.starts, start)
	return nil
}

func (d *fakeDevice) Busy() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return time.Now().Before(d.end)
}

func (d *fakeDevice) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.end = time.Now()
	d.resets++
}

func (d *fakeDevice) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
}

func (d *fakeDevice) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.played)
}

// newFakeNatural is the natural voice on fakes; devices lists every device it opened.
func newFakeNatural(t *testing.T) (*natural, *fakeSynth, func() []*fakeDevice) {
	oldOpen, oldPoll := openPlayer, pollEvery
	var mu sync.Mutex
	var devs []*fakeDevice
	openPlayer = func(rate int) (player, error) {
		if rate != fakeRate {
			t.Errorf("opened at %d", rate)
		}
		d := &fakeDevice{}
		mu.Lock()
		devs = append(devs, d)
		mu.Unlock()
		return d, nil
	}
	pollEvery = 2 * time.Millisecond
	syn := &fakeSynth{}
	e := NewNatural(syn).(*natural)
	t.Cleanup(func() {
		e.Close()
		openPlayer, pollEvery = oldOpen, oldPoll
	})
	return e, syn, func() []*fakeDevice { mu.Lock(); defer mu.Unlock(); return slices.Clone(devs) }
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 1000 && !ok(); i++ {
		time.Sleep(2 * time.Millisecond)
	}
	if !ok() {
		t.Fatalf("waiting for %s", what)
	}
}

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// Say returns at once; Speaking holds from it, through making the sentence and playing it, until the last of it has
// been heard; then Done closes and the device is let go.
func TestNaturalSpeaking(t *testing.T) {
	e, syn, devs := newFakeNatural(t)
	if e.Speaking() || !closed(e.Done()) {
		t.Fatal("speaking before anything was said")
	}
	gate := make(chan struct{})
	syn.gate = gate
	t0 := time.Now()
	e.Say("Hello there.") // 120 ms of audio
	if d := time.Since(t0); d > 20*time.Millisecond {
		t.Fatalf("Say took %v", d)
	}
	done := e.Done()
	time.Sleep(20 * time.Millisecond)
	if !e.Speaking() || closed(done) {
		t.Fatal("not speaking while the sentence is made")
	}
	gate <- struct{}{}
	waitFor(t, "playback", func() bool { return len(devs()) == 1 && devs()[0].count() == 1 })
	if !e.Speaking() || closed(done) {
		t.Fatal("not speaking while it plays")
	}
	waitFor(t, "the end", func() bool { return closed(done) })
	if e.Speaking() || time.Since(t0) < 120*time.Millisecond {
		t.Fatalf("done after %v", time.Since(t0))
	}
	waitFor(t, "the device let go", func() bool { d := devs()[0]; d.mu.Lock(); defer d.mu.Unlock(); return d.closed })
	syn.mu.Lock()
	syn.gate = nil
	syn.mu.Unlock()
	e.Say("fail") // a sentence that can't be made: nothing heard, done all the same
	waitFor(t, "a failed sentence", func() bool { return closed(e.Done()) })
	if len(devs()) != 1 {
		t.Fatal("opened the device for nothing")
	}
}

// The next sentence is made while one plays, and they're handed over back to back, in order.
func TestNaturalBackToBack(t *testing.T) {
	e, syn, devs := newFakeNatural(t)
	e.Say("A sentence that is about four tenths of a second.") // 500 ms
	e.Say("Then a short one.")
	e.Say("And the last.")
	waitFor(t, "all three", func() bool { return len(devs()) == 1 && devs()[0].count() == 3 })
	d := devs()[0]
	d.mu.Lock()
	first := d.starts[0].Add(time.Duration(d.played[0]) * time.Second / fakeRate)
	second := d.starts[1]
	d.mu.Unlock()
	if !second.Equal(first) { // queued behind the first: it starts the moment the first ends
		t.Fatalf("the second starts %v after the first ends", second.Sub(first))
	}
	if time.Now().After(first) {
		t.Fatal("the second was only handed over after the first had played")
	}
	syn.mu.Lock()
	made := slices.Clone(syn.made)
	syn.mu.Unlock()
	if !slices.Equal(made, []string{"A sentence that is about four tenths of a second.", "Then a short one.", "And the last."}) {
		t.Fatalf("made %q", made)
	}
	waitFor(t, "the end", func() bool { return !e.Speaking() })
}

// Stop cuts the sound at once and drops what's queued; a sentence being made then is thrown away when it's done.
func TestNaturalStop(t *testing.T) {
	e, syn, devs := newFakeNatural(t)
	e.Say("One that plays for a while, half a second or so.")
	waitFor(t, "playback", func() bool { return len(devs()) == 1 && devs()[0].count() == 1 })
	gate := make(chan struct{})
	syn.mu.Lock()
	syn.gate = gate
	syn.mu.Unlock()
	e.Say("Being made when it stops.")
	e.Say("Queued when it stops.")
	time.Sleep(10 * time.Millisecond)
	done := e.Done()
	e.Stop()
	if e.Speaking() || !closed(done) {
		t.Fatal("still speaking after Stop")
	}
	d := devs()[0]
	d.mu.Lock()
	resets := d.resets
	d.mu.Unlock()
	if resets != 1 || d.Busy() {
		t.Fatalf("the sound wasn't cut (%d resets)", resets)
	}
	gate <- struct{}{} // the sentence being made comes out: dropped
	time.Sleep(20 * time.Millisecond)
	syn.mu.Lock()
	made := slices.Clone(syn.made)
	syn.gate = nil
	syn.mu.Unlock()
	if d.count() != 1 || len(made) != 2 {
		t.Fatalf("after Stop: %d played, made %q", d.count(), made)
	}
	// it reads again after
	e.Say("Again.")
	waitFor(t, "again", func() bool {
		n := 0
		for _, d := range devs() {
			n += d.count()
		}
		return n == 2
	})
	waitFor(t, "the end", func() bool { return !e.Speaking() })
}

// Ten voices, F1 the default; the speed follows the rate steps.
func TestNaturalVoicesAndSpeed(t *testing.T) {
	e, syn, _ := newFakeNatural(t)
	vs, _ := e.Voices()
	if len(vs) != 10 || vs[0].ID != "F1" || vs[0].Name != "Female 1" || vs[9].ID != "M5" || vs[9].Name != "Male 5" {
		t.Fatalf("voices %+v", vs)
	}
	if e.SetVoice("X1") != ErrUnknownVoice {
		t.Fatal("an unknown voice")
	}
	for _, c := range []struct {
		id   string
		rate int
		sid  int
	}{{"M1", 5, 5}, {"", -5, 0}, {"F5", 0, 4}} {
		e.SetVoice(c.id)
		e.SetRate(c.rate)
		e.Say("x")
		waitFor(t, "a sentence", func() bool { return !e.Speaking() })
		syn.mu.Lock()
		sid, speed := syn.sids[len(syn.sids)-1], syn.speeds[len(syn.speeds)-1]
		syn.mu.Unlock()
		if sid != c.sid || speed != NaturalSpeed(c.rate) {
			t.Errorf("%q at %d: sid %d, speed %v", c.id, c.rate, sid, speed)
		}
	}
	for r, want := range map[int]float64{-5: 0.75, 0: 1, 5: 1.5, -9: 0.75, 9: 1.5} {
		if got := float64(NaturalSpeed(r)); math.Abs(got-want) > 1e-6 {
			t.Errorf("speed at %d = %v, want %v", r, got, want)
		}
	}
	for r := MinRate; r < MaxRate; r++ {
		if NaturalSpeed(r) >= NaturalSpeed(r+1) {
			t.Errorf("speed at %d isn't below %d", r, r+1)
		}
	}
	e.Close()
	syn.mu.Lock()
	defer syn.mu.Unlock()
	if !syn.closed {
		t.Fatal("Close kept the voice loaded")
	}
}
