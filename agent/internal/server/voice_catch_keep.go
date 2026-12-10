// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"orbit/internal/voice"
)

// What an unfinished Read again read (PROTOCOL 49.9). Read again writes each stretch it read, as it reads it, into a
// hidden file beside the recording's audio (catchKeptFile): first a line with the speech model, the language, the
// audio files' sizes and the places it found in them, then one line per place read (its index, its words, or that it
// isn't in the files). Stopped by Stop, by its allowance, by Orbit stopping or the PC shutting down (at most the
// stretch being read is lost), the next Read again of that recording with the same model and language and the same
// sound takes the places and what was read from there and reads only the rest; the lines go into the transcript in the
// places' order as if it had never stopped. Any other model, language or sound: it starts over. The file is never a
// transcript (transcript.md is replaced only by a complete pass) and is deleted when a pass completes, and with the
// recording's sound (recSweepIn). It holds the words read, like transcript.md beside it; the vault skips hidden files.

const catchKeptFile = ".orbit-again"

// catchKeepHead is a kept part's first line.
type catchKeepHead struct {
	Model  string        `json:"model"`
	Lang   string        `json:"lang"`
	Sizes  [2]int64      `json:"sizes"` // audio-me.wav's and audio-them.wav's (-1: not there)
	Places []voice.Place `json:"places"`
}

// catchKeepOne is a place read.
type catchKeepOne struct {
	I    int    `json:"i"`
	Text string `json:"text,omitempty"`
	Gone bool   `json:"gone,omitempty"` // not in the files
}

// catchKeep appends what a Read again reads to its kept part.
type catchKeep struct {
	mu sync.Mutex
	f  *os.File
}

// catchKeepLang is the language a pass reads in: meetings are read in English (Transcribe).
const catchKeepLang = voice.LangEnglish

// catchSoundSizes are the sizes of dir's two audio files (-1: not there).
func catchSoundSizes(dir string) [2]int64 {
	out := [2]int64{-1, -1}
	for i, name := range []string{recMeFile, recThemFile} {
		if f, err := recOpenWav(dir, name); err == nil {
			if st, err := f.Stat(); err == nil {
				out[i] = st.Size()
			}
			f.Close()
		}
	}
	return out
}

// catchKeepLoad reads dir's kept part for a Read again with model: its places and what was read of them (by index).
// False: there is none, or it was read with another model or language or from other sound (then it's deleted).
func catchKeepLoad(dir, model string) ([]voice.Place, map[int]catchKeepOne, bool) {
	p := filepath.Join(dir, catchKeptFile)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, nil, false
	}
	r := bufio.NewReader(bytes.NewReader(b))
	line, err := r.ReadBytes('\n')
	var h catchKeepHead
	if err != nil || json.Unmarshal(line, &h) != nil || h.Model != model || h.Lang != catchKeepLang || h.Sizes != catchSoundSizes(dir) {
		catchKeepDrop(dir)
		return nil, nil, false
	}
	read := map[int]catchKeepOne{}
	for {
		line, err := r.ReadBytes('\n')
		if err != nil { // the end, or a line cut short by a stop: what came before it counts
			break
		}
		var o catchKeepOne
		if json.Unmarshal(line, &o) == nil && o.I >= 0 && o.I < len(h.Places) {
			read[o.I] = o
		}
	}
	return h.Places, read, true
}

// catchKeepStart begins dir's kept part for a Read again with model that found places (an earlier one goes).
func catchKeepStart(dir, model string, places []voice.Place) (*catchKeep, error) {
	h, err := json.Marshal(catchKeepHead{Model: model, Lang: catchKeepLang, Sizes: catchSoundSizes(dir), Places: places})
	if err != nil {
		return nil, err
	}
	p := filepath.Join(dir, catchKeptFile)
	tmp := p + ".new"
	if err := os.WriteFile(tmp, append(h, '\n'), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return catchKeepOpen(dir)
}

// catchKeepOpen opens dir's kept part to go on adding to it.
func catchKeepOpen(dir string) (*catchKeep, error) {
	p := filepath.Join(dir, catchKeptFile)
	f, err := os.OpenFile(p, os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	// a line a stop cut short ends here, so the next one starts on its own
	last := make([]byte, 1)
	if st, err := f.Stat(); err == nil && st.Size() > 0 {
		if _, err := f.ReadAt(last, st.Size()-1); err == nil && last[0] != '\n' {
			_, _ = f.Write([]byte{'\n'})
		}
	}
	return &catchKeep{f: f}, nil
}

// add keeps place i's reading: its words, or gone (not in the files). Written at once, so a stop loses nothing read.
func (k *catchKeep) add(i int, text string, gone bool) {
	b, err := json.Marshal(catchKeepOne{I: i, Text: text, Gone: gone})
	if err != nil {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.f == nil {
		return
	}
	if _, err := k.f.Write(append(b, '\n')); err != nil {
		logf("voice: couldn't keep what Read again read: %v", recErr(err))
	}
}

// close lets the file go (the notes may move the folder after).
func (k *catchKeep) close() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.f != nil {
		k.f.Close()
		k.f = nil
	}
}

// catchKeepDrop deletes dir's kept part (none: nothing happens).
func catchKeepDrop(dir string) {
	if err := os.Remove(filepath.Join(dir, catchKeptFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		logf("voice: couldn't delete what an unfinished Read again read: %v", recErr(err))
	}
}
