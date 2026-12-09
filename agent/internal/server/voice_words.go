// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"orbit/internal/config"
	"orbit/internal/platform"
	"orbit/internal/voice"
)

// Your words (PROTOCOL 49.18): what Dictation learned from the person, so a word the speech model gets wrong is typed
// right the next time. Two kinds in one list: a correction (heard → meant, "ignite" → "Ignyte") and a word with its
// spelling ("Kubernetes"). Learned three ways, each the person's own act: fixing a typed dictation in the panel
// (voice_dictfix.go), correcting a word out loud with Claude's cleanup on (voice_clean.go reads what Claude reports),
// and by hand in Settings → Voice → Dictation → Your words. Each entry keeps when and how it was learned and how often
// it was used.
//
// Used, on this PC, for dictations only: after the tidy step every dictation's text goes through them
// (voice.ApplyWords), with Claude on or off; with Claude's cleanup on they also go with the text to Claude, so it
// fixes near misses too. Never for commands, questions or meetings.
//
// Kept in a file of their own in Orbit's data folder (wordsPath: never config.json), only the owner can read it,
// written whole each time (config.WriteAtomic); at most wordsMax entries (the least used, oldest go first). A file
// that can't be read is kept aside (.corrupt) and the list starts empty. Per PC, never synced, and never sent
// anywhere but to Claude Code as above. The log never has them, only how many.
//
//	GET    /api/voice/words       (local) → wordsView (newest first)
//	POST   /api/voice/words       (local) {heard?, meant} → wordsView (400 with why it isn't taken)
//	PUT    /api/voice/words/{id}  (local) {heard?, meant} → wordsView
//	DELETE /api/voice/words/{id}  (local) → wordsView
//	DELETE /api/voice/words       (local) → wordsView (all of them)

// How an entry was learned.
const (
	wordsHand   = "hand"   // added in Settings
	wordsFixed  = "fix"    // from a fix in the panel
	wordsSpoken = "spoken" // from a correction said out loud (Claude's cleanup)
)

const (
	wordsMax         = 500  // entries kept at most
	wordsPromptMost  = 150  // entries that go to Claude's cleanup at most …
	wordsPromptBytes = 4096 // … and bytes
)

// wordsPath is the file (a variable for tests).
var wordsPath = func() string { return filepath.Join(platform.DataDir(), "dictation-words.json") }

// wordEntry is one of the person's words.
type wordEntry struct {
	ID    string    `json:"id"`
	Heard string    `json:"heard,omitempty"` // "" for a word
	Meant string    `json:"meant"`
	How   string    `json:"how"` // wordsHand, wordsFixed or wordsSpoken
	At    time.Time `json:"at"`  // when it was learned (or last changed)
	Uses  int       `json:"uses,omitempty"`
	Used  time.Time `json:"used,omitzero"` // when it was last used
}

// wordsFile is the file's contents.
type wordsFile struct {
	Words []wordEntry `json:"words"`
}

// wordsState is the list in memory (read from the file once).
type wordsState struct {
	mu   sync.Mutex
	read bool
	list []wordEntry
}

// wordsUndo is what one learning changed: the entries it added, and those it changed as they were before.
type wordsUndo struct {
	added   []string
	changed []wordEntry
}

// wordsLoad reads the file the first time (w.mu held).
func (w *wordsState) wordsLoad() {
	if w.read {
		return
	}
	w.read = true
	path := wordsPath()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var f wordsFile
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err != nil {
		aside := path + ".corrupt"
		if rerr := os.Rename(path, aside); rerr != nil {
			logf("dictation: your words couldn't be read, nor kept aside: %v", rerr)
		} else {
			logf("dictation: your words couldn't be read: kept aside as %s, starting with none", filepath.Base(aside))
		}
		return
	}
	for _, e := range f.Words {
		if e.ID != "" && wordsSideOK(e.Meant) && (e.Heard == "" || wordsSideOK(e.Heard)) && len(w.list) < wordsMax {
			w.list = append(w.list, e)
		}
	}
}

