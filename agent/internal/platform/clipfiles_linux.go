// SPDX-License-Identifier: GPL-3.0-or-later

//go:build linux

package platform

// Files on the clipboard (PROTOCOL 20.7) on Linux: the text/uri-list target that file managers (Files/Nautilus,
// Dolphin, Thunar, Nemo) put on the clipboard when files are copied, read and written with wl-clipboard or xclip
// (clipboard_linux.go picks the tool). GNOME's x-special/gnome-copied-files is read too. xsel can't do targets, so
// with only xsel there are no clipboard files. Only file:// URIs of this host count; paths that no longer exist are
// dropped.

import (
	"os"
	"slices"
)

// ClipboardFiles lists the files on the clipboard (nil when there are none).
func ClipboardFiles() ([]string, error) {
	b := clipBackend()
	switch b {
	case "":
		return nil, errNoClipTool
	case "xsel":
		return nil, ErrUnsupported
	}
	types := clipTypes(b)
	for _, mime := range []string{"text/uri-list", "x-special/gnome-copied-files"} {
		if types != nil && !slices.Contains(types, mime) {
			continue
		}
		data, err := clipGet(b, mime)
		if err != nil || len(data) == 0 {
			continue
		}
		var out []string
		for _, p := range parseURIList(string(data)) {
			if _, err := os.Lstat(p); err == nil {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return nil, nil
}

// SetClipboardFiles puts paths on the clipboard as text/uri-list, as a file manager's Copy does.
func SetClipboardFiles(paths []string) error {
	b := clipBackend()
	switch b {
	case "":
		return errNoClipTool
	case "xsel":
		return ErrUnsupported
	}
	return clipSet(b, "text/uri-list", []byte(uriList(paths)))
}
