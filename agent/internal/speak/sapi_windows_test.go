// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package speak

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These need Windows' voices, so they're skipped unless ORBIT_SPEAK_TEST is set: "1" speaks into WAV files only
// (nothing is heard); "sound" also says two short things on the default playback device. ORBIT_SPEAK_WAV_OUT, if
// set, gets a 16 kHz mono WAV of a sentence (for the speech model's TestEngineWAV).

var (
	clsidSpStream      = mustGUID("{715D9C59-4442-11D2-9605-00C04F8EE628}")
	iidISpStream       = mustGUID("{12E3CCA9-7518-44C5-A5E7-BA5A79CB929E}")
	spdfidWaveFormatEx = mustGUID("{C31ADBAE-527F-4FF5-A230-F62BB61FF70C}")
)

const (
	slotBindToFile   = 17 // ISpStream: IStream 3–13, ISpStreamFormat 14, then SetBaseStream, GetBaseStream, BindToFile, Close
	slotStreamClose  = 18
	spfmCreateAlways = 3
	spfIsXML         = 1 << 3
	sprsIsSpeaking   = 1 << 1
)

type waveFormatEx struct {
	formatTag      uint16
	channels       uint16
	samplesPerSec  uint32
	avgBytesPerSec uint32
	blockAlign     uint16
	bitsPerSample  uint16
	cbSize         uint16
}

func gate(t *testing.T, sound bool) *sapi {
	t.Helper()
	switch os.Getenv("ORBIT_SPEAK_TEST") {
	case "sound":
	case "1":
		if sound {
			t.Skip("ORBIT_SPEAK_TEST=sound plays on the speakers")
		}
	default:
		t.Skip("ORBIT_SPEAK_TEST not set")
	}
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e.(*sapi)
}

// toWAV sends what e says to a 16 kHz mono 16-bit WAV file instead of the speakers, until done is called.
func (e *sapi) toWAV(t *testing.T, path string) (done func()) {
	t.Helper()
	var stream unsafe.Pointer
	err := e.do(func(voice unsafe.Pointer) error {
		s, err := coCreate(&clsidSpStream, &iidISpStream)
		if err != nil {
			return err
		}
		w, _ := windows.UTF16PtrFromString(path)
		wfx := waveFormatEx{formatTag: 1, channels: 1, samplesPerSec: 16000, avgBytesPerSec: 32000, blockAlign: 2, bitsPerSample: 16}
		if err := hrErr("BindToFile", comCall(s, slotBindToFile, uintptr(unsafe.Pointer(w)), spfmCreateAlways,
			uintptr(unsafe.Pointer(&spdfidWaveFormatEx)), uintptr(unsafe.Pointer(&wfx)), 0)); err != nil {
			release(s)
			return err
		}
		err = hrErr("SetOutput", comCall(voice, slotSetOutput, uintptr(s), 1))
		release(s) // the voice holds it now: closing the engine lets go of the file too
		stream = s
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		e.do(func(voice unsafe.Pointer) error {
			comCall(stream, slotStreamClose)    // writes the WAV header
			comCall(voice, slotSetOutput, 0, 1) // back to the default device (and the stream's last reference goes)
			return nil
		})
	}
}

// running is SPVOICESTATUS.dwRunningState: SAPI's own word on whether it speaks.
func (e *sapi) running() uint32 {
	var st [16]uint32 // SPVOICESTATUS is 52 bytes
	e.do(func(voice unsafe.Pointer) error {
		var bm *uint16
		comCall(voice, slotGetStatus, uintptr(unsafe.Pointer(&st[0])), uintptr(unsafe.Pointer(&bm)))
		coTaskString(bm)
		return nil
	})
	return st[3]
}

func waitDone(t *testing.T, e Engine, d time.Duration) time.Duration {
	t.Helper()
	t0 := time.Now()
	select {
	case <-e.Done():
	case <-time.After(d):
		t.Fatalf("not done after %v", d)
	}
	return time.Since(t0)
}

// say speaks text into a WAV file and returns its samples.
func say(t *testing.T, e *sapi, name, text string) []int16 {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".wav")
	done := e.toWAV(t, path)
	t0 := time.Now()
	e.Say(text)
	if d := time.Since(t0); d > 20*time.Millisecond {
		t.Errorf("Say took %v", d)
	}
	waitDone(t, e, 30*time.Second)
	done()
	return wavSamples(t, path)
}

