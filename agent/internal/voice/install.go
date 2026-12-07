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
)

// The models and their runtime are fetched once, when voice commands are first turned on, and checked against these
// hashes; nothing else is ever downloaded and recognition never goes online. The natural voice that reads Claude's
// answers (PROTOCOL 49.7) and the heavy speech model for meetings (PROTOCOL 49.8) are downloads of their own, only on
// the user's request; they share the runtime.
//
//	runtime: sherpa-onnx 2.0.3 for Windows x64 (Apache-2.0) with ONNX Runtime (MIT): two DLLs, the build with speech
//	         generation (one runtime for listening and speaking)
//	speech:  NVIDIA Parakeet TDT-CTC 110M, English, 8-bit (CC-BY-4.0), sherpa-onnx's export, ~130 MB unpacked
//	vad:     Silero VAD v5 (MIT), 2 MB
//	natural: Supertonic 3, 8-bit (model OpenRAIL-M, code MIT; Supertone Inc.), sherpa-onnx's export, ten voices,
//	         ~140 MB unpacked
//	heavy:   NVIDIA Parakeet TDT 0.6B v2, English, 8-bit (CC-BY-4.0), sherpa-onnx's export, ~660 MB unpacked
type pkg struct {
	name   string // folder under the voice folder
	url    string
	sha256 string
	size   int64 // download size (progress before the server answers; a cap at 2×)
	// keep maps a path in the archive to its name in the folder ("" = skip it); nil = the download is the file
	// itself, saved as file
	keep func(name string) string
	file string
}

const releases = "https://github.com/k2-fsa/sherpa-onnx/releases/download/"

const (
	speechModel = "model.int8.onnx"
	speechVocab = "tokens.txt"
)

var (
	runtimePkg = pkg{
		name:   "sherpa-onnx-2.0.3-tts",
		url:    releases + "v2.0.3/sherpa-onnx-v2.0.3-win-x64-shared-MT-Release-lib.tar.bz2",
		sha256: "61a0b0371b54554c65068f994c83de482e78928fa9d0b7dfb7c35a451595e7fb",
		size:   8_551_938,
		keep: func(name string) string {
			if b := path.Base(name); slices.Contains(RuntimeDLLs, b) && path.Base(path.Dir(name)) == "lib" {
				return b
			}
			return ""
		},
	}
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
	heavyPkg = pkg{
		name:   "parakeet-tdt-0.6b-v2-int8",
		url:    releases + "asr-models/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8.tar.bz2",
		sha256: "6fc4426b54aa549a0019b8a75b8dea59164e71790a37ac56a045ad57f915f714",
		size:   482_440_461,
		keep: func(name string) string { // the files of its one folder (the README with the licence kept with the model)
			if b := path.Base(name); (slices.Contains(HeavyFiles, b) || b == "README.md") && strings.Count(name, "/") == 1 {
				return b
			}
			return ""
		},
	}
	pkgs        = []pkg{runtimePkg, speechPkg, vadPkg} // listening
	naturalPkgs = []pkg{runtimePkg, naturalPkg}        // the natural voice
	heavyPkgs   = []pkg{runtimePkg, heavyPkg}          // the heavy speech model for meetings
)

// NaturalFiles are the natural voice's model files (in its folder, Paths.Natural).
var NaturalFiles = []string{"duration_predictor.int8.onnx", "text_encoder.int8.onnx", "vector_estimator.int8.onnx",
	"vocoder.int8.onnx", "tts.json", "unicode_indexer.bin", "voice.bin"}

// HeavyFiles are the heavy speech model's files (in its folder, Paths.Heavy): an offline NeMo transducer.
var HeavyFiles = []string{"encoder.int8.onnx", "decoder.int8.onnx", "joiner.int8.onnx", "tokens.txt"}

// RuntimeDLLs are the runtime's DLLs in load order (dependencies first).
var RuntimeDLLs = []string{"onnxruntime.dll", "sherpa-onnx-c-api.dll"}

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
	Heavy   string // folder with HeavyFiles (the heavy speech model for meetings)
}

// PathsIn are the engine's files under dir (the voice folder).
func PathsIn(dir string) Paths {
	sp := filepath.Join(dir, speechPkg.name)
	return Paths{Runtime: filepath.Join(dir, runtimePkg.name), Model: filepath.Join(sp, speechModel),
		Tokens: filepath.Join(sp, speechVocab), VAD: filepath.Join(dir, vadPkg.name, vadPkg.file),
		Natural: filepath.Join(dir, naturalPkg.name), Heavy: filepath.Join(dir, heavyPkg.name)}
}

// Installed reports whether everything for listening is downloaded and unpacked in dir.
func Installed(dir string) bool { return installed(dir, pkgs) }

// NaturalInstalled reports whether the natural voice (and the runtime) is downloaded and unpacked in dir.
func NaturalInstalled(dir string) bool { return installed(dir, naturalPkgs) }

// HeavyInstalled reports whether the heavy speech model (and the runtime) is downloaded and unpacked in dir.
func HeavyInstalled(dir string) bool { return installed(dir, heavyPkgs) }

func installed(dir string, list []pkg) bool {
	for _, p := range list {
		if !has(dir, p) {
			return false
		}
	}
	return true
}

func has(dir string, p pkg) bool {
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

// HeavyDownloadSize is about how much InstallHeavy fetches into dir (the runtime too, unless it's there).
func HeavyDownloadSize(dir string) int64 {
	if has(dir, runtimePkg) {
		return heavyPkg.size
	}
	return size(heavyPkgs)
}

func size(list []pkg) int64 {
	var n int64
	for _, p := range list {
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

// InstallHeavy is Install for the heavy speech model: the runtime if it's missing, and the model. The listening models
// are neither fetched nor touched.
func InstallHeavy(ctx context.Context, dir string, client *http.Client, progress func(done, total int64)) error {
	return install(ctx, dir, client, heavyPkgs, progress)
}

func install(ctx context.Context, dir string, client *http.Client, list []pkg, progress func(done, total int64)) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, l := range legacy {
		os.RemoveAll(filepath.Join(dir, l))
	}
	total := size(list)
	var base int64
	for _, p := range list {
		dest := filepath.Join(dir, p.name)
		if _, err := os.Stat(filepath.Join(dest, okMark)); err == nil {
			base += p.size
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
		if err := extract(f, filepath.Join(tmp, p.file)); err != nil {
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
			if err := extract(tr, filepath.Join(tmp, rel)); err != nil {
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
	return nil
}

// maxFile caps one unpacked file (the heavy model's encoder is 622 MB).
const maxFile = 700 << 20

func extract(r io.Reader, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxFile+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxFile {
		err = errors.New("a file in the archive is larger than expected")
	}
	return err
}

// Remove deletes the listening models, and the runtime unless the natural voice or the heavy model still needs it.
func Remove(dir string) error {
	errs := remove(dir, pkgs, NaturalInstalled(dir) || HeavyInstalled(dir))
	for _, l := range legacy {
		errs = append(errs, os.RemoveAll(filepath.Join(dir, l)))
	}
	return errors.Join(errs...)
}

// RemoveNatural deletes the natural voice, and the runtime unless listening or the heavy model still needs it.
func RemoveNatural(dir string) error {
	return errors.Join(remove(dir, naturalPkgs, Installed(dir) || HeavyInstalled(dir))...)
}

// RemoveHeavy deletes the heavy speech model, and the runtime unless listening or the natural voice still needs it.
func RemoveHeavy(dir string) error {
	return errors.Join(remove(dir, heavyPkgs, Installed(dir) || NaturalInstalled(dir))...)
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
