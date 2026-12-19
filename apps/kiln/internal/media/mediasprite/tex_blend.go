package mediasprite

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexBlendMode names a Blender Mix Color or Reoriented Normal Mapping blend mode.
type TexBlendMode string

const (
	TexBlendMix       TexBlendMode = "mix"
	TexBlendMultiply  TexBlendMode = "multiply"
	TexBlendScreen    TexBlendMode = "screen"
	TexBlendOverlay   TexBlendMode = "overlay"
	TexBlendSoftLight TexBlendMode = "soft-light"
	TexBlendAdd       TexBlendMode = "add"
	TexBlendSubtract  TexBlendMode = "subtract"
	TexBlendDarken    TexBlendMode = "darken"
	TexBlendLighten   TexBlendMode = "lighten"
	TexBlendNormalRNM TexBlendMode = "normal-rnm"
)

// ParseTexBlendMode parses a texture blend mode name.
func ParseTexBlendMode(s string) (TexBlendMode, error) {
	mode := TexBlendMode(strings.ToLower(strings.TrimSpace(s)))
	switch mode {
	case TexBlendMix,
		TexBlendMultiply,
		TexBlendScreen,
		TexBlendOverlay,
		TexBlendSoftLight,
		TexBlendAdd,
		TexBlendSubtract,
		TexBlendDarken,
		TexBlendLighten,
		TexBlendNormalRNM:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want mix, multiply, screen, overlay, soft-light, add, subtract, darken, lighten or normal-rnm)", s)
	}
}

// TexBlendOptions configures BlendTextures. Zero values use defaults
// (mode=mix, factor=1.0, tileLayer=1.0) unless the corresponding *Set field is true.
type TexBlendOptions struct {
	Mode         TexBlendMode
	Factor       float64
	FactorSet    bool
	TileLayer    float64
	TileLayerSet bool
	DirectX      bool
	Mask         image.Image
}

