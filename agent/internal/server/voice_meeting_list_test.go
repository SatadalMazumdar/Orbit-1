// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"orbit/internal/config"
	"orbit/internal/vault"
	"orbit/internal/voice"
)

// listMeeting makes a recording's folder name in base: its marker (start, call), and when asked its transcript (its
// last line at last), its sound (secs long), its screenshots and its notes beside it (props).
type listMeeting struct {
	name, call string
	start      time.Time
	last       string // transcript.md's last line's time ("" none)
	secs       float64
	shots      []string
	props      map[string]any // the row beside the folder (nil none)
}

func (lm listMeeting) make(t *testing.T, base string) string {
	t.Helper()
	dir := filepath.Join(base, lm.name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := markWrite(dir, catchMark{Start: lm.start.Format(time.RFC3339), Call: lm.call}, lm.start); err != nil {
		t.Fatal(err)
	}
	if lm.last != "" {
		tr := "---\nmeeting: x\n---\n\n# Transcript\n\n**[00:01] Me:** hello\n\n**[" + lm.last + "] Them:** bye\n"
		os.WriteFile(filepath.Join(dir, recTranscript), []byte(tr), 0o600)
	}
	if lm.secs > 0 {
		for _, name := range []string{recMeFile, recThemFile} {
			w, err := newWavTrack(dir, name)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.close(int(lm.secs * voice.Rate)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, s := range lm.shots {
		os.MkdirAll(filepath.Join(dir, recShotsDir), 0o700)
		os.WriteFile(filepath.Join(dir, recShotsDir, s), []byte("jpg"), 0o600)
	}
	if lm.props != nil {
		os.WriteFile(dir+".md", []byte(vault.SetProps("\n# "+lm.name+"\n\nNotes.\n", lm.props)), 0o600)
	}
	return dir
}

// meetList is GET /api/voice/meeting/list's answer.
type meetList struct {
	Meetings []meetingView `json:"meetings"`
	Total    int           `json:"total"`
	More     bool          `json:"more"`
	Model    struct{ ID, Name string }
}

func (re *recEnv) list(t *testing.T, q string) meetList {
	t.Helper()
	code, body := re.call("GET", "/api/voice/meeting/list"+q, "")
	if code != 200 {
		t.Fatalf("list%s: %d %s", q, code, body)
	}
	var out meetList
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The Meetings page's list: every meeting in the vault's Meetings, newest first: one with notes, transcript, pictures
// and sound (the day its sound goes); one without notes; one with a Read again stopped part way (kept); one half
// written (only its marker, as a crash leaves it); a row of Meetings with no recording (imported). Folders that aren't
// Orbit's, hidden ones and the database file aren't meetings. Paged, and one by id with its pictures' names.
func TestMeetingList(t *testing.T) {
	re := newRecEnv(t)
	re.cfg.Update(func(c *config.Config) error { c.Voice.Meeting.KeepDays = 30; return nil })
	base := filepath.Join(re.srv.vaultDir(), recMeetings)
	os.MkdirAll(base, 0o700)
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, time.Local) }

	full := listMeeting{name: "2026-12-01 — Pricing review", call: "Teams", start: at(1, 10), last: "41:05", secs: 2465,
		shots: []string{"0002.jpg", "0001.jpg", ".0003.jpg.part"},
		props: map[string]any{"date": "2026-12-01T10:00", "with": []any{"Sam", "Priya"}, "summary": "Prices stay; the plan ships in March."}}.make(t, base)
	listMeeting{name: "2026-12-05 14-00 Zoom call", call: "Zoom", start: at(5, 14), last: "1:02:03"}.make(t, base)
	kept := listMeeting{name: "2026-12-07 09-30 Meeting", start: at(7, 9), last: "05:00", secs: 300}.make(t, base)
	head, _ := json.Marshal(catchKeepHead{Model: "whisper-large", Lang: catchKeepLang, Sizes: catchSoundSizes(kept), Places: make([]voice.Place, 5)})
	os.WriteFile(filepath.Join(kept, catchKeptFile), append(head, []byte("\n{\"i\":0,\"text\":\"a\"}\n{\"i\":3,\"gone\":true}\n{\"i\":0,\"text\":\"a\"}\n{\"i\":4,")...), 0o600)
	half := listMeeting{name: "2026-12-08 16-00 Meet call", call: "Meet", start: at(8, 16)}.make(t, base)
	os.WriteFile(filepath.Join(base, "2026-11-20 — Imported chat.md"),
		[]byte(vault.SetProps("\nWe spoke.\n", map[string]any{"date": "2026-11-20T09:00", "with": []any{"Lee"}, "summary": "Kick-off."})), 0o600)
	os.MkdirAll(filepath.Join(base, "Not a recording"), 0o700)
	os.MkdirAll(filepath.Join(base, ".hidden"), 0o700)
	os.WriteFile(filepath.Join(base, vault.SchemaFile), []byte(`{"name":"Meetings"}`), 0o600)

	l := re.list(t, "")
	var ids []string
	for _, m := range l.Meetings {
		ids = append(ids, m.ID)
	}
	want := []string{"2026-12-08 16-00 Meet call", "2026-12-07 09-30 Meeting", "2026-12-05 14-00 Zoom call", "2026-12-01 — Pricing review", "2026-11-20 — Imported chat"}
	if !slices.Equal(ids, want) || l.Total != 5 || l.More {
		t.Fatalf("order %q total %d more %v", ids, l.Total, l.More)
	}
	if l.Model.ID == "" || l.Model.Name == "" {
		t.Fatalf("model %+v", l.Model)
	}
	h, k, z, f, row := l.Meetings[0], l.Meetings[1], l.Meetings[2], l.Meetings[3], l.Meetings[4]
	if h.Title != "Meet call" || !h.Recorded || h.Transcript || h.Notes || h.Sound != nil || h.Secs != 0 || h.Folder != "Meetings/"+filepath.Base(half) {
		t.Fatalf("half written %+v", h)
	}
	if k.Title != "Meeting" || k.Kept == nil || *k.Kept != (keptView{Done: 2, Total: 5}) || k.Secs != 300 || len(k.Sound) != 2 || k.Reading != nil {
		t.Fatalf("kept %+v %+v", k, k.Kept)
	}
	if z.Title != "Zoom call" || z.Notes || !z.Transcript || z.Note != "" || z.Secs != 3723 || z.SoundUntil != nil {
		t.Fatalf("no notes %+v", z)
	}
	if f.Title != "Pricing review" || !f.Notes || f.Note != "Meetings/2026-12-01 — Pricing review.md" || f.Shots != 2 || f.Pictures != nil ||
		!slices.Equal(f.With, []string{"Sam", "Priya"}) || f.Summary != "Prices stay; the plan ships in March." || f.Secs != 2465 ||
		f.SoundUntil == nil || !f.SoundUntil.Equal(at(31, 10)) || f.Call != "Teams" || !f.Start.Equal(at(1, 10)) {
		t.Fatalf("full %+v", f)
	}
	if row.Recorded || !row.Notes || row.Title != "Imported chat" || row.Note != "Meetings/2026-11-20 — Imported chat.md" ||
		!slices.Equal(row.With, []string{"Lee"}) || row.Summary != "Kick-off." || !row.Start.Equal(time.Date(2026, 11, 20, 9, 0, 0, 0, time.Local)) {
		t.Fatalf("row %+v", row)
	}

	if p := re.list(t, "?limit=2&offset=2"); len(p.Meetings) != 2 || p.Meetings[0].ID != want[2] || !p.More || p.Total != 5 {
		t.Fatalf("page %+v", p)
	}
	if p := re.list(t, "?limit=2&offset=4"); len(p.Meetings) != 1 || p.More {
		t.Fatalf("last page %+v", p)
	}
	one := re.list(t, "?id="+strings.ReplaceAll(filepath.Base(full), " ", "%20"))
	if len(one.Meetings) != 1 || !slices.Equal(one.Meetings[0].Pictures, []string{"0001.jpg", "0002.jpg"}) {
		t.Fatalf("one %+v", one)
	}
	if code, _ := re.call("GET", "/api/voice/meeting/list?id=nothing", ""); code != 404 {
		t.Fatal("an unknown id")
	}

	// what is happening: its notes being written, and a pass reading it (as GET /notes says it)
	re.v.meet.runs.begin(full)
	c := &re.v.meet.catch
	c.mu.Lock()
	c.jobs = append(c.jobs, &catchJob{dir: kept, again: true, places: make([]voice.Place, 341), done: 118})
	c.mu.Unlock()
	l = re.list(t, "")
	if k := l.Meetings[1]; k.Reading == nil || !k.Reading.Again || k.Reading.Done != 118 || k.Reading.Total != 341 || k.Kept != nil ||
		!strings.HasPrefix(k.Reading.Words, "Reading again") {
		t.Fatalf("reading %+v", k.Reading)
	}
	if !l.Meetings[3].Writing {
		t.Fatal("writing")
	}
	// busy: neither it nor its sound can be deleted
	for _, p := range []string{"/api/voice/meeting", "/api/voice/meeting/sound"} {
		if code, _ := re.call("DELETE", p, `{"id":"`+filepath.Base(kept)+`"}`); code != 409 {
			t.Fatalf("%s while it's read: %d", p, code)
		}
	}
	if code, _ := re.call("DELETE", "/api/voice/meeting", `{"id":"`+filepath.Base(full)+`"}`); code != 409 {
		t.Fatalf("while its notes are written: %d", code)
	}
	c.mu.Lock()
	c.jobs = nil
	c.mu.Unlock()
	re.v.meet.runs.end(full, "")
}

// Deleting: the sound (both audio files and what a stopped Read again kept) and a whole meeting (its folder and
// the row beside it) go to the vault's trash, so the Meetings database and the sync follow; a row alone goes the
// same way. Never a path from outside; the meeting being recorded is refused.
func TestMeetingDelete(t *testing.T) {
	re := newRecEnv(t)
	base := filepath.Join(re.srv.vaultDir(), recMeetings)
	os.MkdirAll(base, 0o700)
	start := time.Date(2026, 12, 2, 11, 0, 0, 0, time.Local)
	dir := listMeeting{name: "2026-12-02 — Roadmap", start: start, last: "10:00", secs: 600, shots: []string{"0001.jpg"},
		props: map[string]any{"date": "2026-12-02T11:00", "summary": "Roadmap."}}.make(t, base)
	os.WriteFile(filepath.Join(dir, catchKeptFile), []byte(`{"model":"x","lang":"en","sizes":[1,1],"places":[{"who":"Me","from":0,"to":1}]}`+"\n"), 0o600)
	os.WriteFile(filepath.Join(base, "2026-11-01 — Old.md"), []byte("# Old\n"), 0o600)
	id := filepath.Base(dir)

	for _, bad := range []string{"../x", "", ".trash", "Meetings/x"} {
		for _, p := range []string{"/api/voice/meeting", "/api/voice/meeting/sound"} {
			if code, _ := re.call("DELETE", p, `{"id":"`+bad+`"}`); code != 404 {
				t.Fatalf("%s %q: %d", p, bad, code)
			}
		}
	}
	if code, body := re.call("DELETE", "/api/voice/meeting/sound", `{"id":"`+id+`"}`); code != 200 {
		t.Fatalf("sound: %d %s", code, body)
	}
	for _, name := range []string{recMeFile, recThemFile, catchKeptFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Fatalf("%s stayed", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, recTranscript)); err != nil {
		t.Fatal("the transcript went with the sound")
	}
	if m := re.list(t, "?id="+strings.ReplaceAll(id, " ", "%20")).Meetings[0]; m.Sound != nil || m.SoundUntil != nil || !m.Transcript || m.Secs != 600 {
		t.Fatalf("after the sound %+v", m)
	}
	if code, _ := re.call("DELETE", "/api/voice/meeting/sound", `{"id":"`+id+`"}`); code != 404 {
		t.Fatal("no sound left")
	}
	trash := filepath.Join(re.srv.vaultDir(), vault.TrashDir)
	if !inTrash(t, trash, recMeFile) {
		t.Fatal("the sound isn't in the vault's trash")
	}

	if code, body := re.call("DELETE", "/api/voice/meeting", `{"id":"`+id+`"}`); code != 200 {
		t.Fatalf("meeting: %d %s", code, body)
	}
	for _, p := range []string{dir, dir + ".md"} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("%s stayed", p)
		}
	}
	if !inTrash(t, trash, id+".md") || !inTrash(t, trash, recTranscript) {
		t.Fatal("the meeting isn't in the vault's trash")
	}
	if code, _ := re.call("DELETE", "/api/voice/meeting", `{"id":"2026-11-01 — Old"}`); code != 200 {
		t.Fatal("a row alone")
	}
	if l := re.list(t, ""); len(l.Meetings) != 0 || l.Total != 0 {
		t.Fatalf("left %+v", l)
	}

	// the meeting being recorded can't go
	if err := re.v.meetBeginRec("", true); err != nil {
		t.Fatal(err)
	}
	re.v.recStart(re.v.meetNow())
	cur := re.v.recCur()
	if cur == "" {
		t.Fatal("not recording")
	}
	l := re.list(t, "")
	if len(l.Meetings) != 1 || !l.Meetings[0].Recording {
		t.Fatalf("recording %+v", l)
	}
	if code, _ := re.call("DELETE", "/api/voice/meeting", `{"id":"`+filepath.Base(cur)+`"}`); code != 409 {
		t.Fatalf("the one being recorded: %d", code)
	}
}

// inTrash: a file named name is somewhere in the vault's trash.
func inTrash(t *testing.T, trash, name string) bool {
	t.Helper()
	found := false
	filepath.WalkDir(trash, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == name {
			found = true
		}
		return nil
	})
	return found
}