// wordsSave writes the list (w.mu held). The log says when it can't, never what's in it.
func (w *wordsState) wordsSave() {
	data, err := json.MarshalIndent(wordsFile{Words: w.list}, "", "  ")
	if err == nil {
		path := wordsPath()
		if err = config.WriteAtomic(path, append(data, '\n')); err == nil {
			err = os.Chmod(path, 0o600)
		}
	}
	if err != nil {
		logf("dictation: couldn't save your words: %v", err)
	}
}

// wordsSideOK: s can be a side of an entry (voice.WordsOK, and no < or >: they fence the words for Claude).
func wordsSideOK(s string) bool {
	return voice.WordsOK(s) && !strings.ContainsAny(s, "<>") && strings.TrimSpace(s) == s
}

// wordsKey is what makes two entries the same one: a correction's heard words, a word's own words (any capitals).
func wordsKey(heard, meant string) string {
	if heard == "" {
		return "w\x00" + strings.Join(voice.WordKeys(meant), " ")
	}
	return "c\x00" + strings.Join(voice.WordKeys(heard), " ")
}

// wordsNorm is an entry as kept: sides trimmed; a "correction" that only changes capitals is a word.
func wordsNorm(f voice.WordFix) voice.WordFix {
	f.Heard, f.Meant = strings.TrimSpace(f.Heard), strings.TrimSpace(f.Meant)
	if f.Heard != "" && strings.Join(voice.WordKeys(f.Heard), " ") == strings.Join(voice.WordKeys(f.Meant), " ") {
		f.Heard = ""
	}
	return f
}

// wordsWhyNot is why f can't be kept ("" when it can).
func wordsWhyNot(f voice.WordFix) string {
	switch {
	case f.Meant == "":
		return "Type the word as it should be written"
	case !wordsSideOK(f.Meant) || f.Heard != "" && !wordsSideOK(f.Heard):
		return "Up to 6 words and 80 characters a side, on one line, without < or >"
	}
	return ""
}

// wordsLearn keeps fixes (learned how), each in place of the entry it matches (wordsKey) or added, and drops the least
// used, oldest entries beyond wordsMax (never one just learned). It returns what it kept and how to take it back.
func (v *voiceState) wordsLearn(fixes []voice.WordFix, how string) ([]voice.WordFix, *wordsUndo) {
	w := &v.words
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wordsLoad()
	u := &wordsUndo{}
	var kept []voice.WordFix
	now := time.Now()
	for _, f := range fixes {
		f = wordsNorm(f)
		if wordsWhyNot(f) != "" {
			continue
		}
		k := wordsKey(f.Heard, f.Meant)
		i := slices.IndexFunc(w.list, func(e wordEntry) bool { return wordsKey(e.Heard, e.Meant) == k })
		switch {
		case i >= 0 && w.list[i].Meant == f.Meant:
			continue // known already
		case i >= 0:
			u.changed = append(u.changed, w.list[i])
			w.list[i].Heard, w.list[i].Meant, w.list[i].How, w.list[i].At = f.Heard, f.Meant, how, now
		default:
			e := wordEntry{ID: config.RandomHex(6), Heard: f.Heard, Meant: f.Meant, How: how, At: now}
			w.list = append(w.list, e)
			u.added = append(u.added, e.ID)
		}
		kept = append(kept, f)
	}
	if len(kept) == 0 {
		return nil, nil
	}
	w.wordsCap(u.added)
	w.wordsSave()
	logf("dictation: learned %d of your words (%s)", len(kept), how)
	return kept, u
}

// wordsCap drops the least used entries, the oldest of them first, beyond wordsMax (keep: never these; w.mu held).
func (w *wordsState) wordsCap(keep []string) {
	for len(w.list) > wordsMax {
		drop := -1
		for i, e := range w.list {
			if slices.Contains(keep, e.ID) {
				continue
			}
			if d := drop; d < 0 || e.Uses < w.list[d].Uses || e.Uses == w.list[d].Uses && wordsLast(e).Before(wordsLast(w.list[d])) {
				drop = i
			}
		}
		if drop < 0 {
			return
		}
		w.list = slices.Delete(w.list, drop, drop+1)
	}
}

