package mediatexspecaa

import (
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// SpecularAALevel is how much ApplySpecularAA raised the roughness of one mip level, in [0, 1] units.
type SpecularAALevel struct {
	Level int     `json:"level"`
	Mean  float64 `json:"mean"`
	Max   float64 `json:"max"`
}

// ApplySpecularAA raises the roughness channel of every mip level after the first by the variance of normal's unit normals over the footprint each of its texels covers in UV space, the box mip 0 of normal maps onto it. Mip 0 and the other channels stay as they are, and a texel whose footprint is flat keeps its byte exactly. The normal map is tangent space with X and Y in red and green; its green convention (OpenGL or DirectX) does not matter, since flipping one axis of every normal leaves the length of their average as it was.
func ApplySpecularAA(mips []*image.NRGBA, normal image.Image, opts mediacore.SpecularAAOptions) ([]SpecularAALevel, error) {
	if opts.Channel < 0 || opts.Channel > 3 {
		return nil, fmt.Errorf("media: specular AA channel must be 0 to 3, got %d", opts.Channel)
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength < 0 {
		return nil, fmt.Errorf("media: specular AA strength must be a non-negative number, got %v", opts.Strength)
	}
	scale := opts.NormalScale
	if scale == 0 {
		scale = 1
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, fmt.Errorf("media: specular AA normal scale must be a number, got %v", opts.NormalScale)
	}
	if normal == nil {
		return nil, fmt.Errorf("media: specular AA needs a normal map")
	}
	nb := normal.Bounds()
	if nb.Dx() <= 0 || nb.Dy() <= 0 {
		return nil, fmt.Errorf("media: normal map has empty bounds %dx%d", nb.Dx(), nb.Dy())
	}
	src := mediacore.TmipDecodeBuffer(mediacore.TmipCloneNRGBA(normal), false, true)
	if scale != 1 {
		for i := 0; i < len(src.Pix); i += 4 {
			src.Pix[i] *= scale
			src.Pix[i+1] *= scale
		}
	}
	// Quantised texels are not unit length; normalising them first keeps a flat map at zero variance.
	mediacore.TmipRenormalizeNormals(src)

	k := 2 * opts.Strength
	var levels []SpecularAALevel
	for lvl := 1; lvl < len(mips); lvl++ {
		m := mips[lvl]
		w, h := m.Bounds().Dx(), m.Bounds().Dy()
		avg := mediacore.TmipDownsample(src, w, h, "box", opts.Wrap)
		stat := SpecularAALevel{Level: lvl}
		var sum float64
		for y := range h {
			for x := range w {
				o := (y*w + x) * 4
				nx, ny, nz := avg.Pix[o], avg.Pix[o+1], avg.Pix[o+2]
				v := SpecularAAVariance(math.Sqrt(nx*nx + ny*ny + nz*nz))
				if v == 0 {
					continue
				}
				p := m.PixOffset(m.Rect.Min.X+x, m.Rect.Min.Y+y) + opts.Channel
				old := m.Pix[p]
				if opts.Smoothness {
					old = 255 - old
				}
				b := mediacore.TmipClampByte(SpecularAARoughness(float64(old)/255, v, k))
				d := (float64(b) - float64(old)) / 255
				sum += d
				stat.Max = max(stat.Max, d)
				if opts.Smoothness {
					b = 255 - b
				}
				m.Pix[p] = b
			}
		}
		stat.Mean = sum / float64(w*h)
		levels = append(levels, stat)
	}
	return levels, nil
}

// SpecularAAVariance is Toksvig's variance σ² = (1 − l) / l for the length l of an average of unit normals. Lengths within 1e-6 of 1 count as flat and give 0, and a length of 0 (normals that cancel) gives +Inf.
func SpecularAAVariance(l float64) float64 {
	l = min(l, 1)
	if l >= 1-1e-6 {
		return 0
	}
	if l <= 0 {
		return math.Inf(1)
	}
	return (1 - l) / l
}

// SpecularAARoughness raises perceptual roughness r by variance v in the GGX α² domain: α = r², α'² = min(1, α² + k·v), returning √α'.
func SpecularAARoughness(r, v, k float64) float64 {
	if k == 0 || v == 0 {
		return r
	}
	a2 := r * r * r * r
	a2 = min(1, a2+k*v)
	return math.Sqrt(math.Sqrt(a2))
}
