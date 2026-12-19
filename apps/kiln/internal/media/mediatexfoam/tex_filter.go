package mediatexfoam

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexFilterOp names a PBR texture map filter or conversion operation.
type TexFilterOp string

const (
	TexFilterHeightToNormal    TexFilterOp = "height-to-normal"
	TexFilterNormalToCurvature TexFilterOp = "normal-to-curvature"
	TexFilterNormalInvertY     TexFilterOp = "normal-invert-y"
	TexFilterAOFromHeight      TexFilterOp = "ao-from-height"
	TexFilterSeamlessBlend     TexFilterOp = "seamless-blend"
	TexFilterSharpen           TexFilterOp = "sharpen"
	TexFilterBlur              TexFilterOp = "blur"
	TexFilterRoughnessInvert   TexFilterOp = "roughness-invert"
	TexFilterDesaturate        TexFilterOp = "desaturate"
)

// ParseTexFilterOp parses a texture filter operation name.
func ParseTexFilterOp(s string) (TexFilterOp, error) {
	op := TexFilterOp(strings.ToLower(strings.TrimSpace(s)))
	switch op {
	case TexFilterHeightToNormal,
		TexFilterNormalToCurvature,
		TexFilterNormalInvertY,
		TexFilterAOFromHeight,
		TexFilterSeamlessBlend,
		TexFilterSharpen,
		TexFilterBlur,
		TexFilterRoughnessInvert,
		TexFilterDesaturate:
		return op, nil
	default:
		return "", fmt.Errorf("unknown op %q (want height-to-normal, normal-to-curvature, normal-invert-y, ao-from-height, seamless-blend, sharpen, blur, roughness-invert or desaturate)", s)
	}
}

// TexFilterOptions configures FilterTexture. Zero values use per-operation defaults
// unless the corresponding *Set field is true.
type TexFilterOptions struct {
	Op            TexFilterOp
	Strength      float64
	StrengthSet   bool
	Radius        float64
	RadiusSet     bool
	Wrap          bool
	DirectX       bool
	BlendWidth    float64
	BlendWidthSet bool
	Amount        float64
	AmountSet     bool
}

// FilterTexture applies a deterministic PBR texture post-processing or map-conversion
// operation to img and returns a new non-premultiplied RGBA image.
func FilterTexture(img image.Image, opts TexFilterOptions) (*image.NRGBA, error) {
	if img == nil {
		return nil, fmt.Errorf("media: input image is nil")
	}
	src := mediatexpack.InternalToNRGBA(img)
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("media: input image is empty")
	}

	op, err := ParseTexFilterOp(string(opts.Op))
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	switch op {
	case TexFilterHeightToNormal:
		strength := resolveFilterFloat(opts.Strength, opts.StrengthSet, 2.0)
		if err := validateNonNegative("strength", strength); err != nil {
			return nil, err
		}
		return filterHeightToNormal(src, strength, opts.Wrap, opts.DirectX), nil

	case TexFilterNormalToCurvature:
		strength := resolveFilterFloat(opts.Strength, opts.StrengthSet, 1.0)
		radius := resolveFilterFloat(opts.Radius, opts.RadiusSet, 1.0)
		if err := validateNonNegative("strength", strength); err != nil {
			return nil, err
		}
		if err := validatePositive("radius", radius); err != nil {
			return nil, err
		}
		return filterNormalToCurvature(src, strength, radius, opts.Wrap, opts.DirectX), nil

	case TexFilterNormalInvertY:
		return filterNormalInvertY(src), nil

	case TexFilterAOFromHeight:
		strength := resolveFilterFloat(opts.Strength, opts.StrengthSet, 1.0)
		radius := resolveFilterFloat(opts.Radius, opts.RadiusSet, 8.0)
		if err := validateNonNegative("strength", strength); err != nil {
			return nil, err
		}
		if err := validatePositive("radius", radius); err != nil {
			return nil, err
		}
		return filterAOFromHeight(src, radius, strength, opts.Wrap), nil

	case TexFilterSeamlessBlend:
		bw := resolveFilterFloat(opts.BlendWidth, opts.BlendWidthSet, 0.2)
		if math.IsNaN(bw) || math.IsInf(bw, 0) || bw < 0.05 || bw > 0.45 {
			return nil, fmt.Errorf("media: blend-width must be between 0.05 and 0.45, got %v", bw)
		}
		return filterSeamlessBlend(src, bw), nil

	case TexFilterSharpen:
		strength := resolveFilterFloat(opts.Strength, opts.StrengthSet, 1.0)
		radius := resolveFilterFloat(opts.Radius, opts.RadiusSet, 1.0)
		if err := validateNonNegative("strength", strength); err != nil {
			return nil, err
		}
		if err := validateNonNegative("radius", radius); err != nil {
			return nil, err
		}
		return filterSharpen(src, strength, radius, opts.Wrap), nil

	case TexFilterBlur:
		radius := resolveFilterFloat(opts.Radius, opts.RadiusSet, 2.0)
		if err := validateNonNegative("radius", radius); err != nil {
			return nil, err
		}
		return filterGaussianBlur(src, radius, opts.Wrap), nil

	case TexFilterRoughnessInvert:
		return filterRoughnessInvert(src), nil

	case TexFilterDesaturate:
		amount := resolveFilterFloat(opts.Amount, opts.AmountSet, 1.0)
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 || amount > 1 {
			return nil, fmt.Errorf("media: amount must be between 0 and 1, got %v", amount)
		}
		return filterDesaturate(src, amount), nil

	default:
		return nil, fmt.Errorf("media: unsupported op %q", op)
	}
}