// With Meetings off the routes are refused (the feature's path prefix), and only this PC may use them.
func TestMeetingListGate(t *testing.T) {
	re := newRecEnv(t)
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/voice/meeting/list", ""}, {"DELETE", "/api/voice/meeting", `{"id":"x"}`}, {"DELETE", "/api/voice/meeting/sound", `{"id":"x"}`},
	} {
		if w := re.req(c.method, c.path, tsPeer, testKey, c.body); w.Code != 403 {
			t.Fatalf("%s %s from a peer: %d", c.method, c.path, w.Code)
		}
	}
	if code, _ := re.call("GET", "/api/voice/meeting/list", ""); code != 200 {
		t.Fatal("on")
	}
	re.cfg.Update(func(c *config.Config) error { c.FeaturesOff = []string{"meetings"}; return nil })
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/voice/meeting/list", ""}, {"DELETE", "/api/voice/meeting", `{"id":"x"}`}, {"DELETE", "/api/voice/meeting/sound", `{"id":"x"}`},
	} {
		if code, body := re.call(c.method, c.path, c.body); code != 403 || !strings.Contains(body, "module off") {
			t.Fatalf("%s %s off: %d %s", c.method, c.path, code, body)
		}
	}
}

// Write again: a meeting with notes gets them written anew from its transcript (the old ones to the vault's trash);
// one without notes, or while Ask Claude is off, is refused and keeps what it has.
func TestMeetingWriteAgain(t *testing.T) {
	re := newRecEnv(t)
	base := filepath.Join(re.srv.vaultDir(), recMeetings)
	os.MkdirAll(base, 0o700)
	re.setSay(answers("# Budget review\nWith: Sam\n\nNew notes.\n"))
	dir := listMeeting{name: "2026-12-03 — Old title", start: time.Date(2026, 12, 3, 15, 0, 0, 0, time.Local), last: "30:00",
		props: map[string]any{"date": "2026-12-03T15:00", "summary": "Old."}}.make(t, base)
	bare := listMeeting{name: "2026-12-04 10-00 Meeting", start: time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local), last: "05:00"}.make(t, base)
	id := filepath.Base(dir)

	if code, _ := re.call("POST", "/api/voice/meeting/notes", `{"id":"`+filepath.Base(bare)+`","again":true}`); code != 404 {
		t.Fatal("no notes to write again")
	}
	re.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Enabled = false; return nil })
	if code, _ := re.call("POST", "/api/voice/meeting/notes", `{"id":"`+id+`","again":true}`); code != 409 {
		t.Fatal("Ask Claude off")
	}
	if _, err := os.Stat(dir + ".md"); err != nil {
		t.Fatal("a refusal put the notes away")
	}
	re.cfg.Update(func(c *config.Config) error { c.Voice.Claude.Enabled = true; return nil })
	if code, body := re.call("POST", "/api/voice/meeting/notes", `{"id":"`+id+`","again":true}`); code != 202 {
		t.Fatalf("again: %d %s", code, body)
	}
	re.notesSaved(t)
	re.v.meet.notes.Wait()
	b, err := os.ReadFile(filepath.Join(base, "2026-12-03 — Budget review.md"))
	if err != nil || !strings.Contains(string(b), "New notes.") {
		t.Fatalf("new notes %v:\n%s", err, b)
	}
	if _, err := os.Stat(dir + ".md"); err == nil {
		t.Fatal("the old notes stayed")
	}
	if !inTrash(t, filepath.Join(re.srv.vaultDir(), vault.TrashDir), id+".md") {
		t.Fatal("the old notes aren't in the trash")
	}
}
