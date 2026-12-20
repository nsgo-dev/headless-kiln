package mergeart

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/idle"
	"github.com/nsgo-dev/nsgo-game/pkg/mergegame"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// PreviewTaps are the taps the sample board gives each generator.
const PreviewTaps = 4

// Preview colours.
var (
	previewBack  = color.NRGBA{0x2b, 0x22, 0x1c, 0xff}
	previewTileA = color.NRGBA{0xe9, 0xdc, 0xbf, 0xff}
	previewTileB = color.NRGBA{0xdc, 0xcc, 0xaa, 0xff}
)

// SampleBoard is a board with the first level of each chain's generator in its middle row, each tapped up to PreviewTaps times in turn (fewer when its charges run out) with mergegame's Board.Tap, which picks the outputs with a random stream of seed; with the crate extra drawn its corners are locked.
func SampleBoard(s *Set, gens mergegame.Generators, seed uint64) (*mergegame.Board, error) {
	w, h := max(6, len(s.Chains)+2), 5
	b, err := mergegame.NewBoard(w, h)
	if err != nil {
		return nil, err
	}
	if _, ok := s.Image("crate"); ok {
		for _, c := range []mergegame.Cell{{X: 0, Y: 0}, {X: w - 1, Y: 0}, {X: 0, Y: h - 1}, {X: w - 1, Y: h - 1}} {
			if err := b.Lock(c); err != nil {
				return nil, err
			}
		}
	}
	type placed struct {
		at      mergegame.Cell
		gen     mergegame.Generator
		charges idle.Meter
	}
	var ps []placed
	for i, c := range s.Chains {
		it := mergegame.Item{Chain: GeneratorChain(c.ID), Tier: GeneratorName(c.ID, 1)}
		gen, ok := gens.Generator(it)
		if !ok {
			return nil, fmt.Errorf("no generator %s", it)
		}
		at := mergegame.Cell{X: (w-len(s.Chains))/2 + i, Y: h / 2}
		if err := b.Place(at, it); err != nil {
			return nil, err
		}
		ps = append(ps, placed{at: at, gen: gen, charges: gen.Meter()})
	}
	rng := random.New(seed)
	now := time.Unix(0, 0)
	energy := idle.Meter{Max: 1 << 20, ValueNow: 1 << 20}
	for range PreviewTaps {
		for i := range ps {
			p := &ps[i]
			if _, _, err := b.Tap(p.at, p.gen, &energy, &p.charges, rng, now); err != nil {
				switch {
				case errors.Is(err, mergegame.ErrBoardFull):
					return b, nil
				case errors.Is(err, mergegame.ErrNoCharge):
					continue
				}
				return nil, err
			}
		}
	}
	return b, nil
}

// Preview draws board with the set's frames, a frame a cell and half a cell of margin around it: tiles in a checker, a crate over each locked cell when the set draws one, and every item. It returns the items it had no frame for.
func Preview(b *mergegame.Board, s *Set) (*image.NRGBA, []string, error) {
	cell := s.Size
	m := cell / 2
	w, h := b.Width()*cell+2*m, b.Height()*cell+2*m
	if w > 8192 || h > 8192 {
		return nil, nil, fmt.Errorf("a %dx%d board at %d pixels a cell is %dx%d, beyond 8192 a side", b.Width(), b.Height(), cell, w, h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(previewBack), image.Point{}, draw.Src)
	var missing []string
	put := func(name string, r image.Rectangle) {
		src, ok := s.Image(name)
		if !ok {
			missing = append(missing, name)
			return
		}
		draw.Draw(img, r, src, image.Point{}, draw.Over)
	}
	for y := range b.Height() {
		for x := range b.Width() {
			r := image.Rect(m+x*cell, m+y*cell, m+(x+1)*cell, m+(y+1)*cell)
			tile := previewTileA
			if (x+y)%2 == 1 {
				tile = previewTileB
			}
			draw.Draw(img, r, image.NewUniform(tile), image.Point{}, draw.Src)
			c := mergegame.Cell{X: x, Y: y}
			if b.IsLocked(c) {
				put("crate", r)
				continue
			}
			if it := b.At(c); !it.IsZero() {
				put(it.Tier, r)
			}
		}
	}
	return img, missing, nil
}