func resolveFilterFloat(val float64, set bool, def float64) float64 {
	if set || val != 0 {
		return val
	}
	return def
}

func validateNonNegative(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return fmt.Errorf("media: %s must be >= 0, got %v", name, v)
	}
	return nil
}

func validatePositive(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fmt.Errorf("media: %s must be > 0, got %v", name, v)
	}
	return nil
}

func sampleCoord(i, n int, wrap bool) int {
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

func lumaRec709(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func extractHeightField(src *image.NRGBA) []float64 {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	hf := make([]float64, w*h)
	for y := range h {
		rowOff := y * src.Stride
		dstOff := y * w
		for x := range w {
			o := rowOff + x*4
			r := float64(src.Pix[o+0]) / 255.0
			g := float64(src.Pix[o+1]) / 255.0
			b := float64(src.Pix[o+2]) / 255.0
			hf[dstOff+x] = lumaRec709(r, g, b)
		}
	}
	return hf
}

// filterHeightToNormal derives a tangent-space normal map from a heightfield using
// a 3x3 Scharr gradient operator. Default convention is OpenGL (+Y up); directX
// flips Y to DirectX (-Y up).
func filterHeightToNormal(src *image.NRGBA, strength float64, wrap, directX bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	hf := extractHeightField(src)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	at := func(x, y int) float64 {
		return hf[sampleCoord(y, h, wrap)*w+sampleCoord(x, w, wrap)]
	}

	for y := range h {
		rowOff := y * out.Stride
		for x := range w {
			tl := at(x-1, y-1)
			tc := at(x, y-1)
			tr := at(x+1, y-1)
			ml := at(x-1, y)
			mr := at(x+1, y)
			bl := at(x-1, y+1)
			bc := at(x, y+1)
			br := at(x+1, y+1)

			// Scharr 3x3 normalized so a unit ramp h(x)=x produces gradient 1.0.
			dx := (3*tr + 10*mr + 3*br - (3*tl + 10*ml + 3*bl)) / 32.0
			dyImg := (3*bl + 10*bc + 3*br - (3*tl + 10*tc + 3*tr)) / 32.0

			// OpenGL (+Y up): +y_img points down, so normal Y has +dyImg sign.
			nx := -dx * strength
			ny := dyImg * strength
			if directX {
				ny = -ny
			}
			nz := 1.0

			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			out.Pix[o+0] = mediatexpack.QuantizeU8(nx*0.5 + 0.5)
			out.Pix[o+1] = mediatexpack.QuantizeU8(ny*0.5 + 0.5)
			out.Pix[o+2] = mediatexpack.QuantizeU8(nz*0.5 + 0.5)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// filterNormalToCurvature computes a cavity/convexity curvature map (0.5 flat, >0.5 convex
// ridge, <0.5 concave groove) from the XY divergence of a tangent-space normal map.
func filterNormalToCurvature(src *image.NRGBA, strength, radius float64, wrap, directX bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	step := max(1, int(math.Round(radius)))

	readN := func(x, y int) (nx, ny float64) {
		sx := sampleCoord(x, w, wrap)
		sy := sampleCoord(y, h, wrap)
		o := sy*src.Stride + sx*4
		nx = (float64(src.Pix[o+0])/255.0)*2.0 - 1.0
		ny = (float64(src.Pix[o+1])/255.0)*2.0 - 1.0
		if directX {
			ny = -ny
		}
		return nx, ny
	}

	for y := range h {
		rowOff := y * out.Stride
		for x := range w {
			nxR, _ := readN(x+step, y)
			nxL, _ := readN(x-step, y)
			_, nyD := readN(x, y+step)
			_, nyU := readN(x, y-step)

			// Divergence in OpenGL (+Y up) coordinates: d(nx)/dx - d(ny)/dy_img.
			div := (nxR - nxL) - (nyD - nyU)
			v := mediatexpack.QuantizeU8(mediatexpack.Clamp01(0.5 + 0.25*strength*div))

			o := rowOff + x*4
			out.Pix[o+0] = v
			out.Pix[o+1] = v
			out.Pix[o+2] = v
			out.Pix[o+3] = 255
		}
	}
	return out
}

// filterNormalInvertY flips the green channel (G = 255 - G) to convert between
// OpenGL (+Y up) and DirectX (-Y up) tangent-space normal maps.
func filterNormalInvertY(src *image.NRGBA) *image.NRGBA {
	out := mediatexpack.CloneNRGBA(src)
	for o := 1; o < len(out.Pix); o += 4 {
		out.Pix[o] = 255 - out.Pix[o]
	}
	return out
}

// filterAOFromHeight computes HBAO-style 8-direction horizon-based ambient occlusion
// from a grayscale heightfield.
func filterAOFromHeight(src *image.NRGBA, radius, strength float64, wrap bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	hf := extractHeightField(src)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	steps := max(1, int(math.Ceil(radius)))
	stepLen := radius / float64(steps)
	heightScale := math.Max(1.0, radius) * 0.5

	const invSqrt2 = math.Sqrt2 / 2.0
	dirs := [8][2]float64{
		{1, 0},
		{invSqrt2, invSqrt2},
		{0, 1},
		{-invSqrt2, invSqrt2},
		{-1, 0},
		{-invSqrt2, -invSqrt2},
		{0, -1},
		{invSqrt2, -invSqrt2},
	}

	sampleBilinear := func(fx, fy float64) float64 {
		x0 := int(math.Floor(fx))
		y0 := int(math.Floor(fy))
		tx := fx - float64(x0)
		ty := fy - float64(y0)
		sx0 := sampleCoord(x0, w, wrap)
		sx1 := sampleCoord(x0+1, w, wrap)
		sy0 := sampleCoord(y0, h, wrap)
		sy1 := sampleCoord(y0+1, h, wrap)
		h00 := hf[sy0*w+sx0]
		h10 := hf[sy0*w+sx1]
		h01 := hf[sy1*w+sx0]
		h11 := hf[sy1*w+sx1]
		top := h00*(1-tx) + h10*tx
		bot := h01*(1-tx) + h11*tx
		return top*(1-ty) + bot*ty
	}

	for y := range h {
		rowOff := y * out.Stride
		fy0 := float64(y)
		for x := range w {
			h0 := hf[y*w+x]
			fx0 := float64(x)
			totalOcc := 0.0

			for _, d := range dirs {
				maxOcc := 0.0
				for s := 1; s <= steps; s++ {
					dist := float64(s) * stepLen
					hs := sampleBilinear(fx0+d[0]*dist, fy0+d[1]*dist)
					dh := (hs - h0) * heightScale
					if dh <= 0 {
						continue
					}
					tanH := dh / dist
					sinH := tanH / math.Sqrt(1.0+tanH*tanH)
					normDist := dist / radius
					att := 1.0 - 0.5*normDist*normDist
					occ := sinH * att
					if occ > maxOcc {
						maxOcc = occ
					}
				}
				totalOcc += maxOcc
			}

			avgOcc := totalOcc / 8.0
			ao := mediatexpack.Clamp01(1.0 - avgOcc*strength)
			v := mediatexpack.QuantizeU8(ao)

			o := rowOff + x*4
			out.Pix[o+0] = v
			out.Pix[o+1] = v
			out.Pix[o+2] = v
			out.Pix[o+3] = 255
		}
	}
	return out
}

// filterSeamlessBlend makes a non-tileable image seamlessly tileable along both X and Y
// via two-pass half-offset smoothstep cross-blending so opposite borders match continuously
// without introducing interior seams.
func filterSeamlessBlend(src *image.NRGBA, blendWidth float64) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	buf := make([]float64, w*h*4)
	for y := range h {
		so := y * src.Stride
		do := y * w * 4
		for x := range w {
			buf[do+x*4+0] = float64(src.Pix[so+x*4+0]) / 255.0
			buf[do+x*4+1] = float64(src.Pix[so+x*4+1]) / 255.0
			buf[do+x*4+2] = float64(src.Pix[so+x*4+2]) / 255.0
			buf[do+x*4+3] = float64(src.Pix[so+x*4+3]) / 255.0
		}
	}

	// Pass 1: horizontal half-offset cross-blend.
	horiz := make([]float64, len(buf))
	if w <= 1 {
		copy(horiz, buf)
	} else {
		halfW := w / 2
		for x := range w {
			dist := float64(min(x, w-1-x)) / float64(w)
			wx := seamlessEdgeWeight(dist, blendWidth)
			sx := (x + halfW) % w
			for y := range h {
				o := (y*w + x) * 4
				so := (y*w + sx) * 4
				for c := range 4 {
					horiz[o+c] = buf[o+c]*(1-wx) + buf[so+c]*wx
				}
			}
		}
	}

	// Pass 2: vertical half-offset cross-blend.
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if h <= 1 {
		for y := range h {
			for x := range w {
				so := (y*w + x) * 4
				do := y*out.Stride + x*4
				for c := range 4 {
					out.Pix[do+c] = mediatexpack.QuantizeU8(horiz[so+c])
				}
			}
		}
		return out
	}

	halfH := h / 2
	for y := range h {
		dist := float64(min(y, h-1-y)) / float64(h)
		wy := seamlessEdgeWeight(dist, blendWidth)
		sy := (y + halfH) % h
		rowOff := y * out.Stride
		for x := range w {
			o := (y*w + x) * 4
			so := (sy*w + x) * 4
			do := rowOff + x*4
			for c := range 4 {
				v := horiz[o+c]*(1-wy) + horiz[so+c]*wy
				out.Pix[do+c] = mediatexpack.QuantizeU8(v)
			}
		}
	}
	return out
}

func seamlessEdgeWeight(dist, blendWidth float64) float64 {
	if dist >= blendWidth {
		return 0
	}
	t := 1.0 - dist/blendWidth
	return t * t * (3.0 - 2.0*t)
}

// filterGaussianBlur applies a separable 2D Gaussian blur to all 4 RGBA channels.
func filterGaussianBlur(src *image.NRGBA, radius float64, wrap bool) *image.NRGBA {
	if radius <= 0 {
		return mediatexpack.CloneNRGBA(src)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	blurred := gaussianBlurFloat(src, radius, wrap)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		do := y * out.Stride
		so := y * w * 4
		for x := range w {
			out.Pix[do+x*4+0] = mediatexpack.QuantizeU8(blurred[so+x*4+0])
			out.Pix[do+x*4+1] = mediatexpack.QuantizeU8(blurred[so+x*4+1])
			out.Pix[do+x*4+2] = mediatexpack.QuantizeU8(blurred[so+x*4+2])
			out.Pix[do+x*4+3] = mediatexpack.QuantizeU8(blurred[so+x*4+3])
		}
	}
	return out
}

func gaussianBlurFloat(src *image.NRGBA, sigma float64, wrap bool) []float64 {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	k := max(1, int(math.Ceil(3.0*sigma)))
	weights := make([]float64, 2*k+1)
	sum := 0.0
	invTwoSig2 := 1.0 / (2.0 * sigma * sigma)
	for i := -k; i <= k; i++ {
		wt := math.Exp(-float64(i*i) * invTwoSig2)
		weights[i+k] = wt
		sum += wt
	}
	for i := range weights {
		weights[i] /= sum
	}

	// Horizontal pass.
	tmp := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * src.Stride
		dstRow := y * w * 4
		for x := range w {
			var acc [4]float64
			for i := -k; i <= k; i++ {
				sx := sampleCoord(x+i, w, wrap)
				wt := weights[i+k]
				o := rowOff + sx*4
				acc[0] += (float64(src.Pix[o+0]) / 255.0) * wt
				acc[1] += (float64(src.Pix[o+1]) / 255.0) * wt
				acc[2] += (float64(src.Pix[o+2]) / 255.0) * wt
				acc[3] += (float64(src.Pix[o+3]) / 255.0) * wt
			}
			do := dstRow + x*4
			tmp[do+0] = acc[0]
			tmp[do+1] = acc[1]
			tmp[do+2] = acc[2]
			tmp[do+3] = acc[3]
		}
	}

	// Vertical pass.
	out := make([]float64, w*h*4)
	for y := range h {
		dstRow := y * w * 4
		for x := range w {
			var acc [4]float64
			for i := -k; i <= k; i++ {
				sy := sampleCoord(y+i, h, wrap)
				wt := weights[i+k]
				o := (sy*w + x) * 4
				acc[0] += tmp[o+0] * wt
				acc[1] += tmp[o+1] * wt
				acc[2] += tmp[o+2] * wt
				acc[3] += tmp[o+3] * wt
			}
			do := dstRow + x*4
			out[do+0] = acc[0]
			out[do+1] = acc[1]
			out[do+2] = acc[2]
			out[do+3] = acc[3]
		}
	}
	return out
}

// filterSharpen applies an unsharp mask to RGB channels while preserving alpha.
func filterSharpen(src *image.NRGBA, strength, radius float64, wrap bool) *image.NRGBA {
	if strength == 0 || radius <= 0 {
		return mediatexpack.CloneNRGBA(src)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	blurred := gaussianBlurFloat(src, radius, wrap)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		so := y * src.Stride
		bo := y * w * 4
		do := y * out.Stride
		for x := range w {
			for c := range 3 {
				orig := float64(src.Pix[so+x*4+c]) / 255.0
				blur := blurred[bo+x*4+c]
				out.Pix[do+x*4+c] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(orig + strength*(orig-blur)))
			}
			out.Pix[do+x*4+3] = src.Pix[so+x*4+3]
		}
	}
	return out
}

// filterRoughnessInvert inverts RGB (255 - c) to convert between Glossiness and Roughness,
// preserving alpha.
func filterRoughnessInvert(src *image.NRGBA) *image.NRGBA {
	out := mediatexpack.CloneNRGBA(src)
	for o := 0; o < len(out.Pix); o += 4 {
		out.Pix[o+0] = 255 - out.Pix[o+0]
		out.Pix[o+1] = 255 - out.Pix[o+1]
		out.Pix[o+2] = 255 - out.Pix[o+2]
	}
	return out
}

// filterDesaturate blends RGB toward Rec.709 luminance by amount in [0, 1],
// preserving alpha.
func filterDesaturate(src *image.NRGBA, amount float64) *image.NRGBA {
	if amount == 0 {
		return mediatexpack.CloneNRGBA(src)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	inv := 1.0 - amount
	for y := range h {
		so := y * src.Stride
		do := y * out.Stride
		for x := range w {
			r := float64(src.Pix[so+x*4+0]) / 255.0
			g := float64(src.Pix[so+x*4+1]) / 255.0
			b := float64(src.Pix[so+x*4+2]) / 255.0
			luma := lumaRec709(r, g, b)
			out.Pix[do+x*4+0] = mediatexpack.QuantizeU8(r*inv + luma*amount)
			out.Pix[do+x*4+1] = mediatexpack.QuantizeU8(g*inv + luma*amount)
			out.Pix[do+x*4+2] = mediatexpack.QuantizeU8(b*inv + luma*amount)
			out.Pix[do+x*4+3] = src.Pix[so+x*4+3]
		}
	}
	return out
}
