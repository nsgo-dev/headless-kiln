package mergeart

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/nsgo-game/pkg/mergegame"
)

// MaxGeneratorLevels is the most levels a chain's generator has; a generator chain, like any mergegame chain, needs at least MinTiers.
const MaxGeneratorLevels = 4

// Extras are the extra frames a set may draw: an order board's card and a crate.
var Extras = []string{"order", "crate"}

// Options say what a set holds.
type Options struct {
	Chains []Chain
	Style  Style
	// Size is a frame's width and height in pixels.
	Size int
	// GeneratorLevels are the levels of each chain's generator: 0 draws none, else MinTiers to MaxGeneratorLevels.
	GeneratorLevels int
	// Extras are the extra frames drawn, of Extras.
	Extras []string
}

// Frame kinds.
const (
	KindTier      = "tier"
	KindGenerator = "generator"
	KindExtra     = "extra"
)

// Frame is one picture of a set. Its Name is how the atlas names it and, for a tier or a generator, the mergegame tier ID: <chain>_<tier> for a chain's tier, <chain>_gen_<level> for its generator, and order or crate for an extra.
type Frame struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	// Chain is the mergegame chain of a tier or a generator: the drawn chain's ID, or <chain>_gen for a generator.
	Chain string `json:"chain,omitempty"`
	// Tier is the tier or generator level, from 1.
	Tier  int    `json:"tier,omitempty"`
	Label string `json:"label,omitempty"`
	// Value is the tier's mergegame sell value; generators sell for 0.
	Value int          `json:"value"`
	Image *image.NRGBA `json:"-"`
}

// Set is the drawn art.
type Set struct {
	Chains          []Chain
	Style           Style
	Size            int
	GeneratorLevels int
	Frames          []Frame
	byName          map[string]int
}

