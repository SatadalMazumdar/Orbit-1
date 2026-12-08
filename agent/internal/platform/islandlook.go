// SPDX-License-Identifier: GPL-3.0-or-later

package platform

// The island's look as the settings offer it (GET /api/island/look, docs/SYNC.md 2f): each choice's values with
// their names, and the data its small previews and the live preview are drawn from — the same sizes, layouts and
// colours the islands draw with (islanddesign.go), so the dashboard hard-codes none of them.

// islandChoice is one value of a choice: its id, name and a line about it.
type islandChoice struct{ id, name, desc string }

var (
	islandRestNames = []islandChoice{
		{RestNotch, "Notch", "A black tab hanging from the top edge."},
		{RestPill, "Pill", "A floating capsule that shows what plays."},
		{RestLine, "Line", "A thin short line."},
		{RestHidden, "Hidden", "Nothing until there is news."},
	}
	islandPlayerNames = []islandChoice{
		{PlayerCompact, "Compact", "One row: art, title and artist, controls at the right."},
		{PlayerCard, "Card", "Art at the left, a progress line with times, controls under it."},
		{PlayerWide, "Wide", "Low and wide, with a thin progress line along the bottom."},
		{PlayerCover, "Cover", "The album art fills the left; the rest sits on its colour."},
	}
	islandShortcutPlaces = []islandChoice{
		{"in", "In the island", "A row under what plays."},
		{"beside", "Beside it", "Their own pill next to the island."},
		{"off", "Off", "No shortcuts on the island."},
	}
	islandShortcutStyleNames = []islandChoice{
		{ShortcutIcons, "Icons", "Round buttons."},
		{ShortcutTiles, "Tiles", "Rounded squares with their names."},
	}
	islandBackgroundNames = []islandChoice{
		{BgArt, "Follows the music", "Tinted by the album art."},
		{BgDark, "Dark", "Always dark."},
		{BgLight, "Light", "Always light."},
		{BgSystem, "Same as system", "Dark or light like your PC."},
		{BgGlass, "See-through", "Your desktop shows faintly behind it."},
	}
	islandOutlineNames = []islandChoice{
		{OutlineNone, "None", "No line around it."},
		{OutlineThin, "Thin line", "A hairline a shade off the island."},
		{OutlineAccent, "Accent ring", "A ring in the accent colour."},
		{OutlineGlow, "Glow", "A soft glow of the accent colour."},
	}
	islandCornerNames = []islandChoice{
		{CornersRound, "Round", "Rounded corners."},
		{CornersSoft, "Soft", "Small rounded corners."},
		{CornersSquare, "Square", "Nearly square corners."},
	}
)

// LookOption is one value of a choice as GET /api/island/look gives it.
type LookOption struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Desc    string `json:"desc"`
	Preview any    `json:"preview,omitempty"`
}

// RestPreview is a rest shape's bar (logical px): its size, with text, its edge, colour and margin.
type RestPreview struct {
	W      int32  `json:"w"`
	H      int32  `json:"h"`
	TextH  int32  `json:"textH"`
	Hang   bool   `json:"hang"`
	Margin int32  `json:"margin"`
	Color  uint32 `json:"color"` // 0 = the neutral grey
	Shows  bool   `json:"shows"` // false: nothing shows at rest
	Text   bool   `json:"text"`  // it shows what plays
}

// PlayerPreview is a player layout at each island.width (logical px): the open island's width and the media
// part's pieces, with something playing that has ⏮ and ⏭.
type PlayerPreview struct {
	Widths map[string]PlayerAt `json:"widths"`
}

// PlayerAt is a player layout at one width.
type PlayerAt struct {
	W int32      `json:"w"`
	G playerGeom `json:"g"`
}

// BodyPreview is a background's colours with a sample album art: the body's gradient, the text, the quieter text
// and the accent (Same as Orbit), on a dark system and a light one.
type BodyPreview struct {
	Dark  BodyColors `json:"dark"`
	Light BodyColors `json:"light"`
	Alpha float64    `json:"alpha"` // the body's opacity (1 = solid)
}

// BodyColors are one theme's colours (0xRRGGBB).
type BodyColors struct {
	Body0  uint32 `json:"body0"`
	Body1  uint32 `json:"body1"`
	Text   uint32 `json:"text"`
	Sub    uint32 `json:"sub"`
	Accent uint32 `json:"accent"`
}

// OutlinePreview is an outline: its kind, width and glow.
type OutlinePreview struct {
	Edge  string  `json:"edge"`
	W     int32   `json:"w"`
	Glow  float64 `json:"glow"`
	Shade float64 `json:"shade"` // the drop shadow's strength (1 = the usual)
}

