// Package cropart draws a farming game's crop art for kiln cropset: each crop's growth stages from seed through sprout and growing to ripe, a withered frame and the soil tiles under them, packed into a TexturePacker atlas, with the crop kinds as NSGo Game's farming.CropKind in JSON and Go.
package cropart

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
)

// Limits of the options.
const (
	MaxGrowing = 6
	MinSize    = 16
	MaxSize    = 128
	MaxScale   = 8
)

// Soil states in the order the atlas holds them.
var SoilStates = []string{"tilled", "watered", "untilled"}

// Options say what Build draws.
type Options struct {
	// Crops are built-in crop IDs, in the order to draw them.
	Crops []string
	// Growing is how many growing stages lie between sprout and ripe.
	Growing int
	// Size is the frame's side in art pixels and Scale how many times each is enlarged.
	Size, Scale int
	Style       Style
	// Days overrides every crop's days per stage when above 0.
	Days int
	Seed uint64
}

// Frame is one drawn frame.
type Frame struct {
	Name  string
	Image *image.NRGBA
	// Crop and Stage say which crop and farming.Crop.Stage the frame shows; Stage is -1 for a withered frame and Crop is empty for soil.
	Crop  string
	Stage int
	// PivotY is where the plant meets the ground, as a fraction of the frame's height.
	PivotY float64
}

// Kind is one crop's farming data: ID, Stages and DaysPerStage are farming.CropKind's fields under its own Go names, since CropKind has no JSON tags, so the object decodes straight into one.
type Kind struct {
	ID           string
	Stages       int
	DaysPerStage int
	// Frames are the atlas frames by farming.Crop.Stage, seed first and ripe last.
	Frames   []string `json:"frames"`
	Withered string   `json:"withered"`
	Produce  string   `json:"produce"`
}

// Set is the drawn art.
type Set struct {
	Frames []Frame
	Kinds  []Kind
	// Cell is a frame's side in image pixels.
	Cell int
}

// StageNames are the frame suffixes of a crop with growing stages between sprout and ripe, by farming.Crop.Stage.
func StageNames(growing int) []string {
	names := []string{"seed", "sprout"}
	for i := range growing {
		names = append(names, fmt.Sprintf("growing%d", i+1))
	}
	return append(names, "ripe")
}

// Validate checks the options.
func (o Options) Validate() error {
	switch {
	case len(o.Crops) == 0:
		return fmt.Errorf("no crops to draw")
	case o.Growing < 1 || o.Growing > MaxGrowing:
		return fmt.Errorf("growing stages must be 1 to %d, got %d", MaxGrowing, o.Growing)
	case o.Size < MinSize || o.Size > MaxSize || o.Size%4 != 0:
		return fmt.Errorf("size must be a multiple of 4 from %d to %d pixels, got %d", MinSize, MaxSize, o.Size)
	case o.Scale < 1 || o.Scale > MaxScale:
		return fmt.Errorf("scale must be 1 to %d, got %d", MaxScale, o.Scale)
	case !slices.Contains(Styles, o.Style):
		return fmt.Errorf("style must be pixel or flat, got %q", o.Style)
	case o.Days < 0:
		return fmt.Errorf("days per stage must be 0 (each crop's own) or more, got %d", o.Days)
	}
	for i, id := range o.Crops {
		if _, ok := CropByID(id); !ok {
			return fmt.Errorf("unknown crop %q; the built-in crops are %v", id, CropIDs())
		}
		if slices.Contains(o.Crops[:i], id) {
			return fmt.Errorf("crop %q is listed twice", id)
		}
	}
	return nil
}

// splitmix is a small deterministic generator for the seed's jitter.
func splitmix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

func unit(x uint64) float64 { return float64(splitmix(x)>>11) / (1 << 53) }

