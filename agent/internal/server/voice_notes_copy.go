// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// A meeting's notes from a copy (PROTOCOL 49.9). When the meeting's folder can't be given to Claude Code where it
// runs (Claude Code in WSL and the vault on a drive WSL doesn't mount: Google Drive's G:), Claude reads a copy of
// the transcript and the screenshots in Orbit's data folder instead (<data dir>\claude\meeting-copy\<random>\, the
// folder of the prompt file, which is checked to be reachable), with the same question, tools and model. Orbit
// still writes the notes into the meeting's own folder, and the copy is deleted when they're done or failed; copies a
// stop halfway left are deleted when Orbit starts. The audio is never copied. The contact sheets of the screenshots
// (voice_notes_sheets.go) are made in the copy, or, when Claude reads the meeting's own folder, in a folder of their
// own here, under the same clean-up: never in the meeting's folder, which syncs.

const notesCopyDir = "meeting-copy"

// notesCopies are the copies being read now (never deleted by notesCopyClean).
var notesCopies = struct {
	sync.Mutex
	on map[string]bool
}{on: map[string]bool{}}

// notesCopy copies d's transcript and screenshots to a new folder in Orbit's data folder, and returns it and what
// deletes it.
func notesCopy(d recDone) (string, func(), error) {
	dir, drop, err := notesTemp()
	if err != nil {
		return "", nil, err
	}
	files := []string{recTranscript}
	for _, s := range d.shots {
		files = append(files, s.name)
	}
	if err := os.MkdirAll(filepath.Join(dir, recShotsDir), 0o700); err != nil {
		drop()
		return "", nil, err
	}
	for _, f := range files {
		err := copyFile(filepath.Join(d.dir, filepath.FromSlash(f)), filepath.Join(dir, filepath.FromSlash(f)))
		if err != nil && !(f == recTranscript && os.IsNotExist(err)) { // the transcript goes on stdin anyway
			drop()
			return "", nil, err
		}
	}
	return dir, drop, nil
}

// notesTemp makes a new folder in Orbit's data folder for a meeting's notes (<data dir>\claude\meeting-copy\<random>\:
// a copy, or the contact sheets of a meeting Claude reads in its own folder), and returns it and what deletes it.
// Until then notesCopyClean leaves it.
func notesTemp() (string, func(), error) {
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", nil, err
	}
	dir := filepath.Join(claudeDir(), notesCopyDir, hex.EncodeToString(id[:]))
	notesCopies.Lock()
	notesCopies.on[dir] = true
	notesCopies.Unlock()
	drop := func() {
		if err := os.RemoveAll(dir); err != nil {
			logf("voice: couldn't delete the copy of a meeting made for its notes: %v", recErr(err))
		}
		notesCopies.Lock()
		delete(notesCopies.on, dir)
		notesCopies.Unlock()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		drop()
		return "", nil, err
	}
	return dir, drop, nil
}

// copyFile copies the file from to a new file to.
func copyFile(from, to string) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}

// notesCopyClean deletes the copies a stop left (when Orbit starts; never one being read).
func notesCopyClean() {
	base := filepath.Join(claudeDir(), notesCopyDir)
	list, err := os.ReadDir(base)
	if err != nil {
		return
	}
	notesCopies.Lock()
	defer notesCopies.Unlock()
	n := 0
	for _, e := range list {
		p := filepath.Join(base, e.Name())
		if !notesCopies.on[p] && os.RemoveAll(p) == nil {
			n++
		}
	}
	if n > 0 {
		logf("voice: deleted %d copies of meetings left from notes that didn't finish", n)
	}
}
