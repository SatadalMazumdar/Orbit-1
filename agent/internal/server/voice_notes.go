// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"orbit/internal/claudecode"
	"orbit/internal/platform"
	"orbit/internal/vault"
)

// Notes after a recorded meeting (PROTOCOL 49.9). When a recorded meeting ends with at least notesMinSpeech of
// speech and asking Claude is on, Claude Code (the same rules as for questions: Windows, read-only tools, the text on
// stdin, nothing that skips asking) gets the owner's own instructions, a fixed instruction, the whole transcript with
// times and the list of screenshots it may look at, and answers with the notes in Markdown. Orbit writes them to
// notes.md in the meeting's folder (Claude writes nothing), with links to the transcript, the audio and the
// screenshots, and the island says so with a button that opens them.

const (
	notesCardID    = "voice-notes"
	notesCardOn    = time.Minute
	notesMinSpeech = time.Minute
)

// notesWait is how long Claude may take for the notes (a variable for tests).
var notesWait = 5 * time.Minute

// recOpenPath opens a file with its app (notes saved outside the vault; a variable for tests).
var recOpenPath = platform.OpenPath

// notesPrompt is appended to Claude Code's system prompt for the notes (instead of claudecode.Prompt, which is for
// short spoken answers).
const notesPrompt = `You write the notes of a meeting from its transcript, for the user's own notes. ` +
	`Reply with the notes in plain Markdown and nothing else: no preamble, no closing remarks. ` +
	`Don't create files, documents or artifacts: your reply is saved as the note.` + "\n"

// notesAsk is the instruction that goes before the transcript.
const notesAsk = `Write the notes of a meeting I was in, from its transcript below. The transcript was written down by a ` +
	`speech model on my PC as people spoke, so it may contain mishearings: "Me" is me, "Them" is everyone else, and ` +
	`each line starts with its time since the recording began. Screenshots of the meeting window taken during it are ` +
	`listed after the transcript with their times; look at the ones that help (slides, shared documents) with your ` +
	`Read tool. Use only what was said or shown: never invent names, numbers, dates or decisions, and where a word is ` +
	`unclear, say so. Start with a line "# " and a short title for the meeting, then a short summary, then the ` +
	`sections "## Decisions", "## Action items" (who, what, and when if it was said) and "## Open questions"; write ` +
	`"None." in a section with nothing in it.`

// recNotes writes the notes of a finished recording, or says on the island why there are none.
func (v *voiceState) recNotes(d recDone) {
	switch {
	case d.spoken() < notesMinSpeech:
		v.notesCard(d, recTranscript, "Meeting saved", "Recording and transcript saved; no notes: under a minute of speech")
		return
	case !v.claudeOn():
		v.notesCard(d, recTranscript, "Meeting saved", "Recording and transcript saved. Turn on “Ask Claude” for notes")
		return
	}
	t0 := time.Now()
	text, err := v.notesWrite(d)
	if err == nil {
		err = v.recWriteNote(&d, recNotes, notesFile(d, text))
	}
	if err != nil {
		logf("voice: the meeting's notes: %v", err)
		v.notesCard(d, recTranscript, "Meeting saved", "Recording and transcript saved; the notes failed: "+voiceClipN(err.Error(), 60))
		return
	}
	logf("voice: the meeting's notes written in %s", time.Since(t0).Round(time.Second))
	v.notesCard(d, recNotes, "Meeting notes saved", d.title())
}

