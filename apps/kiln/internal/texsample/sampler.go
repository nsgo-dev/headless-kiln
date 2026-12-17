// Package texsample shares the CPU base-level texture sampler across baking and previews.
package texsample

import (
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

var linear = func() [256]float32 {
	var table [256]float32
	for v := range table {
		table[v] = decode(uint8(v))
	}
	return table
}()

// Linear converts one sRGB channel to linear light before filtering.
func Linear(v uint8) float32 { return linear[v] }

func decode(v uint8) float32 {
	x := float64(v) / 255.0
	if x <= 0.04045 {
		return float32(x / 12.92)
	}
	return float32(math.Pow((x+0.055)/1.055, 2.4))
}

// Sampler holds a pre-extracted 8-bit image for fast, allocation-free sampling during baking and raster previews, with what of its sampler the renderer reads it through: how coordinates outside [0, 1] wrap on each axis, and whether magnification reads the nearest texel.
type Sampler struct {
	Width, Height int
	Pixels        []uint8 // 4 bytes per pixel (NRGBA)
	addrU, addrV  gpu.AddressMode
	nearest       bool
}

// New extracts tex's pixels, decoding a KTX2 texture's base level with NSGo Game's ktx2 package. It returns nil without an error when tex carries no image, and nil with the decode error when its KTX2 data cannot be decoded.
func New(tex *scenemodel.Texture) (*Sampler, error) {
	if tex == nil {
		return nil, nil
	}
	img := tex.Image
	if img == nil && tex.KTX2 != nil {
		dec, err := DecodeKTX2(tex.KTX2.Bytes, 0)
		if err != nil {
			return nil, err
		}
		img = dec
	}
	return FromImage(img, tex.Sampler.AddressU, tex.Sampler.AddressV, tex.Sampler.MagFilter == gpu.FilterNearest), nil
}

var uastcTables sync.Once

// DecodeKTX2 decodes level of a KTX2 container with ktx2.DecodeRGBA. NSGo Game's UASTC decoder reads its mode table without building it, which only its block transcoders do, so a UASTC image decoded before any transcode comes out as noise; transcoding one 4x4 UASTC block first builds the table. Workaround for https://github.com/nsgo-dev/nsgo-game/issues/4045.
func DecodeKTX2(data []byte, level int) (*image.NRGBA, error) {
	uastcTables.Do(func() {
		block, err := ktx2.Encode(image.NewNRGBA(image.Rect(0, 0, 4, 4)), ktx2.Options{Format: ktx2.FormatUASTC})
		if err != nil {
			return
		}
		if tex, err := ktx2.Decode(block); err == nil {
			_, _ = tex.Transcode(ktx2.FormatBC7)
		}
	})
	return ktx2.DecodeRGBA(data, level)
}

// FromImage prepares an already decoded image for concurrent texture lookups.
func FromImage(img image.Image, u, v gpu.AddressMode, nearest bool) *Sampler {
	if img == nil {
		return nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	bt := &Sampler{Width: w, Height: h, addrU: u, addrV: v, nearest: nearest}
	if nrgba, ok := img.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 && nrgba.Stride == w*4 {
		bt.Pixels = nrgba.Pix
		return bt
	}
	pix := make([]uint8, w*h*4)
	for y := range h {
		for x := range w {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			o := (y*w + x) * 4
			if a == 0 {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = 0, 0, 0, 0
			} else if a == 0xffff {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), 255
			} else {
				// Un-premultiply to straight alpha for NRGBA consistency.
				pix[o] = uint8(min((r*0xffff/a)>>8, 255))
				pix[o+1] = uint8(min((g*0xffff/a)>>8, 255))
				pix[o+2] = uint8(min((bl*0xffff/a)>>8, 255))
				pix[o+3] = uint8(a >> 8)
			}
		}
	}
	bt.Pixels = pix
	return bt
}

// texelIndex wraps texel index i on an axis n texels long by mode: repeating, mirroring every other repeat, or clamping to the edge texel.
func texelIndex(i, n int, mode gpu.AddressMode) int {
	switch mode {
	case gpu.AddressRepeat:
		i %= n
		if i < 0 {
			i += n
		}
	case gpu.AddressMirrorRepeat:
		i %= 2 * n
		if i < 0 {
			i += 2 * n
		}
		if i >= n {
			i = 2*n - 1 - i
		}
	default:
		i = min(max(i, 0), n-1)
	}
	return i
}

// Interior neighbours need no per-tap wrapping, including after repeat coordinates have been reduced to one period.
func neighbours(i, n int, mode gpu.AddressMode) (int, int) {
	if uint(i) < uint(n-1) {
		return i, i + 1
	}
	return texelIndex(i, n, mode), texelIndex(i+1, n, mode)
}

var normalized, decoded = func() ([256]float64, [256]float64) {
	var raw, rgb [256]float64
	for i := range raw {
		raw[i] = float64(i) / 255
		rgb[i] = float64(Linear(uint8(i)))
	}
	return raw, rgb
}()

// Sample samples the texture at glTF UV (u, v) as its sampler does: wrapped by its address modes, reading the nearest texel when it magnifies by nearest and else blending the four nearest.
// If srgb is true, RGB channels are decoded from sRGB to linear.
func (t *Sampler) Sample(u, v float64, srgb bool) [4]float64 {
	if t.addrU == gpu.AddressRepeat {
		u = u - math.Floor(u)
	}
	if t.addrV == gpu.AddressRepeat {
		v = v - math.Floor(v)
	}
	if t.nearest {
		return t.read(texelIndex(int(math.Floor(u*float64(t.Width))), t.Width, t.addrU), texelIndex(int(math.Floor(v*float64(t.Height))), t.Height, t.addrV), srgb)
	}
	fx := u*float64(t.Width) - 0.5
	fy := v*float64(t.Height) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	ix0, ix1 := neighbours(x0, t.Width, t.addrU)
	iy0, iy1 := neighbours(y0, t.Height, t.addrV)
	row0, row1 := iy0*t.Width, iy1*t.Width
	a, b, c, d := (row0+ix0)*4, (row0+ix1)*4, (row1+ix0)*4, (row1+ix1)*4
	p := t.Pixels
	w00, w10, w01, w11 := (1-tx)*(1-ty), tx*(1-ty), (1-tx)*ty, tx*ty
	rgb := &normalized
	if srgb {
		rgb = &decoded
	}
	// Read one channel at a time to avoid materialising four complete floating-point colours per sample.
	blend := func(k int, lut *[256]float64) float64 {
		// Round the first product before the multiply-adds, as in the four-texel loop.
		return float64(w00*lut[p[a+k]]) + w10*lut[p[b+k]] + w01*lut[p[c+k]] + w11*lut[p[d+k]]
	}
	return [4]float64{blend(0, rgb), blend(1, rgb), blend(2, rgb), blend(3, &normalized)}
}

// read returns texel (x, y), its RGB decoded from sRGB to linear when srgb is true.
func (t *Sampler) read(x, y int, srgb bool) [4]float64 {
	o := (y*t.Width + x) * 4
	r, g, b, a := t.Pixels[o], t.Pixels[o+1], t.Pixels[o+2], t.Pixels[o+3]
	if srgb {
		return [4]float64{
			float64(Linear(r)),
			float64(Linear(g)),
			float64(Linear(b)),
			float64(a) / 255.0,
		}
	}
	return [4]float64{
		float64(r) / 255.0,
		float64(g) / 255.0,
		float64(b) / 255.0,
		float64(a) / 255.0,
	}
}