// wavSamples reads a WAV file's data chunk (16-bit PCM).
func wavSamples(t *testing.T, path string) []int16 {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		t.Fatalf("%s isn't a WAV file (%d bytes)", path, len(b))
	}
	for i := 12; i+8 <= len(b); {
		id, n := string(b[i:i+4]), int(binary.LittleEndian.Uint32(b[i+4:]))
		i += 8
		if id == "data" {
			d := b[i:min(i+n, len(b))]
			out := make([]int16, len(d)/2)
			for j := range out {
				out[j] = int16(binary.LittleEndian.Uint16(d[2*j:]))
			}
			return out
		}
		i += n + n%2
	}
	t.Fatalf("%s has no data", path)
	return nil
}

// quietest is the longest stretch of near silence, in seconds.
func quietest(s []int16) float64 {
	best, run := 0, 0
	for _, v := range s {
		if v > -300 && v < 300 {
			run++
			best = max(best, run)
		} else {
			run = 0
		}
	}
	return float64(best) / 16000
}

func peak(s []int16) int {
	p := 0
	for _, v := range s {
		p = max(p, int(v), -int(v))
	}
	return p
}

func writeWAV(t *testing.T, path string, s []int16) {
	t.Helper()
	b := make([]byte, 44+2*len(s))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*len(s)))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], 16000)
	binary.LittleEndian.PutUint32(b[28:], 32000)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*len(s)))
	for i, v := range s {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(v))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestVoices(t *testing.T) {
	e := gate(t, false)
	list, err := ListVoices()
	if err != nil || len(list) == 0 {
		t.Fatalf("ListVoices: %v %v", list, err)
	}
	mine, err := e.Voices()
	if err != nil || len(mine) != len(list) {
		t.Fatalf("Voices: %v %v", mine, err)
	}
	for _, v := range list {
		t.Logf("%+v", v)
		if v.ID == "" || v.Name == "" {
			t.Errorf("voice %+v", v)
		}
		if err := e.SetVoice(v.ID); err != nil {
			t.Errorf("SetVoice(%s): %v", v.Name, err)
		}
	}
	if err := e.SetVoice(""); err != nil {
		t.Errorf("SetVoice(default): %v", err)
	}
	if err := e.SetVoice(`HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Speech\Voices\Tokens\Nobody`); !errors.Is(err, ErrUnknownVoice) {
		t.Errorf("an unknown voice: %v", err)
	}
}

// A sentence comes out as speech of a plausible length; a faster rate is shorter.
func TestSayWAV(t *testing.T) {
	e := gate(t, false)
	const text = "The weather in Paris is sunny today, about twenty one degrees."
	s := say(t, e, "plain", text)
	secs := float64(len(s)) / 16000
	t.Logf("%.2f s, peak %d, longest quiet %.2f s", secs, peak(s), quietest(s))
	if secs < 2 || secs > 8 || peak(s) < 3000 {
		t.Fatalf("%.2f s of audio, peak %d", secs, peak(s))
	}
	if out := os.Getenv("ORBIT_SPEAK_WAV_OUT"); out != "" {
		pad := make([]int16, 16000) // a second of quiet before and after, like a microphone
		writeWAV(t, out, append(append(pad, s...), pad...))
	}
	e.SetRate(MaxRate)
	fast := say(t, e, "fast", text)
	e.SetRate(0)
	t.Logf("rate %d: %.2f s", MaxRate, float64(len(fast))/16000)
	if float64(len(fast)) > 0.8*float64(len(s)) {
		t.Fatalf("rate %d: %d samples, normal %d", MaxRate, len(fast), len(s))
	}
}