// wordsLast is when e was last learned or used.
func wordsLast(e wordEntry) time.Time {
	if e.Used.After(e.At) {
		return e.Used
	}
	return e.At
}

// wordsTakeBack undoes a learning (u from wordsLearn).
func (v *voiceState) wordsTakeBack(u *wordsUndo) {
	if u == nil {
		return
	}
	w := &v.words
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wordsLoad()
	w.list = slices.DeleteFunc(w.list, func(e wordEntry) bool { return slices.Contains(u.added, e.ID) })
	for _, old := range u.changed {
		if i := slices.IndexFunc(w.list, func(e wordEntry) bool { return e.ID == old.ID }); i >= 0 {
			w.list[i] = old
		}
	}
	w.wordsSave()
}

// wordsInUse is the list as it's used: the most used first, then the newest.
func (w *wordsState) wordsInUse() []wordEntry {
	l := slices.Clone(w.list)
	slices.SortStableFunc(l, func(a, b wordEntry) int {
		if a.Uses != b.Uses {
			return b.Uses - a.Uses
		}
		return b.At.Compare(a.At)
	})
	return l
}

// wordsApply is a dictation's text with the person's words applied (voice.ApplyWords); the entries used count one
// more use. With Claude off this is what's typed.
func (v *voiceState) wordsApply(text string) string {
	w := &v.words
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wordsLoad()
	if len(w.list) == 0 {
		return text
	}
	l := w.wordsInUse()
	fixes := make([]voice.WordFix, len(l))
	for i, e := range l {
		fixes[i] = voice.WordFix{Heard: e.Heard, Meant: e.Meant}
	}
	out, used := voice.ApplyWords(text, fixes)
	if len(used) == 0 {
		return text
	}
	now := time.Now()
	for _, i := range used {
		if j := slices.IndexFunc(w.list, func(e wordEntry) bool { return e.ID == l[i].ID }); j >= 0 {
			w.list[j].Uses++
			w.list[j].Used = now
		}
	}
	w.wordsSave()
	return out
}

// wordsPrompt is the person's words as they go to Claude's cleanup, fenced as data: "heard → meant" or the word, one
// a line, the most used and newest first, at most wordsPromptMost and wordsPromptBytes ("" when there are none).
func (v *voiceState) wordsPrompt() string {
	w := &v.words
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wordsLoad()
	var b strings.Builder
	n := 0
	for _, e := range w.wordsInUse() {
		line := e.Meant
		if e.Heard != "" {
			line = e.Heard + " " + voice.LearnedArrow + " " + e.Meant
		}
		if n >= wordsPromptMost || b.Len()+len(line)+1 > wordsPromptBytes {
			break
		}
		b.WriteString(line + "\n")
		n++
	}
	if n == 0 {
		return ""
	}
	return "<words>\n" + b.String() + "</words>\n"
}

// wordsNote is what was learned, in a few words ("ignite → Ignyte", "Kubernetes", and how many more).
func wordsNote(fixes []voice.WordFix) string {
	var parts []string
	for _, f := range fixes[:min(2, len(fixes))] {
		if f.Heard == "" {
			parts = append(parts, f.Meant)
		} else {
			parts = append(parts, f.Heard+" "+voice.LearnedArrow+" "+f.Meant)
		}
	}
	s := strings.Join(parts, ", ")
	if n := len(fixes) - 2; n > 0 {
		s += ", " + strconv.Itoa(n) + " more"
	}
	return s
}

// ---- Settings (local) --------------------------------------------------------------------------------------------