// notesWrite asks Claude Code for the notes, in a conversation of their own.
func (v *voiceState) notesWrite(d recDone) (string, error) {
	o, err := v.claudeOptions()
	if err != nil {
		return "", err
	}
	o.Prompt = filepath.Join(claudeDir(), "notes-prompt.txt")
	o.NoWeb = true // the transcript holds other people's words: no web, so they can't have Claude send files out
	if err := os.WriteFile(o.Prompt, []byte(notesPrompt), 0o600); err != nil {
		return "", err
	}
	if !inDirs(d.dir, append([]string{o.Dir}, o.AddDirs...)) {
		o.AddDirs = append(o.AddDirs, d.dir) // the screenshots
	}
	conv, err := claudeStart(o)
	if err != nil {
		return "", errors.New("couldn't start Claude Code: " + err.Error())
	}
	defer conv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), notesWait)
	defer cancel()
	var text strings.Builder
	res, err := conv.Ask(ctx, v.notesQuestion(d), func(l claudecode.Line) {
		switch l.Kind {
		case claudecode.Message: // what came before a tool was a preamble
			text.Reset()
		case claudecode.Text:
			text.WriteString(l.Text)
		}
	})
	switch {
	case err != nil:
		return "", err
	case res.IsError:
		return "", errors.New("Claude: " + nonEmpty(strings.TrimSpace(res.Text), "something went wrong"))
	}
	out := strings.TrimSpace(nonEmpty(res.Text, text.String()))
	if out == "" {
		return "", errors.New("Claude had no notes")
	}
	return out, nil
}

// notesQuestion is what goes to Claude on stdin: the owner's instructions, the instruction, the transcript and the
// screenshots.
func (v *voiceState) notesQuestion(d recDone) string {
	var b strings.Builder
	if in := strings.TrimSpace(v.s.cfg.Get().Voice.Meeting.Instructions); in != "" {
		b.WriteString(meetMine + "\n" + in + "\n\n")
	}
	b.WriteString(notesAsk + "\n\nThe meeting: " + d.title() + ".\n\nTranscript:\n\n" + d.transcript())
	if len(d.shots) > 0 {
		b.WriteString("\nScreenshots:\n\n")
		for _, s := range d.shots {
			fmt.Fprintf(&b, "[%s] %s\n", d.stamp(s.at), filepath.Join(d.dir, filepath.FromSlash(s.name)))
		}
	}
	return b.String()
}

// notesFile is notes.md: Claude's notes, then links to what was recorded.
func notesFile(d recDone, notes string) string {
	var b strings.Builder
	b.WriteString(vault.SetProps("", map[string]any{"meeting": d.at.Format("2006-01-02T15:04"), "tags": []any{"meeting", "meeting-notes"}}))
	if !strings.HasPrefix(notes, "# ") {
		b.WriteString("\n# " + d.title() + "\n")
	}
	b.WriteString("\n" + notes + "\n\n## Recording\n\n- [Transcript](" + recTranscript + ")\n")
	for _, f := range []struct{ name, label string }{{recMeFile, "My microphone"}, {recThemFile, "The PC's sound"}} {
		if _, err := os.Stat(filepath.Join(d.dir, f.name)); err == nil {
			b.WriteString("- [" + f.label + "](" + f.name + ")\n")
		}
	}
	if len(d.shots) > 0 {
		fmt.Fprintf(&b, "- Screenshots (%d, in %s/):", len(d.shots), recShotsDir)
		for _, s := range d.shots {
			b.WriteString(" [" + d.stamp(s.at) + "](" + s.name + ")")
		}
		b.WriteString("\n")
	} else if d.shotsWhy != "" {
		b.WriteString("- No screenshots: " + d.shotsWhy + "\n")
	}
	if d.why != "" {
		b.WriteString("\nRecording stopped early: " + d.why + "\n")
	}
	return b.String()
}

// notesCard says the meeting is saved, with a button that opens file (in the meeting's folder): in Orbit Notes when
// it's in the vault, else with its app.
func (v *voiceState) notesCard(d recDone, file, title, text string) {
	v.s.ShowCard(platform.IslandCard{ID: notesCardID, Kind: "info", Icon: "check", Title: title, Text: text,
		Until: time.Now().Add(notesCardOn), Buttons: []platform.IslandButton{{ID: "open", Label: "Open", Primary: true}}},
		func(b string) {
			if b != "open" || v.s.opt.Demo {
				return
			}
			if d.note != "" {
				v.s.want("note:" + d.note + "/" + file)
				if v.s.opt.OnShow != nil {
					v.s.opt.OnShow()
				}
				return
			}
			if err := recOpenPath(filepath.Join(d.dir, file)); err != nil {
				logf("voice: couldn't open the meeting's %s: %v", file, err)
			}
		})
}

// inDirs reports whether dir is one of dirs or inside one.
func inDirs(dir string, dirs []string) bool {
	for _, d := range dirs {
		if rel, err := filepath.Rel(d, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
