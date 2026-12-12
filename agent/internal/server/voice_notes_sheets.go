// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bufio"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path"
	"path/filepath"
	"time"
)

// Contact sheets of a meeting's screenshots, for its notes (PROTOCOL 49.9). Claude reading 123 screenshots one Read
// at a time runs out of time, so before it is asked Orbit puts them on sheets: one JPEG of up to notesSheetMax
// screenshots, 4 across and up to 3 down, each with its time and file name burned in under it ("[12:34] 0007.jpg").
// Claude looks at the sheets and reads a single screenshot full size only for its detail. A screenshot almost the same
// as the last one put on a sheet (the same slide for five minutes) is left off; its file and the notes' link to it
// stay. The sheets are made in a folder of Orbit's data folder Claude Code can read (the copy, or one of their own,
// voice_notes_copy.go), never in the meeting's folder, and deleted with it when the notes are done.
//
// The notes' run limit grows with the meeting: notesRunBase, and a minute more for every 10 minutes recorded or every
// 2 sheets, whichever is more, at most notesRunMost.

const (
	notesSheetMax  = 10  // screenshots on a sheet
	notesSheetCols = 4   // across (3 rows of 4, the last with 2: about 1640×815, Claude reads it as it is)
	notesTileW     = 400 // a screenshot's box on a sheet (16:9; a picture of another shape is fitted in it)
	notesTileH     = 225
	notesSheetGap  = 8
	notesSheetsDir = "sheets"
	notesListAll   = 40 // more screenshots than this: the question lists only the ones on the sheets

	// a label's letters: the 5×9 font below, 3 pixels a dot
	notesFontScale = 3
	notesLabelPad  = 4
	notesLabelH    = 9*notesFontScale + 2*notesLabelPad

	// Two screenshots are alike when, both made 192×108 and grey (a dot is 10 px of a 1920 px wide shot), at most
	// notesAlikeMost of those dots differ by more than notesAlikeStep (of 255). JPEG noise averages out in a dot; a
	// pointer that moved (two places of 2 by 3 dots), a blinking caret or a clock change a few; a new line of text,
	// another title (a 12-letter title 27 px high changes 34) or another slide change dozens to thousands, and are
	// kept. A changed word or two in small text can pass for alike: almost the same. A strip of moving video tiles
	// changes more than 16, so a slide next to live video is kept each time (more sheets, nothing lost).
	notesThumbW    = 192
	notesThumbH    = 108
	notesAlikeStep = 24
	notesAlikeMost = 16
)

// The notes' run limit (variables for tests).
var (
	notesRunBase = 3 * time.Minute
	notesRunMost = 12 * time.Minute
	notesRunStep = time.Minute
	notesSlack   = 20 * time.Second // the net past the limit (claudecode stops the run at the limit itself)
)

// notesLimit is how long Claude may take for the notes of a recording this long with this many contact sheets: 3 min,
// and a minute for every 10 minutes recorded or every 2 sheets, whichever is more; at most 12 min.
func notesLimit(length time.Duration, sheets int) time.Duration {
	more := max(int(length/(10*time.Minute)), sheets/2)
	return min(notesRunBase+time.Duration(more)*notesRunStep, notesRunMost)
}

// notesLimitAbout is notesLimit before the sheets are made: as many as the screenshots could fill.
func notesLimitAbout(d recDone) time.Duration {
	return notesLimit(d.length(), (len(d.shots)+notesSheetMax-1)/notesSheetMax)
}

// notesSheet is one contact sheet: its file (as Orbit sees it) and the times of its first and last screenshot.
type notesSheet struct {
	file     string
	from, to int
}

// notesSheets are a meeting's contact sheets.
type notesSheets struct {
	list  []notesSheet
	kept  []recShot // the screenshots on them, and any that couldn't be read (listed all the same)
	alike int       // left off: almost the same as the one before
	bad   int       // couldn't be read as a picture
	del   func()    // deletes them (nil: nothing to delete)
}

// done deletes the sheets (the notes are done, or failed).
func (s notesSheets) done() {
	if s.del != nil {
		s.del()
	}
}