// Build draws every crop's stages and the soil tiles.
func Build(o Options) (*Set, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	s := &Set{Cell: o.Size * o.Scale}
	names := StageNames(o.Growing)
	last := len(names) - 1
	for ci, id := range o.Crops {
		c, _ := CropByID(id)
		var jit [16]float64
		for i := range jit {
			jit[i] = unit(o.Seed*0x100+uint64(ci)*0x10+uint64(i))*2 - 1
		}
		k := Kind{ID: c.ID, Stages: len(names), DaysPerStage: c.Days, Withered: c.ID + "_withered", Produce: c.Produce}
		if o.Days > 0 {
			k.DaysPerStage = o.Days
		}
		for st, name := range names {
			kind := stageGrowing
			switch {
			case st == last:
				kind = stageRipe
			case st == last-1 && st >= 2:
				kind = stageBloom
			}
			s.add(o, c, jit, st, float64(st)/float64(last), kind, c.ID+"_"+name)
			k.Frames = append(k.Frames, c.ID+"_"+name)
		}
		s.add(o, c, jit, -1, 1, stageWithered, k.Withered)
		s.Kinds = append(s.Kinds, k)
	}
	for _, st := range SoilStates {
		s.Frames = append(s.Frames, Frame{Name: "soil_" + st, Image: enlarge(soil(st, o.Size, o.Seed), o.Scale), Stage: -1, PivotY: 0.5})
	}
	return s, nil
}

func (s *Set) add(o Options, c Crop, jit [16]float64, stage int, g float64, kind stageKind, name string) {
	p := &plant{withered: kind == stageWithered, leaf: c.leaf, produce: c.produce, jit: jit}
	p.prims = append(p.prims, ellipse(pt{0.5, 0.875}, 0.24, 0.07, 0, soilDark))
	if g == 0 {
		for i, x := range []float64{-0.1, 0, 0.1} {
			p.prims = append(p.prims, ellipse(pt{0.5 + x + jit[i]*0.02, 0.86 + 0.012*math.Abs(x)/0.1}, 0.026, 0.018, 0.4*float64(i-1), seedColor))
		}
	} else {
		c.grow(p, g, kind)
	}
	n := o.Size
	if o.Style == StyleFlat {
		n = o.Size * o.Scale
	}
	img := rasterize(p.prims, n, o.Style)
	if o.Style == StylePixel {
		img = enlarge(img, o.Scale)
	}
	s.Frames = append(s.Frames, Frame{Name: name, Image: img, Crop: c.ID, Stage: stage, PivotY: 0.875})
}

// Image returns the frame named name.
func (s *Set) Image(name string) (*image.NRGBA, bool) {
	for _, f := range s.Frames {
		if f.Name == name {
			return f.Image, true
		}
	}
	return nil, false
}

// sheetPad is the gutter between frames.
const sheetPad = 2

// Sheet packs the frames into a grid columns wide (one row a crop by default) and returns it with its TexturePacker atlas, whose image is name.
func (s *Set) Sheet(name string, columns int) (*image.NRGBA, []byte, error) {
	n := len(s.Frames)
	cols := columns
	if cols <= 0 {
		cols = len(SoilStates)
		if len(s.Kinds) > 0 {
			cols = len(s.Kinds[0].Frames) + 1
		}
	}
	cols = min(cols, n)
	rows := (n + cols - 1) / cols
	stride := s.Cell + sheetPad
	w, h := cols*stride-sheetPad, rows*stride-sheetPad
	if w > 8192 || h > 8192 {
		return nil, nil, fmt.Errorf("a sheet of %d frames of %d pixels is %dx%d, beyond 8192 a side; lower -size or -scale, or raise -columns", n, s.Cell, w, h)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	at := &spritesheet.Atlas{
		Version: 1, Image: name, Width: w, Height: h, CellWidth: s.Cell, CellHeight: s.Cell,
		Directions: 1, FramesPerDir: n, Ortho: true,
	}
	for i, f := range s.Frames {
		x, y := (i%cols)*stride, (i/cols)*stride
		draw.Draw(sheet, image.Rect(x, y, x+s.Cell, y+s.Cell), f.Image, image.Point{}, draw.Src)
		at.Frames = append(at.Frames, spritesheet.Frame{
			Name: f.Name, Direction: spritesheet.DirectionName(0, 1), Frame: i + 1,
			X: x, Y: y, W: s.Cell, H: s.Cell, PivotX: 0.5, PivotY: f.PivotY,
		})
	}
	data, err := spritesheet.Encode(at, spritesheet.FormatTexturePacker)
	if err != nil {
		return nil, nil, err
	}
	return sheet, append(data, '\n'), nil
}
