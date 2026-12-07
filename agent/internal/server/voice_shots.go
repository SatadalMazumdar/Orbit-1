// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"orbit/internal/platform"
)

// Screenshots of a recorded meeting's window (PROTOCOL 49.9). The window is the call app's (the one whose call
// started the meeting, or any call app's for one started by hand): its windows the Alt+Tab list has, for a browser
// only those whose title looks like a call. One left is the meeting's; with more, the island asks once which (None:
// no screenshots); with none, Orbit looks again each time. Every recShotEvery it is drawn on its own
// (platform.CaptureWindow: never other windows or the screen, never while it's minimised) and kept as a JPEG in
// shots/ when it differs noticeably from the last one kept, at most recShotsMax per meeting.

const (
	recShotsMax = 240
	recShotWide = 1920 // a wider window's picture is halved until it fits
	recShotJPEG = 80
	// recShotDiff is how different (the mean difference of the 64×36 grey thumbnails, 0..1) a picture must be from
	// the last one kept: a moving pointer or a blinking caret stays below it, a new slide or page goes above (tested
	// in TestRecShotDiff).
	recShotDiff = 0.02
)

// The screenshots' parts that tests replace.
var (
	recShotEvery  = 10 * time.Second
	recWindows    = platform.ListWindows
	recWindowProc = platform.WindowProcess
	recCapture    = platform.CaptureWindow
)

// callBrowsers are the call apps that are browsers: only a window titled like a call counts.
var callBrowsers = []string{"Chrome", "Edge", "Firefox", "Brave", "Arc", "Opera", "Vivaldi"}

// callTitle is a browser window's title that looks like a call (Google Meet, Teams or Zoom on the web, Webex, Jitsi…).
var callTitle = regexp.MustCompile(`(?i)\b(meet|meeting|teams|zoom|webex|jitsi|whereby|huddle|call|discord|slack)\b`)

// callWindow is a call app's own window's title that looks like the call rather than the app ("Zoom Meeting", not
// "Zoom Workplace").
var callWindow = regexp.MustCompile(`(?i)\b(meeting|meet|call|huddle)\b`)

// Whether the meeting's window is known.
const (
	winLook   = iota // look for it (again)
	winAsking        // the island asks which
	winKnown
	winNone // the owner said none, or answered nothing: no screenshots
)

// shotState is the screenshots of one recording (meetRec.shots; meetRec.mu).
type shotState struct {
	win   int
	id    uint64 // the window (winKnown)
	kept  []recShot
	thumb []float32 // the last kept one's thumbnail
}

// recShot is a screenshot kept: its file in the meeting's folder ("shots/0001.jpg") and when (the meeting's clock).
type recShot struct {
	name string
	at   int
}

// files are the screenshots kept.
func (s *shotState) files() []recShot { return slices.Clone(s.kept) }

// startShots starts taking screenshots of r's window (m.mu not held).
func (m *meetRec) startShots(v *voiceState, r *meetRun) {
	ctx, cancel := context.WithCancel(r.ctx)
	m.mu.Lock()
	m.stopShot = cancel
	m.mu.Unlock()
	every := recShotEvery
	m.shotDone.Add(1)
	go func() {
		defer m.shotDone.Done()
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			m.shot(ctx, v, r)
		}
	}()
}

// stopShots ends the screenshots and waits for one being taken.
func (m *meetRec) stopShots() {
	m.mu.Lock()
	stop := m.stopShot
	m.stopShot = nil
	m.mu.Unlock()
	if stop != nil {
		stop()
	}
	m.shotDone.Wait()
}

// shot finds the meeting's window if it isn't known yet, then takes a screenshot of it, kept when it's new enough.
func (m *meetRec) shot(ctx context.Context, v *voiceState, r *meetRun) {
	m.mu.Lock()
	win, id, n, dir := m.shots.win, m.shots.id, len(m.shots.kept), m.dir
	m.mu.Unlock()
	if ctx.Err() != nil || n >= recShotsMax || win == winAsking || win == winNone || !m.recording() {
		return
	}
	if win == winLook {
		found, cands := meetWindow(r.call)
		switch {
		case found != 0:
			m.mu.Lock()
			m.shots.win, m.shots.id = winKnown, found
			m.mu.Unlock()
			id = found
		case len(cands) > 1:
			m.mu.Lock()
			m.shots.win = winAsking
			m.mu.Unlock()
			v.recAskWindow(r, cands)
			return
		default:
			return // none yet: look again next time
		}
	}
	img, err := recCapture(id)
	switch {
	case err == platform.ErrWindowMinimized:
		return
	case err != nil: // gone (the call's window closed and another may open): look for it again
		m.mu.Lock()
		if m.shots.id == id {
			m.shots.win, m.shots.id = winLook, 0
		}
		m.mu.Unlock()
		return
	}
	at := r.pos()
	thumb := shotThumb(img)
	m.mu.Lock()
	last := m.shots.thumb
	m.mu.Unlock()
	if last != nil && shotDiff(last, thumb) < recShotDiff {
		return
	}
	name := filepath.ToSlash(filepath.Join(recShotsDir, fmt.Sprintf("%04d.jpg", n+1)))
	if err := saveShot(filepath.Join(dir, filepath.FromSlash(name)), img); err != nil {
		logf("voice: couldn't save a screenshot of the meeting: %v", err)
		return
	}
	m.mu.Lock()
	if m.state == recOn {
		m.shots.kept, m.shots.thumb = append(m.shots.kept, recShot{name, at}), thumb
	}
	m.mu.Unlock()
}