// notesMakeSheets puts d's screenshots (in the folder at) on contact sheets in the new folder dir.
func notesMakeSheets(d *recDone, at, dir string) (notesSheets, error) {
	var out notesSheets
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return out, err
	}
	var last []uint8 // the last screenshot put on a sheet, small and grey
	var tiles []*image.RGBA
	var on []recShot
	flush := func() error {
		if len(tiles) == 0 {
			return nil
		}
		f := filepath.Join(dir, fmt.Sprintf("sheet-%02d.jpg", len(out.list)+1))
		if err := notesWriteSheet(f, tiles); err != nil {
			return err
		}
		out.list = append(out.list, notesSheet{file: f, from: on[0].at, to: on[len(on)-1].at})
		tiles, on = tiles[:0], on[:0]
		return nil
	}
	for _, s := range d.shots {
		img, err := notesReadShot(filepath.Join(at, filepath.FromSlash(s.name)))
		if err != nil {
			out.bad++
			out.kept = append(out.kept, s)
			continue
		}
		th := notesThumb(img)
		if last != nil && notesAlike(last, th) {
			out.alike++
			continue
		}
		last = th
		out.kept = append(out.kept, s)
		tiles = append(tiles, notesTile(img, "["+d.stamp(s.at)+"] "+path.Base(s.name)))
		on = append(on, s)
		if len(tiles) == notesSheetMax {
			if err := flush(); err != nil {
				return out, err
			}
		}
	}
	return out, flush()
}

// notesReadShot reads a screenshot as RGBA.
func notesReadShot(file string) (*image.RGBA, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := jpeg.Decode(bufio.NewReader(f))
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return nil, fmt.Errorf("an empty picture")
	}
	img := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)
	return img, nil
}

// notesScale draws src scaled into the rectangle r of dst, each dot the average of the dots it covers.
func notesScale(dst *image.RGBA, r image.Rectangle, src *image.RGBA) {
	sw, sh, dw, dh := src.Rect.Dx(), src.Rect.Dy(), r.Dx(), r.Dy()
	for dy := 0; dy < dh; dy++ {
		y0 := dy * sh / dh
		y1 := max(y0+1, (dy+1)*sh/dh)
		for dx := 0; dx < dw; dx++ {
			x0 := dx * sw / dw
			x1 := max(x0+1, (dx+1)*sw/dw)
			var sr, sg, sb, n int
			for y := y0; y < y1; y++ {
				row := src.Pix[y*src.Stride+x0*4 : y*src.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					sr += int(row[i])
					sg += int(row[i+1])
					sb += int(row[i+2])
				}
				n += x1 - x0
			}
			o := dst.PixOffset(r.Min.X+dx, r.Min.Y+dy)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(sr/n), uint8(sg/n), uint8(sb/n), 255
		}
	}
}

// notesThumb is a screenshot made 192×108 and grey, to compare.
func notesThumb(img *image.RGBA) []uint8 {
	small := image.NewRGBA(image.Rect(0, 0, notesThumbW, notesThumbH))
	notesScale(small, small.Rect, img)
	out := make([]uint8, notesThumbW*notesThumbH)
	for i := range out {
		p := small.Pix[i*4 : i*4+3]
		out[i] = uint8((299*int(p[0]) + 587*int(p[1]) + 114*int(p[2])) / 1000)
	}
	return out
}

// notesAlike reports whether two screenshots (notesThumb) are almost the same.
func notesAlike(a, b []uint8) bool {
	n := 0
	for i := range a {
		if d := int(a[i]) - int(b[i]); d > notesAlikeStep || d < -notesAlikeStep {
			n++
		}
	}
	return n <= notesAlikeMost
}

var (
	notesSheetBg = color.RGBA{0xf2, 0xf2, 0xf2, 0xff}
	notesTileBg  = color.RGBA{0x22, 0x22, 0x22, 0xff}
	notesLabelBg = color.RGBA{0x10, 0x10, 0x10, 0xff}
	notesLabelFg = color.RGBA{0xff, 0xff, 0xff, 0xff}
)

// notesTile is a screenshot fitted in its box, with label written under it.
func notesTile(img *image.RGBA, label string) *image.RGBA {
	t := image.NewRGBA(image.Rect(0, 0, notesTileW, notesTileH+notesLabelH))
	draw.Draw(t, image.Rect(0, 0, notesTileW, notesTileH), &image.Uniform{notesTileBg}, image.Point{}, draw.Src)
	draw.Draw(t, image.Rect(0, notesTileH, notesTileW, notesTileH+notesLabelH), &image.Uniform{notesLabelBg}, image.Point{}, draw.Src)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	fw, fh := notesTileW, h*notesTileW/w
	if fh > notesTileH {
		fw, fh = w*notesTileH/h, notesTileH
	}
	fw, fh = max(fw, 1), max(fh, 1)
	x, y := (notesTileW-fw)/2, (notesTileH-fh)/2
	notesScale(t, image.Rect(x, y, x+fw, y+fh), img)
	notesText(t, notesLabelPad+2, notesTileH+notesLabelPad, notesFit(label, (notesTileW-2*notesLabelPad)/(6*notesFontScale)))
	return t
}