// CornerPreview is a corner style: the open island's radius and the bar's ends (share of half its height).
type CornerPreview struct {
	Rad   int32   `json:"rad"`
	Round float64 `json:"round"`
}

// ShortcutPreview is a shortcut style: a button or tile's size and corners, and the row's height in the island.
type ShortcutPreview struct {
	W    int32 `json:"w"`
	H    int32 `json:"h"`
	Rad  int32 `json:"rad"`
	RowH int32 `json:"rowH"`
	Name bool  `json:"name"` // the name shows under it
}

// LookChoices is GET /api/island/look's "choices": every choice, its values in order with their previews' data.
type LookChoices struct {
	Rest          []LookOption `json:"rest"`
	Player        []LookOption `json:"player"`
	ShortcutsAt   []LookOption `json:"shortcutsAt"`
	ShortcutStyle []LookOption `json:"shortcutStyle"`
	Background    []LookOption `json:"background"`
	Outline       []LookOption `json:"outline"`
	Corners       []LookOption `json:"corners"`
	Openings      []string     `json:"openings"`
	Widths        []string     `json:"widths"`
	SampleArt     uint32       `json:"sampleArt"` // the album art's colour the background previews are tinted with
}

// lookSampleArt is the colour the previews' sample album art is (a deep violet).
const lookSampleArt = 0x7C3AED

// IslandLookChoices are the choices with their previews' data.
func IslandLookChoices() LookChoices {
	opts := func(cs []islandChoice, prev func(id string) any) []LookOption {
		out := make([]LookOption, len(cs))
		for i, c := range cs {
			out[i] = LookOption{ID: c.id, Name: c.name, Desc: c.desc}
			if prev != nil {
				out[i].Preview = prev(c.id)
			}
		}
		return out
	}
	look := func(f func(l *IslandLook)) islandStyle {
		l := DefaultIslandLook
		f(&l)
		return composeIsland(l)
	}
	c := LookChoices{Openings: Openings, Widths: IslandWidths, SampleArt: lookSampleArt}
	c.Rest = opts(islandRestNames, func(id string) any {
		st := look(func(l *IslandLook) { l.Rest = id })
		return RestPreview{W: st.BarW, H: st.BarH, TextH: st.TextH, Hang: st.Hang, Margin: st.Margin, Color: st.BarColor,
			Shows: id != RestHidden, Text: st.BarText}
	})
	c.Player = opts(islandPlayerNames, func(id string) any {
		st := look(func(l *IslandLook) { l.Player = id })
		p := PlayerPreview{Widths: map[string]PlayerAt{}}
		for _, w := range IslandWidths {
			ow := st.openW(w, false)
			p.Widths[w] = PlayerAt{W: ow, G: playerLayout(id, ow, true, true, true, false)}
		}
		return p
	})
	c.ShortcutsAt = opts(islandShortcutPlaces, nil)
	c.ShortcutStyle = opts(islandShortcutStyleNames, func(id string) any {
		if id == ShortcutTiles {
			return ShortcutPreview{W: scTileW, H: scTileH, Rad: scTileRad, RowH: scTileRowH, Name: true}
		}
		return ShortcutPreview{W: 34, H: 34, Rad: 17, RowH: 44}
	})
	c.Background = opts(islandBackgroundNames, func(id string) any {
		st := look(func(l *IslandLook) { l.Background = id })
		colors := func(system bool) BodyColors {
			dark := st.dark(system)
			base, fg, acc := uint32(0xFFFFFF), uint32(0x09090B), uint32(0x6366F1)
			if dark {
				base, fg, acc = 0x17171A, 0xFAFAFA, 0x818CF8
			}
			b0, b1, a := st.islandBody(dark, base, acc, lookSampleArt, true, true, 0)
			return BodyColors{Body0: b0, Body1: b1, Text: fg, Sub: mix(fg, mix(b0, b1, 0.5), 0.4), Accent: a}
		}
		alpha := st.Alpha
		if alpha <= 0 {
			alpha = 1
		}
		return BodyPreview{Dark: colors(true), Light: colors(false), Alpha: alpha}
	})
	c.Outline = opts(islandOutlineNames, func(id string) any {
		st := look(func(l *IslandLook) { l.Outline = id })
		return OutlinePreview{Edge: st.Edge, W: max(st.EdgeW, 1), Glow: st.Glow, Shade: st.Shadow}
	})
	c.Corners = opts(islandCornerNames, func(id string) any {
		st := look(func(l *IslandLook) { l.Corners = id })
		return CornerPreview{Rad: st.Rad, Round: st.Round}
	})
	return c
}
