// SPDX-License-Identifier: GPL-3.0-or-later

package voice

import (
	"archive/tar"
	"bufio"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The models and their runtime are fetched once, when voice commands are first turned on, and checked against these
// hashes; nothing else is ever downloaded and recognition never goes online. The natural voice that reads Claude's
// answers (PROTOCOL 49.7) and the bigger speech models of the catalogue (Models, PROTOCOL 49.1) are downloads of their
// own, only on the user's request; they share the runtime.
//
//	runtime: sherpa-onnx 2.0.3 for Windows x64, the Mac's or Linux's processor (Apache-2.0), with ONNX Runtime (MIT):
//	         two DLLs, dylibs or .so files, the build with speech generation (one runtime for listening and speaking;
//	         runtimes.go). The Linux packages carry it (PackagedRuntime): nothing to download there
//	speech:  NVIDIA Parakeet TDT-CTC 110M, English, 8-bit (CC-BY-4.0), sherpa-onnx's export, ~130 MB unpacked
//	vad:     Silero VAD v5 (MIT), 2 MB
//	natural: Supertonic 3, 8-bit (model OpenRAIL-M, code MIT; Supertone Inc.), sherpa-onnx's export, ten voices,
//	         ~140 MB unpacked
//	models:  the catalogue's others (Models): NVIDIA Parakeet TDT 0.6B v2 (CC-BY-4.0) and three Whispers (MIT),
//	         English, 8-bit, sherpa-onnx's exports, 0.7 to 1.8 GB unpacked
type pkg struct {
	name   string // folder under the voice folder
	url    string
	sha256 string
	size   int64 // download size (progress before the server answers; a cap at 2×)
	// keep maps a path in the archive to its name in the folder ("" = skip it); nil = the download is the file
	// itself, saved as file
	keep func(name string) string
	file string
	// largest caps one unpacked file (0 = maxFile)
	largest int64
}

const releases = "https://github.com/k2-fsa/sherpa-onnx/releases/download/"

const (
	speechModel = "model.int8.onnx"
	speechVocab = "tokens.txt"
)

var (
	speechPkg = pkg{
		name:   "parakeet-tdt-ctc-110m-en-int8",
		url:    releases + "asr-models/sherpa-onnx-nemo-parakeet_tdt_ctc_110m-en-36000-int8.tar.bz2",
		sha256: "17f945007b52ccd8b7200ffc7c5652e9e8e961dfdf479cefcabd06cf5703630b",
		size:   104_337_827,
		keep: func(name string) string {
			if b := path.Base(name); (b == speechModel || b == speechVocab) && !strings.Contains(name, "test_wavs") {
				return b
			}
			return ""
		},
	}
	vadPkg = pkg{
		name:   "silero-vad-5",
		url:    releases + "asr-models/silero_vad_v5.onnx",
		sha256: "6b99cbfd39246b6706f98ec13c7c50c6b299181f2474fa05cbc8046acc274396",
		size:   2_313_101,
		file:   "silero_vad.onnx",
	}
	naturalPkg = pkg{
		name:   "supertonic-3-int8",
		url:    releases + "tts-models/sherpa-onnx-supertonic-3-tts-int8-2026-05-11.tar.bz2",
		sha256: "82fa96f91c4ef8abaae3a14a3f4153facf88bed821d1f7331cec2700f432c427",
		size:   128_774_318,
		keep: func(name string) string { // its files + LICENSE (the code's MIT; the model's licence is linked in the UI)
			if b := path.Base(name); (slices.Contains(NaturalFiles, b) || b == "LICENSE") && strings.Count(name, "/") == 1 {
				return b
			}
			return ""
		},
	}
	pkgs        = []pkg{runtimePkg, speechPkg, vadPkg} // listening
	naturalPkgs = []pkg{runtimePkg, naturalPkg}        // the natural voice
)

// NaturalFiles are the natural voice's model files (in its folder, Paths.Natural).
var NaturalFiles = []string{"duration_predictor.int8.onnx", "text_encoder.int8.onnx", "vector_estimator.int8.onnx",
	"vocoder.int8.onnx", "tts.json", "unicode_indexer.bin", "voice.bin"}

// How the engine loads a speech model (Model.Kind).
const (
	KindNemoCTC        = "nemo-ctc"        // model_config.nemo_ctc: the light model
	KindNemoTransducer = "nemo-transducer" // model_config.transducer, model_type nemo_transducer
	KindWhisper        = "whisper"         // model_config.whisper, English, transcribe
)

// Model is a speech model of the catalogue (Models, PROTOCOL 49.1): config voice.model takes its ID. The light one is
// listening's own download (Install); each other one is a download of its own into its own folder (InstallModel), so
// one never overwrites another.
type Model struct {
	ID      string
	Name    string // as shown
	Kind    string // KindNemoCTC, KindNemoTransducer or KindWhisper
	Line    string // what it's good at, in one plain line (shown under its name)
	Licence string
	Memory  int64    // about how much memory it holds while loaded
	Files   []string // the files the engine loads, in its folder (Whisper: encoder, decoder, tokens)
	// Wait is how long a command waits for this model's reading before the light one's stands (PROTOCOL 49.1)
	Wait time.Duration
	// Hindi: it can read Hindi and Hindi mixed with English (a multilingual Whisper; PROTOCOL 49.15)
	Hindi   bool
	threads int32 // the engine's threads (sherpa_windows.go)
	pkg     pkg
}

// keepFiles keeps the files of an archive's one folder that are in files.
func keepFiles(files ...string) func(string) string {
	return func(name string) string {
		if b := path.Base(name); slices.Contains(files, b) && strings.Count(name, "/") == 1 {
			return b
		}
		return ""
	}
}

// Models is the catalogue. The Whispers are OpenAI's (distil-large-v3.5 is Hugging Face's distillation of large-v3),
// exported to ONNX and quantised by sherpa-onnx; each archive also holds test recordings, not kept. Whisper reads a
// 30 s window however short the clip, so it costs about as much for "Orbit, pause" as for a long question: it reads
// only finished stretches (what's said to Orbit, meetings), never the always-on paths.
var Models = []Model{
	{ID: "light", Name: "Light", Kind: KindNemoCTC, Licence: "CC-BY-4.0",
		Line:   "The quickest and smallest, and always the one listening for “Orbit”. Gets about 1 word in 6 wrong in meetings.",
		Memory: 300 << 20, Files: []string{speechModel, speechVocab}, threads: 1, pkg: speechPkg},
	{ID: "heavy", Name: "Heavy (Parakeet 0.6B)", Kind: KindNemoTransducer, Licence: "CC-BY-4.0",
		Line:   "Fast, and more careful than Light: about 1 word in 10 wrong in meetings.",
		Memory: 1100 << 20, Files: []string{"encoder.int8.onnx", "decoder.int8.onnx", "joiner.int8.onnx", "tokens.txt"},
		Wait: 1500 * time.Millisecond, threads: 1,
		pkg: pkg{
			name:   "parakeet-tdt-0.6b-v2-int8",
			url:    releases + "asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2",
			sha256: "6fc4426b54aa549a0019b8a75b8dea59164e71790a37ac56a045ad57f915f714",
			size:   482_440_461,
			// the README with the licence is kept with the model
			keep: keepFiles("encoder.int8.onnx", "decoder.int8.onnx", "joiner.int8.onnx", "tokens.txt", "README.md"),
		}},
	{ID: "whisper-distil", Name: "Whisper distil-large-v3.5", Kind: KindWhisper, Licence: "MIT",
		Line:   "Whisper made smaller for English. Answers in about a second on a fast PC, and often hears accents better.",
		Memory: 2400 << 20, Files: []string{"distil-large-v3.5-encoder.int8.onnx", "distil-large-v3.5-decoder.int8.onnx",
			"distil-large-v3.5-tokens.txt"},
		Wait: 4 * time.Second, threads: whisperThreads,
		pkg: pkg{
			name:   "whisper-distil-large-v3.5-int8",
			url:    releases + "asr-models/sherpa-onnx-whisper-distil-large-v3.5.tar.bz2",
			sha256: "ec874c7346d24ef8063e05430ede616d66d80a410360283099d0bdf659187b1d",
			size:   528_659_059,
			keep: keepFiles("distil-large-v3.5-encoder.int8.onnx", "distil-large-v3.5-decoder.int8.onnx",
				"distil-large-v3.5-tokens.txt"),
		}},
	{ID: "whisper-turbo", Name: "Whisper large-v3-turbo", Kind: KindWhisper, Licence: "MIT",
		Line:   "OpenAI’s quicker large Whisper. Answers in about a second on a fast PC, and often hears accents better.",
		Memory: 2500 << 20, Files: []string{"turbo-encoder.int8.onnx", "turbo-decoder.int8.onnx", "turbo-tokens.txt"},
		Wait: 4 * time.Second, threads: whisperThreads, Hindi: true,
		pkg: pkg{
			name:   "whisper-large-v3-turbo-int8",
			url:    releases + "asr-models/sherpa-onnx-whisper-turbo.tar.bz2",
			sha256: "b11acbbcd660b44a8e0df33724feb5aaa709cf65668f2823d59f656312544f22",
			size:   563_790_207,
			keep:   keepFiles("turbo-encoder.int8.onnx", "turbo-decoder.int8.onnx", "turbo-tokens.txt"),
		}},
	{ID: "whisper-large", Name: "Whisper large-v3", Kind: KindWhisper, Licence: "MIT",
		Line: "The most careful, and slow: several seconds for each command, and it can’t keep up with a live meeting " +
			"on the processor alone.",
		Memory: 4800 << 20, Files: []string{"large-v3-encoder.int8.onnx", "large-v3-decoder.int8.onnx", "large-v3-tokens.txt"},
		Wait: 10 * time.Second, threads: whisperThreads, Hindi: true,
		pkg: pkg{
			name:    "whisper-large-v3-int8",
			url:     releases + "asr-models/sherpa-onnx-whisper-large-v3.tar.bz2",
			sha256:  "2d0e134b3b5fc4a0533baf24a0c9d473b629aa47f030af0a165a05f461df7a03",
			size:    1_068_482_488,
			keep:    keepFiles("large-v3-encoder.int8.onnx", "large-v3-decoder.int8.onnx", "large-v3-tokens.txt"),
			largest: 1100 << 20, // its decoder is 1,008 MB, its encoder 767 MB
		}},
}

// whisperThreads: a Whisper reading on one thread takes three times as long as on four, and eight gain little.
const whisperThreads = 4

// ModelByID is the catalogue's model with that id.
func ModelByID(id string) (Model, bool) {
	i := slices.IndexFunc(Models, func(m Model) bool { return m.ID == id })
	if i < 0 {
		return Model{}, false
	}
	return Models[i], true
}

// Light: the model is listening's own (removed only with the whole of voice, Remove).
func (m Model) Light() bool { return m.pkg.name == speechPkg.name }

// Folder is where the model's files are under dir (the voice folder).
func (m Model) Folder(dir string) string { return filepath.Join(dir, m.pkg.name) }

// Installed reports whether the model (and what it needs to run) is downloaded and unpacked in dir.
func (m Model) Installed(dir string) bool {
	if m.Light() {
		return Installed(dir)
	}
	return installed(dir, []pkg{runtimePkg, m.pkg})
}

// DownloadSize is about how much installing the model fetches into dir (the runtime too, unless it's there; the
// light one: all of listening).
func (m Model) DownloadSize(dir string) int64 {
	switch {
	case m.Light():
		return DownloadSize()
	case has(dir, runtimePkg):
		return m.pkg.size
	}
	return runtimePkg.size + m.pkg.size
}

// legacy are folders of engines and runtimes Orbit used before these (never released); Install and Remove clear
// them. sherpa-onnx-2.0.3 is the runtime without speech generation.
var legacy = []string{"vosk-0.3.45", "vosk-model-small-en-us-0.15", "sherpa-onnx-2.0.3"}

const okMark = ".installed"

// Paths are the files the engine loads.
type Paths struct {
	Runtime string // folder with RuntimeDLLs
	Model   string // the speech model
	Tokens  string // its vocabulary
	VAD     string // the voice detector's model
	Natural string // folder with NaturalFiles (the natural voice)
}

// PathsIn are the engine's files under dir (the voice folder).
func PathsIn(dir string) Paths {
	sp := filepath.Join(dir, speechPkg.name)
	rt := filepath.Join(dir, runtimePkg.name)
	if PackagedRuntime != "" {
		rt = PackagedRuntime
	}
	return Paths{Runtime: rt, Model: filepath.Join(sp, speechModel),
		Tokens: filepath.Join(sp, speechVocab), VAD: filepath.Join(dir, vadPkg.name, vadPkg.file),
		Natural: filepath.Join(dir, naturalPkg.name)}
}

// Installed reports whether everything for listening is downloaded and unpacked in dir.
func Installed(dir string) bool { return installed(dir, pkgs) }

// NaturalInstalled reports whether the natural voice (and the runtime) is downloaded and unpacked in dir.
func NaturalInstalled(dir string) bool { return installed(dir, naturalPkgs) }

// othersInstalled reports whether a model of the catalogue other than the light one and except is in dir (it needs
// the runtime).
func othersInstalled(dir, except string) bool {
	return slices.ContainsFunc(Models, func(m Model) bool { return !m.Light() && m.ID != except && has(dir, m.pkg) })
}

func installed(dir string, list []pkg) bool {
	for _, p := range list {
		if !has(dir, p) {
			return false
		}
	}
	return true
}

func has(dir string, p pkg) bool {
	if p.name == runtimePkg.name && PackagedRuntime != "" {
		return true // it came with the package
	}
	_, err := os.Stat(filepath.Join(dir, p.name, okMark))
	return err == nil
}

// DownloadSize is about how much Install fetches.
func DownloadSize() int64 { return size(pkgs) }

// NaturalDownloadSize is about how much InstallNatural fetches into dir (the runtime too, unless it's there).
func NaturalDownloadSize(dir string) int64 {
	if has(dir, runtimePkg) {
		return naturalPkg.size
	}
	return size(naturalPkgs)
}

func size(list []pkg) int64 {
	var n int64
	for _, p := range list {
		if p.name == runtimePkg.name && PackagedRuntime != "" {
			continue // it came with the package: nothing to fetch
		}
		n += p.size
	}
	return n
}

// Install downloads what's missing for listening into dir, checks each file's SHA-256 and unpacks it. progress gets
// the bytes downloaded so far and the total. Safe to call again after a failure: nothing half-done is kept.
func Install(ctx context.Context, dir string, client *http.Client, progress func(done, total int64)) error {
	return install(ctx, dir, client, pkgs, progress)
}

// InstallNatural is Install for the natural voice: the runtime if it's missing, and the voice. The listening models
// are neither fetched nor touched.
func InstallNatural(ctx context.Context, dir string, client *http.Client, progress func(done, total int64)) error {
	return install(ctx, dir, client, naturalPkgs, progress)
}

// InstallModel is Install for a model of the catalogue other than the light one: the runtime if it's missing, and the
// model, into its own folder. Listening's models and the other models are neither fetched nor touched.
func InstallModel(ctx context.Context, dir, id string, client *http.Client, progress func(done, total int64)) error {
	m, ok := ModelByID(id)
	if !ok || m.Light() {
		return fmt.Errorf("no speech model %q to download on its own", id)
	}
	return install(ctx, dir, client, []pkg{runtimePkg, m.pkg}, progress)
}

func install(ctx context.Context, dir string, client *http.Client, list []pkg, progress func(done, total int64)) error {
	if err := os.MkdirAll(dir, 0o700); err != nil { // only this user: the runtime is code Orbit loads
		return err
	}
	for _, l := range legacy {
		os.RemoveAll(filepath.Join(dir, l))
	}
	total := size(list)
	var base int64
	for _, p := range list {
		dest := filepath.Join(dir, p.name)
		if has(dir, p) {
			base += size([]pkg{p})
			continue
		}
		b := base
		file, err := fetch(ctx, client, p, filepath.Join(dir, p.name+".download"), func(n int64) {
			if progress != nil {
				progress(b+n, total)
			}
		})
		if err != nil {
			return fmt.Errorf("download %s: %w", p.name, err)
		}
		err = unpack(file, dest, p)
		os.Remove(file)
		if err != nil {
			return fmt.Errorf("unpack %s: %w", p.name, err)
		}
		base += p.size
	}
	if progress != nil {
		progress(total, total)
	}
	return nil
}

// fetch downloads p to file and checks its hash.
func fetch(ctx context.Context, client *http.Client, p pkg, file string, progress func(int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Orbit")
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("server answered %s", res.Status)
	}
	f, err := os.Create(file)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	limit := 2 * p.size
	n, err := io.Copy(io.MultiWriter(f, h), &countReader{r: io.LimitReader(res.Body, limit+1), on: progress})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	switch {
	case err != nil:
	case n > limit:
		err = errors.New("the file is larger than expected")
	case hex.EncodeToString(h.Sum(nil)) != p.sha256:
		err = errors.New("the file isn't the expected one (SHA-256 differs)")
	}
	if err != nil {
		os.Remove(file)
		return "", err
	}
	return file, nil
}

type countReader struct {
	r  io.Reader
	n  int64
	on func(int64)
}

func (c *countReader) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	if n > 0 && c.on != nil {
		c.on(c.n)
	}
	return n, err
}

