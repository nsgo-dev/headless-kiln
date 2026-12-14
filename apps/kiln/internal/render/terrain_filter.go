package render

import (
	"bytes"
	"crypto/sha256"
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/texsample"
)

// Derive gradients inside the triangle to keep tile edges, cropped frames and occlusion boundaries independent of neighbouring pixels.
type terrainFootprint struct {
	dx, dy     math3d.Vec2
	ndcX, ndcY math3d.Vec3
}

func (t *fpTri) terrainFootprint(uv math3d.Vec2, w0, w1, w2, fw, fh float32) terrainFootprint {
	den := w0*t.invW0 + w1*t.invW1 + w2*t.invW2
	if den <= 1e-12 {
		return terrainFootprint{}
	}
	derivative := func(a, b float32) (math3d.Vec2, float32) {
		a, b = a/t.area, b/t.area
		c := -a - b
		x, y, z := a*t.invW0, b*t.invW1, c*t.invW2
		return math3d.Vec2{
			X: (x*(t.u0-uv.X) + y*(t.u1-uv.X) + z*(t.u2-uv.X)) / den,
			Y: (x*(t.v0-uv.Y) + y*(t.v1-uv.Y) + z*(t.v2-uv.Y)) / den,
		}, a*(t.z0-t.z2) + b*(t.z1-t.z2)
	}
	dx, zx := derivative(t.y1-t.y2, t.y2-t.y0)
	dy, zy := derivative(t.x2-t.x1, t.x0-t.x2)
	return terrainFootprint{dx, dy, math3d.Vec3{X: 2 / fw, Z: zx}, math3d.Vec3{Y: -2 / fh, Z: zy}}
}

type terrainTexture struct {
	base   *texsample.Sampler
	srgb   bool
	once   sync.Once
	levels []*texsample.Sampler
}

// TerrainTextureCache reuses a single previous frame's texture levels across sequential renders. It must not be shared between simultaneous frames.
type TerrainTextureCache struct {
	previous, current map[terrainTextureKey]*terrainTexture
}

type terrainTextureKey struct {
	width, height int
	mode          gpu.AddressMode
	srgb          bool
	pixels        [32]byte
}

func (c *TerrainTextureCache) begin() {
	if c != nil {
		c.previous, c.current = c.current, c.previous
		if c.current == nil {
			c.current = make(map[terrainTextureKey]*terrainTexture)
		} else {
			clear(c.current)
		}
	}
}

func (c *TerrainTextureCache) texture(img image.Image, mode gpu.AddressMode, srgb bool) *terrainTexture {
	base := texsample.FromImage(img, mode, mode, false)
	if base == nil {
		return nil
	}
	if c == nil {
		return &terrainTexture{base: base, srgb: srgb}
	}
	key := terrainTextureKey{base.Width, base.Height, mode, srgb, sha256.Sum256(base.Pixels)}
	if t := c.current[key]; t != nil {
		return t
	}
	t := c.previous[key]
	if t == nil {
		// The caller may repaint a splat map in place between frames.
		base.Pixels = bytes.Clone(base.Pixels)
		t = &terrainTexture{base: base, srgb: srgb}
	}
	c.current[key] = t
	return t
}

func (t *terrainTexture) buildLevels() {
	s := t.base
	img := &image.NRGBA{Pix: s.Pixels, Stride: s.Width * 4, Rect: image.Rect(0, 0, s.Width, s.Height)}
	t.levels = []*texsample.Sampler{s}
	for _, m := range ktx2.GenerateMipmaps(img, t.srgb)[1:] {
		level := *s
		level.Width, level.Height, level.Pixels = m.Rect.Dx(), m.Rect.Dy(), m.Pix
		t.levels = append(t.levels, &level)
	}
}

// Use trilinear filtering and up to four taps along the longer screen-space derivative for grazing angles.
func (t *terrainTexture) sample(u, v float64, dx, dy math3d.Vec2) [4]float64 {
	size := func(d math3d.Vec2) float64 {
		x, y := float64(d.X)*float64(t.base.Width), float64(d.Y)*float64(t.base.Height)
		return x*x + y*y
	}
	major, minor := size(dx), size(dy)
	if minor > major {
		major, minor = minor, major
		dx = dy
	}
	if math.IsNaN(major) || math.IsInf(major, 0) || math.IsNaN(minor) || major <= 1 || t.base.Width == 1 && t.base.Height == 1 {
		return t.base.Sample(u, v, t.srgb)
	}
	t.once.Do(t.buildLevels)
	major = math.Sqrt(major)
	width := max(1, math.Sqrt(minor), major/4)
	lod := min(math.Log2(width), float64(len(t.levels)-1))
	lo := int(lod)
	if lo == len(t.levels)-1 {
		return t.levels[lo].Sample(u, v, t.srgb)
	}
	blend := lod - float64(lo)
	taps := int(math.Ceil(major / width))
	var result [4]float64
	for i := range taps {
		f := (float64(i)+.5)/float64(taps) - .5
		x, y := u+f*float64(dx.X), v+f*float64(dx.Y)
		a := t.levels[lo].Sample(x, y, t.srgb)
		if blend > 0 {
			b := t.levels[lo+1].Sample(x, y, t.srgb)
			for k := range a {
				a[k] += (b[k] - a[k]) * blend
			}
		}
		for k := range a {
			result[k] += a[k] / float64(taps)
		}
	}
	return result
}
