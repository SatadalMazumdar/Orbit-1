// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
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
// times and the list of screenshots it may look at, and answers with the notes in Markdown. Orbit writes them
// (Claude writes nothing) beside the meeting's folder, renamed "<date> — <title>", as a row of the Meetings database
// (voice_rows.go), with only the meeting's own screenshots shown in them and links to the transcript, the audio and
// the screenshots, and the island says so with a button that opens them.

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
	`listed after the transcript with their times, file names and full paths; look at the ones that help (slides, ` +
	`shared documents) with your Read tool. Use only what was said or shown: never invent names, numbers, dates or ` +
	`decisions, and where a word is unclear, say so. Line 1 is "# " and a short title for the meeting. Line 2 is ` +
	`"With: " and the people or companies in the meeting other than me, separated by commas, only names that were ` +
	`said or shown ("With: unknown" when there are none). Then a short summary paragraph, then the sections ` +
	`"## Decisions", "## Action items" (who, what, and when if it was said) and "## Open questions"; write "None." in ` +
	`a section with nothing in it.`

// notesShotsAsk follows the list of screenshots.
const notesShotsAsk = `Where a screenshot shows what the notes are talking about at that point (a slide, a shared ` +
	`document, a diagram, a screen being shown), put it right there on a line of its own as ![what it shows](0007.jpg), ` +
	`with its file name. Only the ones that add something: never the same one twice, never one that only shows faces.`

// recNotes writes the notes of a finished recording, or says on the island why there are none.
func (v *voiceState) recNotes(d recDone) {
	switch {
	case d.spoken() < notesMinSpeech:
		v.notesCard(d.file(recTranscript), "Meeting saved", "Recording and transcript saved; no notes: under a minute of speech")
		return
	case !v.claudeOn():
		v.notesCard(d.file(recTranscript), "Meeting saved", "Recording and transcript saved. Turn on “Ask Claude” for notes")
		return
	}
	t0 := time.Now()
	text, err := v.notesWrite(d)
	var n notesParts
	var f recFile
	if err == nil {
		n = notesSplit(text)
		f, err = v.recPlaceNotes(&d, n)
	}
	if err != nil {
		logf("voice: the meeting's notes: %v", recErr(err))
		v.notesCard(d.file(recTranscript), "Meeting saved", "Recording and transcript saved; the notes failed: "+voiceClipN(recErr(err).Error(), 60))
		return
	}
	logf("voice: the meeting's notes written in %s", time.Since(t0).Round(time.Second))
	v.notesCard(f, "Meeting notes saved", nonEmpty(n.title, d.title()))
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
		b.WriteString("\nScreenshots (time, file name, full path):\n\n")
		for _, s := range d.shots {
			fmt.Fprintf(&b, "[%s] %s %s\n", d.stamp(s.at), path.Base(s.name), filepath.Join(d.dir, filepath.FromSlash(s.name)))
		}
		b.WriteString("\n" + notesShotsAsk + "\n")
	}
	return b.String()
}

// notesFile is the meeting's notes: the properties of a row of the Meetings database, Claude's notes with only the
// meeting's own screenshots in them, then links to what was recorded. shotsAt is the folder the screenshots' paths
// given to Claude were in; prefix is the meeting's folder as a link from where the note is
// ("2026-12-09%20—%20Pricing%20review/"; "" for notes.md in it).
func notesFile(d recDone, n notesParts, shotsAt, prefix string) string {
	props := map[string]any{"meeting": d.at.Format("2006-01-02T15:04"), "tags": []any{"meeting", "meeting-notes"},
		"date": d.begin().Format("2006-01-02T15:04")}
	if len(n.with) > 0 {
		props["with"] = n.with
	}
	if n.summary != "" {
		props["summary"] = n.summary
	}
	var b strings.Builder
	b.WriteString(vault.SetProps("", props))
	if n.title == "" {
		b.WriteString("\n# " + d.title() + "\n")
	}
	b.WriteString("\n" + notesImages(n.body, d.shots, shotsAt, prefix) + "\n\n## Recording\n\n- [Transcript](" + prefix + recTranscript + ")\n")
	for _, f := range []struct{ name, label string }{{recMeFile, "My microphone"}, {recThemFile, "The PC's sound"}} {
		if _, err := os.Stat(filepath.Join(d.dir, f.name)); err == nil {
			b.WriteString("- [" + f.label + "](" + prefix + f.name + ")\n")
		}
	}
	if len(d.shots) > 0 {
		fmt.Fprintf(&b, "- Screenshots (%d, in %s/):", len(d.shots), recShotsDir)
		for _, s := range d.shots {
			b.WriteString(" [" + d.stamp(s.at) + "](" + prefix + linkPath(strings.Split(s.name, "/")...) + ")")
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

// notesCard says the meeting is saved, with a button that opens f (its notes, else its transcript): in Orbit Notes
// when it's in the vault, else with its app.
func (v *voiceState) notesCard(f recFile, title, text string) {
	v.s.ShowCard(platform.IslandCard{ID: notesCardID, Kind: "info", Icon: "check", Title: title, Text: text,
		Until: time.Now().Add(notesCardOn), Buttons: []platform.IslandButton{{ID: "open", Label: "Open", Primary: true}}},
		func(b string) {
			if b != "open" || v.s.opt.Demo {
				return
			}
			if f.note != "" {
				v.s.want("note:" + f.note)
				if v.s.opt.OnShow != nil {
					v.s.opt.OnShow()
				}
				return
			}
			if err := recOpenPath(f.disk); err != nil {
				logf("voice: couldn't open the meeting's notes: %v", recErr(err))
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
