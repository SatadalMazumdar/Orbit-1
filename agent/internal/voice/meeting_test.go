// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"orbit/internal/config"
)

// cutRig is a Cutter on the fake detector; audio as in the session tests (an utterance is a run of its number / 100).
type cutRig struct {
	c   *Cutter
	out []Stretch
}

func newCutRig(who string) *cutRig {
	r := &cutRig{}
	r.c = &Cutter{VAD: &fakeVAD{}, Who: who, Out: func(s Stretch) { r.out = append(r.out, s) }}
	return r
}

func (r *cutRig) play(id int, secs float64, playing bool) {
	pkt := make([]float32, Rate/100)
	for i := range pkt {
		pkt[i] = float32(id) / 100
	}
	for i := 0; i < int(secs*100); i++ {
		r.c.Feed(pkt, playing)
	}
}

// ids are the utterances a stretch holds.
func ids(s Stretch) []int {
	var out []int
	for _, v := range s.Samples {
		if id := int(v*100 + 0.5); id != 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// Each source is cut at its pauses: the whole utterance with a little before and the quiet after; a short sound is
// dropped; talk that goes on is cut every 15 s; speech heard while Orbit speaks is dropped.
func TestCutter(t *testing.T) {
	r := newCutRig(Them)
	r.play(0, 1, false)
	r.play(1, 2, false)
	r.play(0, 1, false)
	if len(r.out) != 1 {
		t.Fatalf("%d stretches", len(r.out))
	}
	s := r.out[0]
	if s.Who != Them || len(s.Samples) != s.To-s.From || !slices.Equal(ids(s), []int{1}) {
		t.Fatalf("stretch %s %d..%d (%d samples) %v", s.Who, s.From, s.To, len(s.Samples), ids(s))
	}
	// it starts a little before the detector heard speech, and ends when it went quiet
	if s.From > Rate || s.From < Rate*6/10 || s.To < 3*Rate+Rate*3/10 || s.To > 3*Rate+Rate/2 {
		t.Fatalf("stretch %d..%d", s.From, s.To)
	}
	if r.c.Heard() < 3*Rate || r.c.Heard() > s.To {
		t.Fatalf("heard at %d", r.c.Heard())
	}

	r.out = nil
	r.play(2, 0.4, false) // a cough
	r.play(0, 1, false)
	if len(r.out) != 0 {
		t.Fatal("a short sound was kept")
	}

	r.play(3, 40, false) // a long talk
	r.play(0, 1, false)
	if len(r.out) != 3 {
		t.Fatalf("a 40 s talk in %d stretches", len(r.out))
	}
	for i, s := range r.out {
		if n := s.To - s.From; i < 2 && n != meetMax || !slices.Equal(ids(s), []int{3}) {
			t.Fatalf("stretch %d: %d samples %v", i, n, ids(s))
		}
		if i > 0 && s.From != r.out[i-1].To {
			t.Fatalf("stretch %d doesn't follow on: %d after %d", i, s.From, r.out[i-1].To)
		}
	}

	r.out = nil
	r.play(4, 2, true) // Orbit's own voice
	r.play(0, 1, false)
	r.play(5, 1, false)
	r.play(5, 1, true) // Orbit started speaking during it
	r.play(0, 1, false)
	r.play(6, 1, false)
	r.play(0, 1, false)
	if len(r.out) != 1 || !slices.Equal(ids(r.out[0]), []int{6}) {
		t.Fatalf("kept %d stretches while Orbit spoke", len(r.out))
	}
	if r.c.Pos() != 5440*Rate/100 { // 10 ms packets
		t.Fatalf("position %d", r.c.Pos())
	}
}

// The reader can fall at most a minute behind: the oldest stretches waiting go first.
func TestBacklog(t *testing.T) {
	var b Backlog
	for i := range 6 {
		b.Push(Stretch{From: i, Samples: make([]float32, 15*Rate)})
	}
	if b.Dropped != 2 {
		t.Fatalf("dropped %d", b.Dropped)
	}
	var got []int
	for s, ok := b.Pop(); ok; s, ok = b.Pop() {
		got = append(got, s.From)
	}
	if !slices.Equal(got, []int{2, 3, 4, 5}) || b.n != 0 {
		t.Fatalf("left %v (%d)", got, b.n)
	}
	b.Push(Stretch{Samples: make([]float32, 90*Rate)}) // one long one alone is kept
	if _, ok := b.Pop(); !ok || b.Dropped != 2 {
		t.Fatal("a lone long stretch was dropped")
	}
}

func lines(t *Transcript) []string {
	var out []string
	for _, l := range t.Lines() {
		out = append(out, l.Who+": "+l.Text)
	}
	return out
}

const sec = Rate

// Lines are in the order they were said, whatever order they were read in, each with who said it; only the newest
// 30 minutes stay.
func TestTranscriptOrder(t *testing.T) {
	var tr Transcript
	tr.Add(Them, 2*sec, 5*sec, "Shall we start?")
	tr.Add(Me, 6*sec, 8*sec, "  Yes,   let's. ")
	tr.Add(Me, 0, sec, "Hello everyone.") // read late: the other source had more waiting
	tr.Add(Them, 9*sec, 10*sec, " ")      // nothing
	want := []string{"Me: Hello everyone.", "Them: Shall we start?", "Me: Yes, let's."}
	if got := lines(&tr); !slices.Equal(got, want) {
		t.Fatalf("lines %q", got)
	}
	tr.Add(Them, 30*60*sec, 30*60*sec+2*sec, "Half an hour later.")
	want = []string{"Them: Shall we start?", "Me: Yes, let's.", "Them: Half an hour later."}
	if got := lines(&tr); !slices.Equal(got, want) {
		t.Fatalf("after 30 minutes %q", got)
	}
	tr.Trim(31 * 60 * sec)
	if got := lines(&tr); len(got) != 1 {
		t.Fatalf("trimmed %q", got)
	}
}

// With speakers instead of a headset the microphone hears the other side too: a Me line with Them's words at about
// the same time goes, whichever was read first; real speech over theirs stays.
func TestTranscriptEcho(t *testing.T) {
	var tr Transcript
	tr.Add(Them, 10*sec, 15*sec, "We should ship the new build on Friday after the review.")
	tr.Add(Me, 11*sec, 16*sec, "we should ship the new bill on friday after review") // the echo, misheard a little
	tr.Add(Me, 12*sec, 14*sec, "Sorry, which build?")                                // said over them
	tr.Add(Me, 40*sec, 44*sec, "We should ship the new build on Friday.")            // the same words, but not at that time
	want := []string{"Them: We should ship the new build on Friday after the review.", "Me: Sorry, which build?",
		"Me: We should ship the new build on Friday."}
	if got := lines(&tr); !slices.Equal(got, want) || tr.Echoes != 1 {
		t.Fatalf("lines %q, %d echoes", got, tr.Echoes)
	}
	// the echo read before what it echoes: it goes when that comes (1.5 s slack)
	tr.Add(Me, 61*sec, 64*sec, "can everyone see my screen")
	tr.Add(Me, 70*sec, 73*sec, "I think that's fine")
	tr.Add(Them, 64*sec+sec, 67*sec, "Can everyone see my screen now?")
	got := lines(&tr)
	if slices.Contains(got, "Me: can everyone see my screen") || !slices.Contains(got, "Me: I think that's fine") || tr.Echoes != 2 {
		t.Fatalf("lines %q, %d echoes", got, tr.Echoes)
	}
	if share := echoShare(Words("yes"), Words("no I don't think so")); share >= meetEcho {
		t.Fatalf("different words share %v", share)
	}
}

// What was said to Orbit stays out, whether it's known before or after the line is read.
func TestTranscriptForOrbit(t *testing.T) {
	var tr Transcript
	tr.ForOrbit(20*sec, 22*sec)
	tr.Add(Me, 19*sec, 23*sec, "Orbit, answer that.")
	tr.Add(Me, 5*sec, 8*sec, "Orbit, next track.")
	tr.Add(Them, 6*sec, 8*sec, "Music, nice.") // only the owner's own lines can be commands
	tr.Add(Me, 30*sec, 32*sec, "Back to the plan.")
	tr.ForOrbit(6*sec, 7*sec)
	want := []string{"Them: Music, nice.", "Me: Back to the plan."}
	if got := lines(&tr); !slices.Equal(got, want) {
		t.Fatalf("lines %q", got)
	}
}

// What goes to Claude: the last 3 minutes and up to 7 before them, plain lines; the oldest go first past about 8,000
// characters; a follow-up gets only what's new.
func TestExcerpt(t *testing.T) {
	var tr Transcript
	for m := 0; m < 15; m++ { // a line a minute
		who := Them
		if m%2 == 1 {
			who = Me
		}
		tr.Add(who, m*60*sec, m*60*sec+5*sec, "minute "+strings.Repeat("x", m%3)+string(rune('a'+m)))
	}
	text, last := tr.Excerpt(15*60*sec, 0) // minutes 5 to 14
	got := strings.Split(text, "\n")
	if len(got) != 10 || got[0] != "Me: minute xxf" || got[1] != "Them: minute g" || got[9] != "Them: minute xxo" || last != 15 {
		t.Fatalf("excerpt %q, last %d", got, last)
	}
	if text, last := tr.Excerpt(15*60*sec, 15); text != "" || last != 15 {
		t.Fatalf("nothing new: %q %d", text, last)
	}
	tr.Add(Me, 15*60*sec, 15*60*sec+3*sec, "new line")
	if text, last := tr.Excerpt(16*60*sec, 15); text != "Me: new line" || last != 16 {
		t.Fatalf("follow-up %q %d", text, last)
	}
	// long lines: the newest that fit, still in order
	var big Transcript
	long := strings.Repeat("word ", 300) // 1,500 characters
	for i := range 8 {
		big.Add(Them, i*10*sec, i*10*sec+9*sec, long+string(rune('a'+i)))
	}
	text, _ = big.Excerpt(80*sec, 0)
	got = strings.Split(text, "\n")
	if len(text) > MeetChars || len(got) != 5 || !strings.HasSuffix(got[0], "d") || !strings.HasSuffix(got[4], "h") {
		t.Fatalf("capped excerpt: %d characters, %d lines", len(text), len(got))
	}
}

// A meeting stops by itself after 10 minutes without speech, and after 3 hours.
func TestMeetOver(t *testing.T) {
	for _, c := range []struct {
		now, heard int
		want       string
	}{{60 * sec, 0, ""}, {10 * 60 * sec, 0, MeetQuietStop}, {20 * 60 * sec, 11 * 60 * sec, ""},
		{3 * 60 * 60 * sec, 3*60*60*sec - sec, MeetLongStop}} {
		if got := MeetOver(c.now, c.heard); got != c.want {
			t.Errorf("MeetOver(%d, %d) = %q, want %q", c.now, c.heard, got, c.want)
		}
	}
}

// The listener tells what was said to Orbit: a command at the start of a stretch, one in the middle of speech, a
// question for Claude; never other speech. On the same microphone the meeting leaves exactly those out.
func TestSessionForOrbit(t *testing.T) {
	r := newAskRig(map[int]*utter{1: {finals: []string{"Orbit, next track."}, secs: 1.4},
		2: {finals: []string{"so I think we should ship it on Friday"}, secs: 3},
		3: {finals: []string{"Orbit, ask Claude what's the capital of France"}, secs: 3},
		4: {finals: []string{"and then the team, Orbit, pause, can look at it on Monday morning"}, secs: 7, timed: true}})
	var spans [][2]int
	r.s.ForOrbit = func(from, to int) { spans = append(spans, [2]int{from, to}) }
	cut := newCutRig(Me)
	feed := func(id int, secs float64) { // the session and the meeting's cutter get the same audio
		pkt := make([]float32, Rate/100)
		for i := 0; i < int(secs*100); i++ {
			v := float32(id) / 100
			if u := r.e.us[id]; u != nil && u.timed {
				v += float32(r.at[id]) * 1e-6
				r.at[id]++
			}
			for j := range pkt {
				pkt[j] = v
			}
			r.s.Feed(pkt)
			cut.c.Feed(pkt, false)
		}
	}
	r.at = map[int]int{}
	for _, u := range []struct {
		id   int
		secs float64
	}{{0, 1}, {1, 1.4}, {0, 1}, {2, 3}, {0, 1}, {3, 3}, {0, 2}, {4, 7}, {0, 1.5}} {
		feed(u.id, u.secs)
	}
	if len(spans) != 3 {
		t.Fatalf("said to Orbit: %v", spans)
	}
	var tr Transcript
	for _, s := range cut.out {
		tr.Add(Me, s.From, s.To, map[int]string{1: "Orbit, next track.", 2: "so I think we should ship it on Friday",
			3: "Orbit, ask Claude what's the capital of France", 4: "and then the team, Orbit, pause, can look at it"}[ids(s)[0]])
	}
	for _, sp := range spans {
		tr.ForOrbit(sp[0], sp[1])
	}
	if got := lines(&tr); !slices.Equal(got, []string{"Me: so I think we should ship it on Friday"}) {
		t.Fatalf("transcript %q (spans %v)", got, spans)
	}
	// a span is the speech only ("Orbit, next track" from 1 s to 2.4 s: from where the detector heard it), so the
	// stretch before a command, a pause apart, never overlaps it
	if sp := spans[0]; sp != [2]int{Rate * 11 / 10, Rate * 24 / 10} {
		t.Fatalf("command span %v", sp)
	}
}

// Each model of the catalogue but the light one is an install of its own, like the natural voice: the runtime only
// when it's missing, the listening models and the other models untouched; removing one keeps the runtime while
// anything else needs it. The light one goes only with the whole of voice.
func TestInstallModels(t *testing.T) {
	rt, _ := base64.StdEncoding.DecodeString(rtArchive)
	hv, _ := base64.StdEncoding.DecodeString(heavyArchive)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(map[string][]byte{"/rt": rt, "/heavy": hv}[r.URL.Path])
	}))
	defer srv.Close()
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	oldRT, oldModels := runtimePkg, Models
	defer func() { runtimePkg, Models = oldRT, oldModels }()
	runtimePkg.url, runtimePkg.sha256 = srv.URL+"/rt", sum(rt)
	Models = slices.Clone(Models)
	i := slices.IndexFunc(Models, func(m Model) bool { return m.ID == config.SpeechHeavy })
	Models[i].pkg.url, Models[i].pkg.sha256 = srv.URL+"/heavy", "bad"
	heavy := Models[i]

	dir := t.TempDir()
	if heavy.DownloadSize(dir) != runtimePkg.size+heavy.pkg.size {
		t.Fatalf("download without the runtime: %d", heavy.DownloadSize(dir))
	}
	if err := InstallModel(context.Background(), dir, "heavy", srv.Client(), nil); err == nil || !strings.Contains(err.Error(), "SHA-256") || heavy.Installed(dir) {
		t.Fatalf("bad hash: %v", err)
	}
	Models[i].pkg.sha256 = sum(hv)
	turbo, _ := ModelByID("whisper-turbo")
	os.MkdirAll(turbo.Folder(dir), 0o755) // another model, already there: never touched
	os.WriteFile(filepath.Join(turbo.Folder(dir), okMark), nil, 0o644)
	var last, total int64
	if err := InstallModel(context.Background(), dir, "heavy", srv.Client(), func(d, tot int64) { last, total = d, tot }); err != nil {
		t.Fatal(err)
	}
	if !heavy.Installed(dir) || Installed(dir) || last != total || heavy.DownloadSize(dir) != heavy.pkg.size || !turbo.Installed(dir) {
		t.Fatal("not installed", last, total)
	}
	for _, f := range heavy.Files {
		if b, _ := os.ReadFile(filepath.Join(heavy.Folder(dir), f)); string(b) != f[:3] {
			t.Errorf("%s = %q", f, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(heavy.Folder(dir), "README.md")); !strings.Contains(string(b), "cc-by-4.0") {
		t.Error("the licence isn't kept with the model")
	}
	if _, err := os.Stat(filepath.Join(heavy.Folder(dir), "test.wav")); err == nil {
		t.Error("kept a file the model doesn't need")
	}
	// another model shares the runtime: removing this one keeps it and the other
	if err := RemoveModel(dir, "heavy"); err != nil || heavy.Installed(dir) || !turbo.Installed(dir) {
		t.Fatal("remove", err)
	}
	// … and so does the natural voice
	p := PathsIn(dir)
	os.MkdirAll(filepath.Join(p.Natural), 0o755)
	os.WriteFile(filepath.Join(p.Natural, okMark), nil, 0o644)
	if err := RemoveModel(dir, "whisper-turbo"); err != nil || turbo.Installed(dir) || !NaturalInstalled(dir) {
		t.Fatal("remove", err)
	}
	if err := RemoveNatural(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.Runtime); err == nil {
		t.Error("the runtime stayed with nothing needing it")
	}
	for _, id := range []string{"light", "huge"} {
		if InstallModel(context.Background(), dir, id, srv.Client(), nil) == nil || RemoveModel(dir, id) == nil {
			t.Errorf("%s installed or removed on its own", id)
		}
	}
	if k := heavy.pkg.keep; k("x/encoder.int8.onnx") != "encoder.int8.onnx" || k("x/test_wavs/0.wav") != "" || k("a/b/joiner.int8.onnx") != "" {
		t.Error("the heavy model keeps the wrong files")
	}
}

// The catalogue: the ids config takes, a folder of its own each, what each keeps is what the engine loads, and the
// cap on one unpacked file is the package's own (large-v3's decoder is 1,008 MB).
func TestModels(t *testing.T) {
	ids := []string{}
	folders := map[string]bool{}
	for _, m := range Models {
		ids = append(ids, m.ID)
		if folders[m.pkg.name] || m.pkg.name == runtimePkg.name || m.pkg.name == vadPkg.name || m.pkg.name == naturalPkg.name {
			t.Errorf("%s: folder %s isn't its own", m.ID, m.pkg.name)
		}
		folders[m.pkg.name] = true
		if m.Name == "" || m.Line == "" || m.Licence == "" || m.Memory <= 0 || m.pkg.size <= 0 || m.threads < 1 {
			t.Errorf("%s: %+v", m.ID, m)
		}
		if m.Light() != (m.ID == config.SpeechLight) || !m.Light() && (m.Wait <= 0 || len(m.pkg.sha256) != 64) {
			t.Errorf("%s: light %v, wait %v", m.ID, m.Light(), m.Wait)
		}
		for _, f := range m.Files {
			if m.pkg.keep("sherpa-onnx-"+m.ID+"/"+f) != f || m.pkg.keep("sherpa-onnx-"+m.ID+"/test_wavs/"+f) != "" {
				t.Errorf("%s: %s isn't kept", m.ID, f)
			}
		}
		if want := map[string]int{KindNemoCTC: 2, KindNemoTransducer: 4, KindWhisper: 3}[m.Kind]; len(m.Files) != want {
			t.Errorf("%s: %d files for %s", m.ID, len(m.Files), m.Kind)
		}
	}
	if !slices.Equal(ids, config.SpeechModels) {
		t.Fatalf("catalogue %v, config %v", ids, config.SpeechModels)
	}
	large, _ := ModelByID("whisper-large")
	if large.pkg.largest < 1_008_000_000 || large.threads != whisperThreads {
		t.Errorf("large-v3: %+v", large.pkg)
	}
	dir := t.TempDir()
	if err := extract(strings.NewReader("abcd"), filepath.Join(dir, "a"), 3); err == nil {
		t.Error("a file over its package's cap was unpacked")
	}
	if err := extract(strings.NewReader("abcd"), filepath.Join(dir, "b"), 0); err != nil {
		t.Error(err)
	}
}

// heavyArchive is a heavy model: its files in one folder ("enc", "dec", … each), its README with the licence, and
// files it doesn't need (a test recording, a folder of them).
const heavyArchive = "QlpoOTFBWSZTWaqqOhMAAYL/hcuQAEBAA//QJgOXAf4/n+AAAIAQABgwAThtgaKj0m9SekZNMmmgBoGRtCNNMEaVH6KGIaPUwRkaaZBiaGg0wRSRGRNo0jRhGjRoGCBg0n4hwd8qvmaWAMRDaQ6Lu20bCda+MqkVcpmvRF7JE6zGEQxZiItwyQtoUiFzGhJVmBDJESQmQ3oSQ8Zwwc+fXXS6fN5VZZcIgDAtOm2inpnkIps1bduzYbpsoIa4Qz3TRqkGiAnlEpBZ40BYh2PkpTAOBoAoniNTRPBbeZwBCMsiQi3dWxiBhjYZBAZAGQHkhp/L6Q+sauXZdolYFKYtQTOSWx7ty5Ma7OhahjFRWYaWRJvN8sL5Q7RCkQ5oXG6hxQu8CJ3ohQhyhDHaYUxOGKrEKknmIsKGvpWq/4u5IpwoSFVVHQmA"