func init() {
	extraRoutes = append(extraRoutes, func(s *Server) {
		s.mux.Handle("GET /api/voice/words", s.localOnly(s.getWords))
		s.mux.Handle("POST /api/voice/words", s.localOnly(s.addWord))
		s.mux.Handle("PUT /api/voice/words/{id}", s.localOnly(s.editWord))
		s.mux.Handle("DELETE /api/voice/words/{id}", s.localOnly(s.deleteWord))
		s.mux.Handle("DELETE /api/voice/words", s.localOnly(s.deleteWords))
	})
}

// wordsView is the list as Settings shows it.
type wordsView struct {
	Words []wordEntry `json:"words"` // newest first
	Max   int         `json:"max"`
}

func (s *Server) wordsView() wordsView {
	w := &s.voice().words
	w.mu.Lock()
	defer w.mu.Unlock()
	w.wordsLoad()
	l := slices.Clone(w.list)
	slices.SortStableFunc(l, func(a, b wordEntry) int { return b.At.Compare(a.At) })
	if l == nil {
		l = []wordEntry{}
	}
	return wordsView{Words: l, Max: wordsMax}
}

func (s *Server) getWords(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.wordsView())
}

// wordIn reads an entry from a request (false: it answered 400).
func wordIn(w http.ResponseWriter, r *http.Request) (voice.WordFix, bool) {
	var in voice.WordFix
	if !decode(w, r, &in) {
		return in, false
	}
	in = wordsNorm(in)
	if why := wordsWhyNot(in); why != "" {
		writeErr(w, http.StatusBadRequest, why)
		return in, false
	}
	return in, true
}

func (s *Server) addWord(w http.ResponseWriter, r *http.Request) {
	in, ok := wordIn(w, r)
	if !ok {
		return
	}
	if _, u := s.voice().wordsLearn([]voice.WordFix{in}, wordsHand); u == nil {
		writeErr(w, http.StatusConflict, "Already in your words")
		return
	}
	writeJSON(w, http.StatusOK, s.wordsView())
}

func (s *Server) editWord(w http.ResponseWriter, r *http.Request) {
	in, ok := wordIn(w, r)
	if !ok {
		return
	}
	ws := &s.voice().words
	ws.mu.Lock()
	ws.wordsLoad()
	id := r.PathValue("id")
	i := slices.IndexFunc(ws.list, func(e wordEntry) bool { return e.ID == id })
	k := wordsKey(in.Heard, in.Meant)
	other := slices.IndexFunc(ws.list, func(e wordEntry) bool { return e.ID != id && wordsKey(e.Heard, e.Meant) == k })
	switch {
	case i < 0:
		ws.mu.Unlock()
		writeErr(w, http.StatusNotFound, "no such word")
		return
	case other >= 0:
		ws.mu.Unlock()
		writeErr(w, http.StatusConflict, "Already in your words")
		return
	}
	ws.list[i].Heard, ws.list[i].Meant, ws.list[i].How, ws.list[i].At = in.Heard, in.Meant, wordsHand, time.Now()
	ws.wordsSave()
	ws.mu.Unlock()
	writeJSON(w, http.StatusOK, s.wordsView())
}

func (s *Server) deleteWord(w http.ResponseWriter, r *http.Request) {
	ws := &s.voice().words
	ws.mu.Lock()
	ws.wordsLoad()
	id := r.PathValue("id")
	n := len(ws.list)
	ws.list = slices.DeleteFunc(ws.list, func(e wordEntry) bool { return e.ID == id })
	gone := len(ws.list) < n
	if gone {
		ws.wordsSave()
	}
	ws.mu.Unlock()
	if !gone {
		writeErr(w, http.StatusNotFound, "no such word")
		return
	}
	writeJSON(w, http.StatusOK, s.wordsView())
}

func (s *Server) deleteWords(w http.ResponseWriter, r *http.Request) {
	ws := &s.voice().words
	ws.mu.Lock()
	ws.wordsLoad()
	ws.list = nil
	ws.wordsSave()
	ws.mu.Unlock()
	logf("dictation: your words were all deleted")
	writeJSON(w, http.StatusOK, s.wordsView())
}