// Build draws the set: each chain's tiers, then each chain's generator levels, then the extras.
func Build(o Options) (*Set, error) {
	if len(o.Chains) == 0 {
		return nil, fmt.Errorf("a set has at least one chain")
	}
	if !slices.Contains(Styles, o.Style) {
		return nil, fmt.Errorf("unknown style %q", o.Style)
	}
	if o.Size < 8 {
		return nil, fmt.Errorf("frames must be at least 8 pixels, got %d", o.Size)
	}
	if g := o.GeneratorLevels; g != 0 && (g < MinTiers || g > MaxGeneratorLevels) {
		return nil, fmt.Errorf("a generator has 0 or %d to %d levels, got %d", MinTiers, MaxGeneratorLevels, g)
	}
	s := &Set{Chains: o.Chains, Style: o.Style, Size: o.Size, GeneratorLevels: o.GeneratorLevels, byName: map[string]int{}}
	add := func(f Frame) error {
		if _, dup := s.byName[f.Name]; dup {
			return fmt.Errorf("two frames would be named %q; rename a chain", f.Name)
		}
		s.byName[f.Name] = len(s.Frames)
		s.Frames = append(s.Frames, f)
		return nil
	}
	for _, c := range o.Chains {
		th, ok := themeOf(c.Theme)
		if !ok {
			return nil, fmt.Errorf("chain %q: unknown theme %q", c.ID, c.Theme)
		}
		if c.Tiers < MinTiers || c.Tiers > MaxTiers {
			return nil, fmt.Errorf("chain %q has %d tiers, not %d to %d", c.ID, c.Tiers, MinTiers, MaxTiers)
		}
		for t := 1; t <= c.Tiers; t++ {
			f := Frame{Name: TierName(c.ID, t), Kind: KindTier, Chain: c.ID, Tier: t, Label: th.Labels[t-1], Value: Value(th.Base, t), Image: drawTier(o.Size, o.Style, th, t, c.Tiers)}
			if err := add(f); err != nil {
				return nil, err
			}
		}
	}
	for _, c := range o.Chains {
		th, _ := themeOf(c.Theme)
		for k := 1; k <= o.GeneratorLevels; k++ {
			f := Frame{Name: GeneratorName(c.ID, k), Kind: KindGenerator, Chain: GeneratorChain(c.ID), Tier: k, Label: fmt.Sprintf("%s generator %d", th.Labels[0], k), Image: drawGenerator(o.Size, o.Style, th, c.Tiers, k, o.GeneratorLevels)}
			if err := add(f); err != nil {
				return nil, err
			}
		}
	}
	for _, e := range o.Extras {
		var img *image.NRGBA
		switch e {
		case "order":
			img = drawOrder(o.Size, o.Style)
		case "crate":
			img = drawCrate(o.Size, o.Style)
		default:
			return nil, fmt.Errorf("unknown extra %q", e)
		}
		if err := add(Frame{Name: e, Kind: KindExtra, Image: img}); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Image returns the frame named name.
func (s *Set) Image(name string) (*image.NRGBA, bool) {
	i, ok := s.byName[name]
	if !ok {
		return nil, false
	}
	return s.Frames[i].Image, true
}

// GeneratorOptions are what each generator level costs and holds: level k spends Energy a tap, holds k times Charges and regains one every Recharge.
type GeneratorOptions struct {
	Energy, Charges int
	Recharge        time.Duration
}

// ChainsDocument returns the mergegame chains document of the set: each drawn chain with its tiers and values, then each chain's generator chain, whose levels merge up like any tier.
func (s *Set) ChainsDocument() mergegame.Document {
	d := mergegame.Document{Version: mergegame.FormatVersion}
	gens := map[string]*mergegame.Chain{}
	var order []string
	for _, f := range s.Frames {
		if f.Kind == KindExtra {
			continue
		}
		c, ok := gens[f.Chain]
		if !ok {
			c = &mergegame.Chain{ID: f.Chain}
			gens[f.Chain] = c
			order = append(order, f.Chain)
		}
		c.Tiers = append(c.Tiers, mergegame.Tier{ID: f.Name, Value: f.Value})
	}
	for _, id := range order {
		d.Chains = append(d.Chains, *gens[id])
	}
	return d
}

// GeneratorsDocument returns the mergegame generators document of the set, false when it draws no generators: level k of a chain's generator drops the chain's tiers 1 to k (below the top tier), each half as likely as the one below it.
func (s *Set) GeneratorsDocument(o GeneratorOptions) (mergegame.Generators, bool) {
	if s.GeneratorLevels == 0 {
		return mergegame.Generators{}, false
	}
	g := mergegame.Generators{Version: mergegame.GeneratorsVersion}
	for _, c := range s.Chains {
		for k := 1; k <= s.GeneratorLevels; k++ {
			gen := mergegame.Generator{
				Item:   mergegame.Item{Chain: GeneratorChain(c.ID), Tier: GeneratorName(c.ID, k)},
				Energy: o.Energy, Charges: k * o.Charges, Recharge: o.Recharge,
			}
			top := min(k, c.Tiers-1)
			for t := 1; t <= top; t++ {
				gen.Outputs = append(gen.Outputs, mergegame.Output{Item: mergegame.Item{Chain: c.ID, Tier: TierName(c.ID, t)}, Weight: 1 << (top - t)})
			}
			g.Generators = append(g.Generators, gen)
		}
	}
	return g, true
}

// sheetPad is the transparent gutter between frames, so filtering never samples a neighbour.
const sheetPad = 2

// Sheet packs the frames into a grid of columns frames a row (a square grid when 0) and returns the sheet and its TexturePacker JSON (Hash) atlas, which names the sheet name: every frame with its rectangle and a centred pivot, which NSGo Game's sprite.LoadAtlas reads.
func (s *Set) Sheet(name string, columns int) (*image.NRGBA, []byte, error) {
	n := len(s.Frames)
	cols := columns
	if cols <= 0 {
		for cols = 1; cols*cols < n; cols++ {
		}
	}
	cols = min(cols, n)
	rows := (n + cols - 1) / cols
	stride := s.Size + sheetPad
	w, h := cols*stride-sheetPad, rows*stride-sheetPad
	if w > 8192 || h > 8192 {
		return nil, nil, fmt.Errorf("a sheet of %d frames of %d pixels is %dx%d, beyond 8192 a side; lower -size or set -columns", n, s.Size, w, h)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	at := &spritesheet.Atlas{
		Version: 1, Image: name, Width: w, Height: h, CellWidth: s.Size, CellHeight: s.Size,
		Directions: 1, FramesPerDir: n, Ortho: true,
	}
	for i, f := range s.Frames {
		x, y := (i%cols)*stride, (i/cols)*stride
		draw.Draw(sheet, image.Rect(x, y, x+s.Size, y+s.Size), f.Image, image.Point{}, draw.Src)
		at.Frames = append(at.Frames, spritesheet.Frame{
			Name: f.Name, Direction: spritesheet.DirectionName(0, 1), Frame: i + 1,
			X: x, Y: y, W: s.Size, H: s.Size, PivotX: 0.5, PivotY: 0.5,
		})
	}
	data, err := spritesheet.Encode(at, spritesheet.FormatTexturePacker)
	if err != nil {
		return nil, nil, err
	}
	return sheet, append(data, '\n'), nil
}
