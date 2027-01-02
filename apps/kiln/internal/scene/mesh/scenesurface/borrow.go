package scenesurface

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexheight2normal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexmagic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexnormal2height"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexsandstone"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexspecaa"
)

// borrowed is a surface drawn by the generator of a kiln gen tex kind.
type borrowed struct {
	// maps draws the colour and the relief, a nil one for a flat surface, on size texels a side.
	maps func(size int, seed int64) (colour, height *image.NRGBA, err error)
	// contrast is the power the brightness around its mean is raised to and hue how much of the difference in hue stays, both 1 as drawn.
	contrast, hue float64
	bump, rough   float64
}

// lent are the surfaces that kiln gen tex draws.
var lent = map[Surface]borrowed{
	Roof:    {maps: roof(mediatexsandstone.TexRoofModeTerracotta, mediatexsandstone.TexRoofPresetTuscanClay, 8, 6), contrast: 0.8, hue: 0.7, bump: 1.6, rough: 0.9},
	Slate:   {maps: roof(mediatexsandstone.TexRoofModeSlate, mediatexsandstone.TexRoofPresetEnglishSlate, 8, 8), contrast: 0.7, hue: 0.6, bump: 1.4, rough: 0.9},
	Thatch:  {maps: roof(mediatexsandstone.TexRoofModeThatch, mediatexsandstone.TexRoofPresetCottageThatch, 8, 6), contrast: 1, hue: 1, bump: 1.6, rough: 0.97},
	Shingle: {maps: shingle, contrast: 0.9, hue: 0.8, bump: 1.4, rough: 0.94},
	Grass:   {maps: blades(12), contrast: 0.55, hue: 0, bump: 1.6, rough: 0.95},
	Straw:   {maps: blades(7), contrast: 0.5, hue: 0, bump: 2, rough: 0.96},
	Marble:  {maps: marble, contrast: 0.6, hue: 0.8, rough: 0.9},
	Knit:    {maps: knit(mediatexmagic.TexKnitStockinette), contrast: 0.45, hue: 1, bump: 1.6, rough: 0.97},
	Wicker:  {maps: knit(mediatexmagic.TexKnitWicker), contrast: 0.7, hue: 1, bump: 2, rough: 0.85},
}

// roof draws the courses of a roof as kiln gen tex roof does, cols tiles wide and rows high.
func roof(mode mediatexsandstone.TexRoofMode, preset mediatexsandstone.TexRoofPreset, cols, rows int) func(int, int64) (*image.NRGBA, *image.NRGBA, error) {
	return func(size int, seed int64) (colour, height *image.NRGBA, err error) {
		o := mediatexsandstone.DefaultTexRoofOptions()
		o.Width, o.Height, o.Mode, o.Preset, o.Cols, o.Rows, o.Seed = size, size, mode, preset, cols, rows, seed+1
		if colour, _, err = mediatexsandstone.GenerateTexRoof(o); err != nil {
			return nil, nil, err
		}
		o.HeightMap = true
		height, _, err = mediatexsandstone.GenerateTexRoof(o)
		return colour, height, err
	}
}

func shingle(size int, seed int64) (colour, height *image.NRGBA, err error) {
	o := mediatexspecaa.DefaultTexShingleOptions()
	o.Width, o.Height, o.MossAmount, o.Seed = size, size, 0, seed+1
	m, _, err := mediatexspecaa.GenerateTexShingleSet(o)
	return m.Albedo, m.Height, err
}

// blades draws blades of grass that lie this way and that, or as dry ones the stalks of straw, scale clumps to a side.
func blades(scale int) func(int, int64) (*image.NRGBA, *image.NRGBA, error) {
	return func(size int, seed int64) (colour, height *image.NRGBA, err error) {
		o := mediatexheight2normal.DefaultTexGrassOptions()
		o.Width, o.Height, o.Scale, o.Density, o.Seed = size, size, scale, 1, seed+1
		if colour, _, err = mediatexheight2normal.GenerateTexGrass(o); err != nil {
			return nil, nil, err
		}
		o.HeightMap = true
		height, _, err = mediatexheight2normal.GenerateTexGrass(o)
		return colour, height, err
	}
}

func marble(size int, seed int64) (colour, height *image.NRGBA, err error) {
	o := mediatexnormal2height.DefaultTexMarbleOptions()
	o.Width, o.Height, o.Seed = size, size, seed+1
	colour, _, err = mediatexnormal2height.GenerateTexMarble(o)
	return colour, nil, err
}

// knit draws stitches or a basket's weave in one light colour, which the material's own multiplies.
func knit(style mediatexmagic.TexKnitStyle) func(int, int64) (*image.NRGBA, *image.NRGBA, error) {
	return func(size int, seed int64) (colour, height *image.NRGBA, err error) {
		o := mediatexmagic.DefaultTexKnitOptions()
		o.Width, o.Height, o.Style, o.Seed = size, size, style, seed+1
		o.Color1, o.Color2 = "#e6e6e6", "#e6e6e6"
		if style == mediatexmagic.TexKnitWicker {
			o.Rows, o.Cols = 8, 8
		}
		m, _, err := mediatexmagic.GenerateTexKnit(o)
		return m.Albedo, m.Height, err
	}
}

// draw returns the maps of a tile of size texels a side: the colour in near-white tones that multiply a material's own, the normal and the packed roughness.
func (b *borrowed) draw(size int, seed int64) (colour, normal, orm *image.NRGBA, err error) {
	if size == 0 {
		size = 512
	}
	colour, height, err := b.maps(size, seed)
	if err != nil {
		return nil, nil, nil, err
	}
	n := size * size
	lin := make([]vec, n)
	var mean vec
	for i := range lin {
		for k := range 3 {
			lin[i][k] = toLinear(float64(colour.Pix[4*i+k]) / 255)
			mean[k] += lin[i][k] / float64(n)
		}
	}
	light := make([]float64, n)
	for i := range lin {
		c := &lin[i]
		l := 0.0
		for k := range 3 {
			c[k] /= max(mean[k], 1e-3)
			l += c[k] / 3
		}
		to := math.Pow(max(l, 1e-4), b.contrast)
		for k := range 3 {
			c[k] = to * (1 + b.hue*(c[k]/max(l, 1e-4)-1))
		}
		light[i] = max(c[0], c[1], c[2])
	}
	// White is what all but the brightest few texels stay below.
	slices.Sort(light)
	top := light[min(n-1, n*995/1000)]
	normal, orm = image.NewNRGBA(colour.Rect), image.NewNRGBA(colour.Rect)
	to8 := func(v float64) uint8 { return uint8(math.Round(255 * min(1, max(0, v)))) }
	at := func(x, y int) float64 {
		if height == nil {
			return 0
		}
		return float64(height.Pix[4*(((y+size)%size)*size+(x+size)%size)]) / 255
	}
	steep := b.bump * float64(size) / 256 * 0.8
	for i := range lin {
		x, y := i%size, i/size
		v := unit(vec{-steep * (at(x+1, y) - at(x-1, y)), steep * (at(x, y+1) - at(x, y-1)), 1})
		for k := range 3 {
			colour.Pix[4*i+k] = to8(toSRGB(lin[i][k] / top))
			normal.Pix[4*i+k] = to8(v[k]/2 + 0.5)
		}
		copy(orm.Pix[4*i:], []uint8{255, to8(b.rough), 255, 255})
		colour.Pix[4*i+3], normal.Pix[4*i+3] = 255, 255
	}
	return colour, normal, orm, nil
}
