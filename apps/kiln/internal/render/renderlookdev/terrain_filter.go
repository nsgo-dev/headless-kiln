package renderlookdev

import (
	"bytes"
	"crypto/sha256"
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Derive gradients inside the triangle to keep tile edges, cropped frames and occlusion boundaries independent of neighbouring pixels.
type terrainFootprint struct {
	dx, dy     math3d.Vec2
	ndcX, ndcY math3d.Vec3
}

func (t *FpTri) gradients(uv math3d.Vec2, w0, w1, w2 float32) (math3d.Vec2, math3d.Vec2, float32, float32) {
	den := w0*t.InvW0 + w1*t.InvW1 + w2*t.InvW2
	if den <= 1e-12 {
		return math3d.Vec2{}, math3d.Vec2{}, 0, 0
	}
	derivative := func(a, b float32) (math3d.Vec2, float32) {
		a, b = a/t.Area, b/t.Area
		c := -a - b
		x, y, z := a*t.InvW0, b*t.InvW1, c*t.InvW2
		return math3d.Vec2{
			X: (x*(t.U0-uv.X) + y*(t.U1-uv.X) + z*(t.U2-uv.X)) / den,
			Y: (x*(t.V0-uv.Y) + y*(t.V1-uv.Y) + z*(t.V2-uv.Y)) / den,
		}, a*(t.Z0-t.Z2) + b*(t.Z1-t.Z2)
	}
	dx, zx := derivative(t.Y1-t.Y2, t.Y2-t.Y0)
	dy, zy := derivative(t.X2-t.X1, t.X0-t.X2)
	return dx, dy, zx, zy
}

func (t *FpTri) TerrainFootprint(uv math3d.Vec2, w0, w1, w2, fw, fh float32) terrainFootprint {
	dx, dy, zx, zy := t.gradients(uv, w0, w1, w2)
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
	u, v          gpu.AddressMode
	encoded       bool
	srgb          bool
	pixels        [32]byte
}

func (c *TerrainTextureCache) Begin() {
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
	t, _ := c.filtered(base, mode, mode, srgb, nil)
	return t
}

func (c *TerrainTextureCache) filtered(base *texsample.Sampler, u, v gpu.AddressMode, srgb bool, encoded []byte) (*terrainTexture, error) {
	if base == nil {
		return nil, nil
	}
	var key terrainTextureKey
	if c != nil {
		pixels := base.Pixels
		if encoded != nil {
			pixels = encoded
		}
		key = terrainTextureKey{base.Width, base.Height, u, v, encoded != nil, srgb, sha256.Sum256(pixels)}
		if t := c.current[key]; t != nil {
			return t, nil
		}
		if t := c.previous[key]; t != nil {
			c.current[key] = t
			return t, nil
		}
		// A caller may repaint the image in place between frames.
		if encoded == nil {
			base.Pixels = bytes.Clone(base.Pixels)
		}
	}
	t := &terrainTexture{base: base, srgb: srgb}
	if encoded != nil {
		// Preserve authored levels and surface decode errors before tile workers start.
		_, levels, err := ktx2.DecodeHeader(encoded)
		if err != nil {
			return nil, err
		}
		t.levels = []*texsample.Sampler{base}
		for i := 1; i < len(levels); i++ {
			img, err := ktx2.DecodeRGBA(encoded, i)
			if err != nil {
				return nil, err
			}
			t.levels = append(t.levels, texsample.FromImage(img, u, v, false))
		}
	}
	if c != nil {
		c.current[key] = t
	}
	return t, nil
}

type PreviewAlbedo struct {
	base     *texsample.Sampler
	filtered *terrainTexture
}

func (c *TerrainTextureCache) Albedo(tex *scenemodel.Texture, depthOnly bool) (*PreviewAlbedo, error) {
	base, err := texsample.New(tex)
	if err != nil || base == nil {
		return nil, err
	}
	a := &PreviewAlbedo{base: base}
	s := tex.Sampler
	if depthOnly || !tex.Mipmaps || s.MinFilter != gpu.FilterLinear || s.MagFilter != gpu.FilterLinear || s.MipmapFilter != gpu.FilterLinear {
		return a, nil
	}
	var encoded []byte
	if tex.Image == nil && tex.KTX2 != nil {
		encoded = tex.KTX2.Bytes
	}
	a.filtered, err = c.filtered(base, s.AddressU, s.AddressV, true, encoded)
	return a, err
}

func (t *terrainTexture) buildLevels() {
	if len(t.levels) > 0 {
		return
	}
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
func (t *terrainTexture) Sample(u, v float64, dx, dy math3d.Vec2) [4]float64 {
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