// meetWindow is the meeting's window for a call in app call ("" : any call app's): found when one is left, else the
// candidates (front to back).
func meetWindow(call string) (found uint64, cands []platform.WindowInfo) {
	list, err := recWindows()
	if err != nil {
		return 0, nil
	}
	var titled []platform.WindowInfo
	for _, w := range list {
		_, exe := recWindowProc(w.ID)
		app := callApp(exe)
		if app == "" || call != "" && app != call {
			continue
		}
		if slices.Contains(callBrowsers, app) && !callTitle.MatchString(w.Title) {
			continue
		}
		cands = append(cands, w)
		if callWindow.MatchString(w.Title) {
			titled = append(titled, w)
		}
	}
	if len(titled) > 0 && len(titled) < len(cands) { // an app's call window over its main one ("Zoom Meeting")
		cands = titled
	}
	if len(cands) == 1 {
		return cands[0].ID, nil
	}
	return 0, cands
}

// recAskWindow asks once on the island which window is the meeting (two of the candidates, or None).
func (v *voiceState) recAskWindow(r *meetRun, cands []platform.WindowInfo) {
	c := platform.IslandCard{ID: recWinCardID, Kind: "info", Icon: "video", Title: "Which window is the meeting?",
		Text: "For the meeting's screenshots", Sticky: true}
	ids := map[string]uint64{}
	for i, w := range cands[:min(2, len(cands))] {
		b := fmt.Sprintf("w%d", i)
		ids[b] = w.ID
		c.Buttons = append(c.Buttons, platform.IslandButton{ID: b, Label: voiceClipN(w.Title, 24)})
	}
	c.Buttons = append(c.Buttons, platform.IslandButton{ID: "none", Label: "None"})
	v.s.ShowCard(c, func(b string) {
		m := r.rec
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.shots.win != winAsking {
			return
		}
		if id, ok := ids[b]; ok {
			m.shots.win, m.shots.id = winKnown, id
		} else {
			m.shots.win = winNone // None, or the card closed: no screenshots
		}
	})
}

// shotThumb is a 64×36 grey thumbnail (0..1) of img, each cell the mean of its pixels.
func shotThumb(img *image.RGBA) []float32 {
	const tw, th = 64, 36
	out := make([]float32, tw*th)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return out
	}
	var n [tw * th]int
	for y := 0; y < h; y += max(1, h/(th*4)) { // a sample of rows and columns is enough
		row := img.Pix[y*img.Stride:]
		cy := y * th / h
		for x := 0; x < w; x += max(1, w/(tw*4)) {
			p := row[x*4:]
			i := cy*tw + x*tw/w
			out[i] += (0.299*float32(p[0]) + 0.587*float32(p[1]) + 0.114*float32(p[2])) / 255
			n[i]++
		}
	}
	for i := range out {
		if n[i] > 0 {
			out[i] /= float32(n[i])
		}
	}
	return out
}

// shotDiff is the mean difference of two thumbnails (0..1).
func shotDiff(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 1
	}
	var d float64
	for i := range a {
		d += float64(max(a[i]-b[i], b[i]-a[i]))
	}
	return d / float64(len(a))
}

// saveShot writes img as a JPEG (halved until it is at most recShotWide wide).
func saveShot(path string, img *image.RGBA) error {
	for img.Bounds().Dx() > recShotWide {
		img = halve(img)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: recShotJPEG}); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

// halve scales img to half its size, each pixel the mean of four.
func halve(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx()/2, b.Dy()/2
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		r0, r1 := img.Pix[(2*y)*img.Stride:], img.Pix[(2*y+1)*img.Stride:]
		o := out.Pix[y*out.Stride:]
		for x := 0; x < w; x++ {
			for c := 0; c < 4; c++ {
				o[x*4+c] = uint8((int(r0[8*x+c]) + int(r0[8*x+4+c]) + int(r1[8*x+c]) + int(r1[8*x+4+c]) + 2) / 4)
			}
		}
	}
	return out
}