// unpack puts p's files (the kept ones of the .tar.bz2 file, or the file itself) into dest, replaced as a whole,
// and marks it installed.
func unpack(file, dest string, p pkg) error {
	tmp := dest + ".tmp"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(tmp)
		}
	}()
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	count := 0
	if p.keep == nil {
		if err := extract(f, filepath.Join(tmp, p.file), p.largest); err != nil {
			return err
		}
		count++
	} else {
		tr := tar.NewReader(bzip2.NewReader(bufio.NewReaderSize(f, 1<<20)))
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if h.Typeflag != tar.TypeReg {
				continue
			}
			rel := p.keep(path.Clean(strings.ReplaceAll(h.Name, `\`, "/")))
			if rel == "" {
				continue
			}
			if rel != path.Base(rel) || rel == "." || rel == ".." {
				return fmt.Errorf("bad path in archive: %q", h.Name)
			}
			if err := extract(tr, filepath.Join(tmp, rel), p.largest); err != nil {
				return err
			}
			count++
		}
	}
	if count == 0 {
		return errors.New("nothing to unpack")
	}
	if err := os.WriteFile(filepath.Join(tmp, okMark), nil, 0o644); err != nil {
		return err
	}
	os.RemoveAll(dest)
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	ok = true
	clearQuarantine(dest)
	return nil
}

// maxFile caps one unpacked file unless its package sets its own (the heavy model's encoder is 622 MB).
const maxFile = 700 << 20

func extract(r io.Reader, out string, largest int64) error {
	if largest == 0 {
		largest = maxFile
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, largest+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > largest {
		err = errors.New("a file in the archive is larger than expected")
	}
	return err
}

// Remove deletes the listening models, and the runtime unless the natural voice or another speech model still needs it.
func Remove(dir string) error {
	errs := remove(dir, pkgs, NaturalInstalled(dir) || othersInstalled(dir, ""))
	for _, l := range legacy {
		errs = append(errs, os.RemoveAll(filepath.Join(dir, l)))
	}
	return errors.Join(errs...)
}

// RemoveNatural deletes the natural voice, and the runtime unless listening or a speech model still needs it.
func RemoveNatural(dir string) error {
	return errors.Join(remove(dir, naturalPkgs, Installed(dir) || othersInstalled(dir, ""))...)
}

// RemoveModel deletes a model of the catalogue other than the light one (that one goes with Remove), and the runtime
// unless listening, the natural voice or another model still needs it. The other models are left as they are.
func RemoveModel(dir, id string) error {
	m, ok := ModelByID(id)
	if !ok || m.Light() {
		return fmt.Errorf("no speech model %q to delete on its own", id)
	}
	keep := Installed(dir) || NaturalInstalled(dir) || othersInstalled(dir, id)
	return errors.Join(remove(dir, []pkg{runtimePkg, m.pkg}, keep)...)
}

func remove(dir string, list []pkg, keepRuntime bool) []error {
	var errs []error
	for _, p := range list {
		if p.name != runtimePkg.name || !keepRuntime {
			errs = append(errs, os.RemoveAll(filepath.Join(dir, p.name)))
		}
	}
	return errs
}