// notesFit shortens s to n letters, keeping its start (the time) and its end (the file's name).
func notesFit(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	h := (n - 1) / 2
	return string(r[:h]) + "…" + string(r[len(r)-(n-1-h):])
}

// notesWriteSheet writes tiles as one JPEG sheet: notesSheetCols across.
func notesWriteSheet(file string, tiles []*image.RGBA) error {
	cols := min(len(tiles), notesSheetCols)
	rows := (len(tiles) + cols - 1) / cols
	tw, th := notesTileW+notesSheetGap, notesTileH+notesLabelH+notesSheetGap
	sheet := image.NewRGBA(image.Rect(0, 0, notesSheetGap+cols*tw, notesSheetGap+rows*th))
	draw.Draw(sheet, sheet.Rect, &image.Uniform{notesSheetBg}, image.Point{}, draw.Src)
	for i, t := range tiles {
		at := image.Pt(notesSheetGap+i%cols*tw, notesSheetGap+i/cols*th)
		draw.Draw(sheet, t.Rect.Add(at), t, image.Point{}, draw.Src)
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	err = jpeg.Encode(w, sheet, &jpeg.Options{Quality: 85})
	if err == nil {
		err = w.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// notesText writes s at x, y (its top left) in the label's font.
func notesText(img *image.RGBA, x, y int, s string) {
	for _, r := range s {
		g, ok := notesFont[r]
		if !ok {
			g = notesFont['?']
		}
		for gy, row := range g {
			for gx, c := range row {
				if c != '#' {
					continue
				}
				for dy := range notesFontScale {
					for dx := range notesFontScale {
						px, py := x+gx*notesFontScale+dx, y+gy*notesFontScale+dy
						if image.Pt(px, py).In(img.Rect) {
							img.SetRGBA(px, py, notesLabelFg)
						}
					}
				}
			}
		}
		x += 6 * notesFontScale
	}
}

// notesFont is a 5×9 font for the labels: capitals and digits in the top 7 rows, small letters' tails in the last 2.
var notesFont = func() map[rune][9]string {
	caps := map[rune][7]string{
		'0':  {".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
		'1':  {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
		'2':  {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
		'3':  {"#####", "...#.", "..#..", "...#.", "....#", "#...#", ".###."},
		'4':  {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
		'5':  {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
		'6':  {"..##.", ".#...", "#....", "####.", "#...#", "#...#", ".###."},
		'7':  {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
		'8':  {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
		'9':  {".###.", "#...#", "#...#", ".####", "....#", "...#.", ".##.."},
		'A':  {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
		'B':  {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
		'C':  {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
		'D':  {"###..", "#..#.", "#...#", "#...#", "#...#", "#..#.", "###.."},
		'E':  {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
		'F':  {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
		'G':  {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".####"},
		'H':  {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
		'I':  {".###.", "..#..", "..#..", "..#..", "..#..", "..#..", ".###."},
		'J':  {"..###", "...#.", "...#.", "...#.", "...#.", "#..#.", ".##.."},
		'K':  {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
		'L':  {"#....", "#....", "#....", "#....", "#....", "#....", "#####"},
		'M':  {"#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"},
		'N':  {"#...#", "#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#"},
		'O':  {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
		'P':  {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
		'Q':  {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
		'R':  {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
		'S':  {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
		'T':  {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
		'U':  {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
		'V':  {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
		'W':  {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "#.#.#", ".#.#."},
		'X':  {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
		'Y':  {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
		'Z':  {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
		' ':  {".....", ".....", ".....", ".....", ".....", ".....", "....."},
		'.':  {".....", ".....", ".....", ".....", ".....", ".##..", ".##.."},
		':':  {".....", ".##..", ".##..", ".....", ".##..", ".##..", "....."},
		'[':  {".###.", ".#...", ".#...", ".#...", ".#...", ".#...", ".###."},
		']':  {".###.", "...#.", "...#.", "...#.", "...#.", "...#.", ".###."},
		'(':  {"...#.", "..#..", ".#...", ".#...", ".#...", "..#..", "...#."},
		')':  {".#...", "..#..", "...#.", "...#.", "...#.", "..#..", ".#..."},
		'-':  {".....", ".....", ".....", "#####", ".....", ".....", "....."},
		'+':  {".....", "..#..", "..#..", "#####", "..#..", "..#..", "....."},
		'=':  {".....", ".....", "#####", ".....", "#####", ".....", "....."},
		'#':  {".#.#.", ".#.#.", "#####", ".#.#.", "#####", ".#.#.", ".#.#."},
		'!':  {"..#..", "..#..", "..#..", "..#..", "..#..", ".....", "..#.."},
		'?':  {".###.", "#...#", "....#", "...#.", "..#..", ".....", "..#.."},
		'&':  {".##..", "#..#.", "#.#..", ".#...", "#.#.#", "#..#.", ".##.#"},
		'~':  {".....", ".....", ".#...", "#.#.#", "...#.", ".....", "....."},
		'\'': {"..#..", "..#..", ".#...", ".....", ".....", ".....", "....."},
		'…':  {".....", ".....", ".....", ".....", ".....", ".....", "#.#.#"},
	}
	small := map[rune][9]string{
		'a': {".....", ".....", ".###.", "....#", ".####", "#...#", ".####", ".....", "....."},
		'b': {"#....", "#....", "####.", "#...#", "#...#", "#...#", "####.", ".....", "....."},
		'c': {".....", ".....", ".###.", "#....", "#....", "#...#", ".###.", ".....", "....."},
		'd': {"....#", "....#", ".####", "#...#", "#...#", "#...#", ".####", ".....", "....."},
		'e': {".....", ".....", ".###.", "#...#", "#####", "#....", ".###.", ".....", "....."},
		'f': {"..##.", ".#..#", ".#...", "###..", ".#...", ".#...", ".#...", ".....", "....."},
		'g': {".....", ".....", ".####", "#...#", "#...#", "#...#", ".####", "....#", ".###."},
		'h': {"#....", "#....", "#.##.", "##..#", "#...#", "#...#", "#...#", ".....", "....."},
		'i': {"..#..", ".....", ".##..", "..#..", "..#..", "..#..", ".###.", ".....", "....."},
		'j': {"...#.", ".....", "..##.", "...#.", "...#.", "...#.", "...#.", "#..#.", ".##.."},
		'k': {"#....", "#....", "#..#.", "#.#..", "##...", "#.#..", "#..#.", ".....", "....."},
		'l': {".##..", "..#..", "..#..", "..#..", "..#..", "..#..", ".###.", ".....", "....."},
		'm': {".....", ".....", "##.#.", "#.#.#", "#.#.#", "#.#.#", "#.#.#", ".....", "....."},
		'n': {".....", ".....", "#.##.", "##..#", "#...#", "#...#", "#...#", ".....", "....."},
		'o': {".....", ".....", ".###.", "#...#", "#...#", "#...#", ".###.", ".....", "....."},
		'p': {".....", ".....", "####.", "#...#", "#...#", "#...#", "####.", "#....", "#...."},
		'q': {".....", ".....", ".####", "#...#", "#...#", "#...#", ".####", "....#", "....#"},
		'r': {".....", ".....", "#.##.", "##..#", "#....", "#....", "#....", ".....", "....."},
		's': {".....", ".....", ".####", "#....", ".###.", "....#", "####.", ".....", "....."},
		't': {".#...", ".#...", "###..", ".#...", ".#...", ".#..#", "..##.", ".....", "....."},
		'u': {".....", ".....", "#...#", "#...#", "#...#", "#..##", ".##.#", ".....", "....."},
		'v': {".....", ".....", "#...#", "#...#", "#...#", ".#.#.", "..#..", ".....", "....."},
		'w': {".....", ".....", "#...#", "#...#", "#.#.#", "#.#.#", ".#.#.", ".....", "....."},
		'x': {".....", ".....", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", ".....", "....."},
		'y': {".....", ".....", "#...#", "#...#", "#...#", "#...#", ".####", "....#", ".###."},
		'z': {".....", ".....", "#####", "...#.", "..#..", ".#...", "#####", ".....", "....."},
		'_': {".....", ".....", ".....", ".....", ".....", ".....", ".....", "#####", "....."},
		',': {".....", ".....", ".....", ".....", ".....", ".##..", ".##..", "..#..", ".#..."},
	}
	for r, g := range caps {
		small[r] = [9]string{g[0], g[1], g[2], g[3], g[4], g[5], g[6], ".....", "....."}
	}
	return small
}()