// TexBlendReport summarizes a completed texture blend operation.
type TexBlendReport struct {
	Mode      string  `json:"mode"`
	Factor    float64 `json:"factor"`
	TileLayer float64 `json:"tileLayer"`
	HasMask   bool    `json:"hasMask"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Output    string  `json:"output,omitempty"`
}

// BlendTextures composites layer onto base using a deterministic Blender-style
// color blend mode or Reoriented Normal Mapping (RNM). The layer and optional mask
// are automatically bilinearly resampled to match base dimensions, with optional
// repeat tiling of layer via TileLayer.
func BlendTextures(base, layer image.Image, opts TexBlendOptions) (*image.NRGBA, TexBlendReport, error) {
	if base == nil {
		return nil, TexBlendReport{}, fmt.Errorf("media: base image is nil")
	}
	if layer == nil {
		return nil, TexBlendReport{}, fmt.Errorf("media: layer image is nil")
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = TexBlendMix
	} else {
		var err error
		mode, err = ParseTexBlendMode(string(mode))
		if err != nil {
			return nil, TexBlendReport{}, fmt.Errorf("media: %w", err)
		}
	}

	factor := txblResolveFloat(opts.Factor, opts.FactorSet, 1.0)
	if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
		return nil, TexBlendReport{}, fmt.Errorf("media: factor must be between 0 and 1, got %v", factor)
	}

	tileLayer := txblResolveFloat(opts.TileLayer, opts.TileLayerSet, 1.0)
	if math.IsNaN(tileLayer) || math.IsInf(tileLayer, 0) || tileLayer <= 0 {
		return nil, TexBlendReport{}, fmt.Errorf("media: tile-layer must be > 0, got %v", tileLayer)
	}

	baseNRGBA := mediatexpack.InternalToNRGBA(base)
	bw, bh := baseNRGBA.Bounds().Dx(), baseNRGBA.Bounds().Dy()
	if bw <= 0 || bh <= 0 {
		return nil, TexBlendReport{}, fmt.Errorf("media: base image is empty")
	}

	layerNRGBA := mediatexpack.InternalToNRGBA(layer)
	lw, lh := layerNRGBA.Bounds().Dx(), layerNRGBA.Bounds().Dy()
	if lw <= 0 || lh <= 0 {
		return nil, TexBlendReport{}, fmt.Errorf("media: layer image is empty")
	}

	var maskNRGBA *image.NRGBA
	if opts.Mask != nil {
		maskNRGBA = mediatexpack.InternalToNRGBA(opts.Mask)
		if maskNRGBA.Bounds().Dx() <= 0 || maskNRGBA.Bounds().Dy() <= 0 {
			return nil, TexBlendReport{}, fmt.Errorf("media: mask image is empty")
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, bw, bh))
	layerWrap := tileLayer != 1.0
	invBW := 1.0 / float64(bw)
	invBH := 1.0 / float64(bh)

	for y := range bh {
		v := (float64(y) + 0.5) * invBH
		sv := v * tileLayer
		baseRow := y * baseNRGBA.Stride
		outRow := y * out.Stride
		for x := range bw {
			u := (float64(x) + 0.5) * invBW
			su := u * tileLayer

			effFactor := factor
			if maskNRGBA != nil {
				mr, mg, mb, _ := txblSampleBilinear(maskNRGBA, u, v, false)
				effFactor = mediatexpack.Clamp01(factor * txblLuma(mr, mg, mb))
			}

			bo := baseRow + x*4
			do := outRow + x*4

			if effFactor <= 0 {
				out.Pix[do+0] = baseNRGBA.Pix[bo+0]
				out.Pix[do+1] = baseNRGBA.Pix[bo+1]
				out.Pix[do+2] = baseNRGBA.Pix[bo+2]
				if mode == TexBlendNormalRNM {
					out.Pix[do+3] = 255
				} else {
					out.Pix[do+3] = baseNRGBA.Pix[bo+3]
				}
				continue
			}

			br := float64(baseNRGBA.Pix[bo+0]) / 255.0
			bg := float64(baseNRGBA.Pix[bo+1]) / 255.0
			bb := float64(baseNRGBA.Pix[bo+2]) / 255.0
			lr, lg, lb, _ := txblSampleBilinear(layerNRGBA, su, sv, layerWrap)

			if mode == TexBlendNormalRNM {
				rr, rg, rb := txblBlendNormalRNM(br, bg, bb, lr, lg, lb, effFactor, opts.DirectX)
				out.Pix[do+0] = mediatexpack.QuantizeU8(rr)
				out.Pix[do+1] = mediatexpack.QuantizeU8(rg)
				out.Pix[do+2] = mediatexpack.QuantizeU8(rb)
				out.Pix[do+3] = 255
				continue
			}

			cr := txblBlendChannel(mode, br, lr)
			cg := txblBlendChannel(mode, bg, lg)
			cb := txblBlendChannel(mode, bb, lb)

			invF := 1.0 - effFactor
			out.Pix[do+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(br*invF + cr*effFactor))
			out.Pix[do+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(bg*invF + cg*effFactor))
			out.Pix[do+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(bb*invF + cb*effFactor))
			out.Pix[do+3] = baseNRGBA.Pix[bo+3]
		}
	}

	rep := TexBlendReport{
		Mode:      string(mode),
		Factor:    factor,
		TileLayer: tileLayer,
		HasMask:   maskNRGBA != nil,
		Width:     bw,
		Height:    bh,
	}
	return out, rep, nil
}

func txblResolveFloat(val float64, set bool, def float64) float64 {
	if set || val != 0 {
		return val
	}
	return def
}

func txblLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func txblSampleCoord(i, n int, wrap bool) int {
	if n <= 1 {
		return 0
	}
	if wrap {
		r := i % n
		if r < 0 {
			r += n
		}
		return r
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

// txblSampleBilinear samples img at normalized UV coordinates (u, v) using
// pixel-center bilinear interpolation. When wrap is true, coordinates tile periodically.
func txblSampleBilinear(img *image.NRGBA, u, v float64, wrap bool) (r, g, b, a float64) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx0 := txblSampleCoord(x0, w, wrap)
	sx1 := txblSampleCoord(x0+1, w, wrap)
	sy0 := txblSampleCoord(y0, h, wrap)
	sy1 := txblSampleCoord(y0+1, h, wrap)

	o00 := sy0*img.Stride + sx0*4
	o10 := sy0*img.Stride + sx1*4
	o01 := sy1*img.Stride + sx0*4
	o11 := sy1*img.Stride + sx1*4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r = (float64(img.Pix[o00+0])*w00 + float64(img.Pix[o10+0])*w10 + float64(img.Pix[o01+0])*w01 + float64(img.Pix[o11+0])*w11) / 255.0
	g = (float64(img.Pix[o00+1])*w00 + float64(img.Pix[o10+1])*w10 + float64(img.Pix[o01+1])*w01 + float64(img.Pix[o11+1])*w11) / 255.0
	b = (float64(img.Pix[o00+2])*w00 + float64(img.Pix[o10+2])*w10 + float64(img.Pix[o01+2])*w01 + float64(img.Pix[o11+2])*w11) / 255.0
	a = (float64(img.Pix[o00+3])*w00 + float64(img.Pix[o10+3])*w10 + float64(img.Pix[o01+3])*w01 + float64(img.Pix[o11+3])*w11) / 255.0
	return r, g, b, a
}

func txblBlendChannel(mode TexBlendMode, a, b float64) float64 {
	switch mode {
	case TexBlendMix:
		return b
	case TexBlendMultiply:
		return a * b
	case TexBlendScreen:
		return 1.0 - (1.0-a)*(1.0-b)
	case TexBlendOverlay:
		if a < 0.5 {
			return 2.0 * a * b
		}
		return 1.0 - 2.0*(1.0-a)*(1.0-b)
	case TexBlendSoftLight:
		if b <= 0.5 {
			return a - (1.0-2.0*b)*a*(1.0-a)
		}
		var d float64
		if a <= 0.25 {
			d = ((16.0*a-12.0)*a + 4.0) * a
		} else {
			d = math.Sqrt(a)
		}
		return a + (2.0*b-1.0)*(d-a)
	case TexBlendAdd:
		return mediatexpack.Clamp01(a + b)
	case TexBlendSubtract:
		return mediatexpack.Clamp01(a - b)
	case TexBlendDarken:
		return math.Min(a, b)
	case TexBlendLighten:
		return math.Max(a, b)
	default:
		return b
	}
}

func txblNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-8 {
		return 0, 0, 1
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

// txblBlendNormalRNM blends tangent-space detail normal (lr, lg, lb) onto base normal
// (br, bg, bb) using Barré-Brisebois & Hill's Reoriented Normal Mapping (RNM):
//
//	t = n1 + (0, 0, 1)
//	u = n2 * (-1, -1, 1)
//	r = normalize(t * dot(t, u) / t.z - u)
//
// When directX is true, input and output green channels use DirectX (-Y-up) polarity.
func txblBlendNormalRNM(br, bg, bb, lr, lg, lb, factor float64, directX bool) (float64, float64, float64) {
	n1x, n1y, n1z := br*2.0-1.0, bg*2.0-1.0, bb*2.0-1.0
	n2x, n2y, n2z := lr*2.0-1.0, lg*2.0-1.0, lb*2.0-1.0
	if directX {
		n1y = -n1y
		n2y = -n2y
	}
	n1x, n1y, n1z = txblNormalize3(n1x, n1y, n1z)
	n2x, n2y, n2z = txblNormalize3(n2x, n2y, n2z)

	// Scale detail normal toward flat +Z by factor before reorientation.
	if factor < 1.0 {
		n2x, n2y, n2z = txblNormalize3(n2x*factor, n2y*factor, n2z*factor+(1.0-factor))
	}

	tx, ty, tz := n1x, n1y, n1z+1.0
	ux, uy, uz := -n2x, -n2y, n2z
	if math.Abs(tz) < 1e-8 {
		tz = 1e-8
	}
	scale := (tx*ux + ty*uy + tz*uz) / tz
	rx, ry, rz := txblNormalize3(tx*scale-ux, ty*scale-uy, tz*scale-uz)

	if directX {
		ry = -ry
	}
	return mediatexpack.Clamp01(rx*0.5 + 0.5), mediatexpack.Clamp01(ry*0.5 + 0.5), mediatexpack.Clamp01(rz*0.5 + 0.5)
}
