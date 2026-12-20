package match3art

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"

	xdraw "golang.org/x/image/draw"

	"github.com/nsgo-dev/nsgo-game/pkg/match3"
)

// SampleLevel is an 8x8 level of the colours that shows a set off: a seeded fill with one of each special, a bring-down item, a row of jelly and every foreground blocker at more than one stage.
func SampleLevel(colors []Color, seed uint64) match3.Level {
	const n = 8
	names := make([]string, len(colors))
	for i, c := range colors {
		names[i] = c.Name
	}
	grid := make([][]string, n)
	for y := range grid {
		grid[y] = strings.Fields(strings.Repeat("? ", n))
	}
	grid[0][4] = "item"
	grid[1][1] = names[0] + ":" + string(match3.SpecialLineH)
	grid[2][6] = names[1%len(names)] + ":" + string(match3.SpecialLineV)
	grid[5][3] = names[2%len(names)] + ":" + string(match3.SpecialArea)
	grid[4][5] = "special:" + string(match3.SpecialColor)
	blockers := []match3.BlockerDoc{
		{X: 3, Y: 2, Kind: match3.BlockerCrate, HP: 1}, {X: 4, Y: 2, Kind: match3.BlockerCrate, HP: 3},
		{X: 0, Y: 3, Kind: match3.BlockerIce, HP: 1}, {X: 7, Y: 3, Kind: match3.BlockerIce, HP: 2},
		{X: 2, Y: 4, Kind: match3.BlockerChain, HP: 1}, {X: 5, Y: 6, Kind: match3.BlockerChain, HP: 2},
	}
	for x := range n {
		blockers = append(blockers, match3.BlockerDoc{X: x, Y: n - 1, Kind: match3.BlockerJelly, HP: 1 + x%2})
	}
	grid[2][3], grid[2][4] = ".", "."
	layout := make([]string, n)
	for y, row := range grid {
		layout[y] = strings.Join(row, " ")
	}
	return match3.Level{
		Version: match3.FormatVersion, Name: "matchset sample", Width: n, Height: n, Colors: names, Seed: seed, Moves: 20,
		Layout: layout, Blockers: blockers, Goals: []match3.GoalDoc{{Kind: match3.GoalClearJelly}},
	}
}

// Preview colours.
var (
	previewBack  = color.NRGBA{0x15, 0x18, 0x21, 0xff}
	previewTileA = color.NRGBA{0x2a, 0x31, 0x42, 0xff}
	previewTileB = color.NRGBA{0x32, 0x3a, 0x4e, 0xff}
)

// Preview draws board with the set's frames at cell pixels a cell, half a cell of margin around it: tiles in a checker, holes left dark, jelly under the pieces, ice and chains over them and crates in their place. When hint is set, the two pieces of the board's hint (Board.Hint) are drawn at the height of their hint pulse. It returns the pieces it had no frame for, such as a special a level names that match3's default rules do not define.
func Preview(b *match3.Board, s *Set, cell int, hint bool) (*image.NRGBA, []string, error) {
	if cell < 4 {
		return nil, nil, fmt.Errorf("a preview cell is at least 4 pixels, got %d", cell)
	}
	m := cell / 2
	w, h := b.Width()*cell+2*m, b.Height()*cell+2*m
	if w > 8192 || h > 8192 {
		return nil, nil, fmt.Errorf("a %dx%d board at %d pixels a cell is %dx%d, beyond 8192 a side", b.Width(), b.Height(), cell, w, h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(previewBack), image.Point{}, draw.Src)
	hinted := map[match3.Point]bool{}
	if hint {
		if mv, ok := b.Hint(); ok {
			hinted[mv.A], hinted[mv.B] = true, true
		}
	}
	var missing []string
	put := func(name string, x, y int) {
		src, ok := s.Image(name)
		if !ok {
			if !slices.Contains(missing, name) {
				missing = append(missing, name)
			}
			return
		}
		r := image.Rect(m+x*cell, m+y*cell, m+(x+1)*cell, m+(y+1)*cell)
		if src.Rect.Dx() == cell {
			draw.Draw(img, r, src, image.Point{}, draw.Over)
			return
		}
		xdraw.CatmullRom.Scale(img, r, src, src.Rect, draw.Over, nil)
	}
	for y := range b.Height() {
		for x := range b.Width() {
			p := match3.Point{X: x, Y: y}
			c := b.CellAt(p)
			if c.Hole {
				continue
			}
			tile := previewTileA
			if (x+y)%2 == 1 {
				tile = previewTileB
			}
			draw.Draw(img, image.Rect(m+x*cell, m+y*cell, m+(x+1)*cell, m+(y+1)*cell), image.NewUniform(tile), image.Point{}, draw.Src)
			if c.Jelly > 0 {
				put(s.BlockerName(match3.BlockerJelly, c.Jelly), x, y)
			}
			if c.Blocker.Kind == match3.BlockerCrate {
				put(s.BlockerName(c.Blocker.Kind, c.Blocker.HP), x, y)
				continue
			}
			if name := s.PieceName(c.Piece); name != "" {
				if hinted[p] && len(s.Animations) > 0 {
					if a, ok := s.animation(name + ":hint"); ok {
						name = s.Frames[(a.From+a.To+1)/2].Name
					}
				}
				put(name, x, y)
			}
			if c.Blocker.Kind != match3.BlockerNone {
				put(s.BlockerName(c.Blocker.Kind, c.Blocker.HP), x, y)
			}
		}
	}
	return img, missing, nil
}

func (s *Set) animation(name string) (Animation, bool) {
	for _, a := range s.Animations {
		if a.Name == name {
			return a, true
		}
	}
	return Animation{}, false
}