// Markup in an answer is read as text: a SAPI <silence> tag doesn't make a silence (it does when parsed as XML),
// and <voice>, <rate> and <audio> tags neither fail nor stop the speech.
func TestSayNotXML(t *testing.T) {
	e := gate(t, false)
	const tagged = `Hi <silence msec="4000"/> there.`
	s := say(t, e, "tagged", tagged)
	t.Logf("as text: %.2f s, longest quiet %.2f s", float64(len(s))/16000, quietest(s))
	if quietest(s) > 1.5 || peak(s) < 3000 {
		t.Fatalf("the tag acted: longest quiet %.2f s", quietest(s))
	}
	// the control: the same text spoken as XML does go quiet for 4 s
	path := filepath.Join(t.TempDir(), "xml.wav")
	done := e.toWAV(t, path)
	e.do(func(voice unsafe.Pointer) error {
		w, _ := windows.UTF16PtrFromString(tagged)
		return hrErr("Speak", comCall(voice, slotSpeak, uintptr(unsafe.Pointer(w)), spfIsXML, 0)) // synchronous
	})
	done()
	x := wavSamples(t, path)
	t.Logf("as XML: %.2f s, longest quiet %.2f s", float64(len(x))/16000, quietest(x))
	if quietest(x) < 3.5 {
		t.Fatalf("the control didn't go quiet: %.2f s", quietest(x))
	}
	plain := say(t, e, "untagged", "Hello there, done.")
	s = say(t, e, "voices", `Hello <voice required="Gender=Female;Age!=Child"><rate absspeed="10">there</rate></voice>, <audio src="C:\Windows\Media\tada.wav">done</audio>.`)
	t.Logf("other tags: %.2f s (without them %.2f s)", float64(len(s))/16000, float64(len(plain))/16000)
	if len(s) < 2*len(plain) || peak(s) < 3000 {
		t.Fatalf("the tags weren't read out: %d samples, without them %d", len(s), len(plain))
	}
}

// On the default device: Say returns at once, Done comes when it's said, and Stop cuts a long sentence at once
// (SAPI's own running state, not sound). About two seconds are heard.
func TestSayDevice(t *testing.T) {
	e := gate(t, true)
	t0 := time.Now()
	e.Say("Testing.")
	if d := time.Since(t0); d > 20*time.Millisecond {
		t.Errorf("Say took %v", d)
	}
	if !e.Speaking() {
		t.Fatal("not speaking after Say")
	}
	t.Logf("said in %v", waitDone(t, e, 10*time.Second))
	if e.Speaking() || e.running()&sprsIsSpeaking != 0 {
		t.Fatal("still speaking after Done")
	}
	e.Say("This is a long sentence that keeps going for quite a while, so that there is something to cut short in the middle of it.")
	e.Say("And this one is queued behind it and is never heard.")
	for i := 0; e.running()&sprsIsSpeaking == 0; i++ {
		if i > 200 {
			t.Fatal("never started speaking")
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(700 * time.Millisecond)
	if e.running()&sprsIsSpeaking == 0 {
		t.Fatal("stopped by itself")
	}
	t0 = time.Now()
	e.Stop()
	for e.running()&sprsIsSpeaking != 0 {
		if time.Since(t0) > time.Second {
			t.Fatal("still speaking 1 s after Stop")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cut := time.Since(t0)
	done := waitDone(t, e, time.Second)
	t.Logf("cut in %v (SAPI's running state), Done after %v", cut, time.Since(t0))
	if cut > 200*time.Millisecond || done > 200*time.Millisecond {
		t.Fatalf("Stop took %v, Done %v", cut, done)
	}
	if e.Speaking() {
		t.Fatal("speaking after Stop")
	}
}

// Close with things queued doesn't hang, and an engine used after Close does nothing.
func TestClose(t *testing.T) {
	e := gate(t, false)
	e.toWAV(t, filepath.Join(t.TempDir(), "close.wav")) // nothing is heard
	e.Say("One sentence.")
	e.Say("Another.")
	e.Close()
	select {
	case <-e.Done():
	default:
		t.Fatal("not done after Close")
	}
	e.Say("Nothing.")
	if e.Speaking() {
		t.Fatal("speaking after Close")
	}
	if _, err := e.Voices(); err == nil {
		t.Fatal("Voices after Close")
	}
}
