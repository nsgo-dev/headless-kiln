package mediaexr

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// TexChannelOptions configures TransformTextureChannels and TransformTextureChannelsFile.
type TexChannelOptions struct {
	// Swizzle is a 4-token specification for output R, G, B, A where each token is
	// r, g, b, a, l (Rec. 709 luminance), 0, 1, or uppercase R, G, B, A, L for the
	// inverted value (1 - v). Empty defaults to "rgba".
	Swizzle string
	// FlipNormalY inverts the green channel (255 - g) after swizzling to convert
	// between OpenGL (+Y-up) and DirectX (-Y-up) tangent-space normal maps.
	FlipNormalY bool
	// Renormalize decodes RGB from [0, 1] to [-1, 1], normalizes to unit length,
	// and re-encodes to [0, 1] as a tangent-space normal vector.
	Renormalize bool
	// AlphaMaskPath is an optional path to a grayscale/luminance image whose
	// luminance is injected into the output alpha channel by TransformTextureChannelsFile.
	AlphaMaskPath string
	// Premultiply multiplies output RGB by output alpha. Mutually exclusive with Unpremultiply.
	Premultiply bool
	// Unpremultiply divides output RGB by output alpha (clamped to [0, 1], zero when alpha is 0).
	// Mutually exclusive with Premultiply.
	Unpremultiply bool
	// Exprs replaces the swizzle token of output R, G, B and A with an expression where non-empty: a swizzle token, luma, avg, min or max of RGB, a constant in [0, 1], or any of them after a 1- or ! prefix that inverts it.
	Exprs [4]string
	// Invert lists the output channels, a subset of r, g, b and a, whose swizzle token or expression is inverted.
	Invert string
	// Linear inverts every value derived from R, G or B in linear space, through the sRGB transfer curves, instead of as stored; the alpha source and constants invert as stored.
	Linear bool
}

// TexChannelReport summarizes a completed channel swizzle / conversion operation.
type TexChannelReport struct {
	Input         string     `json:"input,omitempty"`
	Output        string     `json:"output,omitempty"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	Swizzle       string     `json:"swizzle"`
	FlipNormalY   bool       `json:"flipNormalY,omitempty"`
	Renormalized  bool       `json:"renormalized,omitempty"`
	AlphaInjected bool       `json:"alphaInjected,omitempty"`
	ChannelMeans  [4]float64 `json:"channelMeans"`
	// Channels are the expressions that made output R, G, B and A, set only when Exprs or Invert changed the swizzle.
	Channels []string `json:"channels,omitempty"`
	Linear   bool     `json:"linear,omitempty"`
}

// ParseTexChannelSwizzle validates a 4-token channel swizzle specification and
// returns the canonical 4-character string (defaulting empty input to "rgba").
func ParseTexChannelSwizzle(spec string) (string, error) {
	s := strings.TrimSpace(spec)
	if s == "" {
		return "rgba", nil
	}
	if len(s) != 4 {
		return "", fmt.Errorf("swizzle %q must be exactly 4 tokens (each of r,g,b,a,l,R,G,B,A,L,0,1)", spec)
	}
	for i := range 4 {
		if !tchnValidToken(s[i]) {
			return "", fmt.Errorf("swizzle %q has invalid token %q at position %d (want r,g,b,a,l,R,G,B,A,L,0,1)", spec, s[i], i)
		}
	}
	return s, nil
}

// TransformTextureChannels deterministically remaps, inverts, normalizes, masks,
// and premultiplies/unpremultiplies RGBA channels of src on the CPU.
// If alphaMask is non-nil, its Rec. 709 luminance replaces the output alpha channel
// (using bilinear resampling when its dimensions differ from src).
func TransformTextureChannels(src image.Image, alphaMask image.Image, opts TexChannelOptions) (*image.NRGBA, TexChannelReport, error) {
	if src == nil {
		return nil, TexChannelReport{}, fmt.Errorf("media: source image is nil")
	}
	if opts.Premultiply && opts.Unpremultiply {
		return nil, TexChannelReport{}, fmt.Errorf("media: premultiply and unpremultiply are mutually exclusive")
	}
	swizzle, err := ParseTexChannelSwizzle(opts.Swizzle)
	if err != nil {
		return nil, TexChannelReport{}, fmt.Errorf("media: %w", err)
	}
	exprs, err := tchnResolveExprs(swizzle, opts.Exprs, opts.Invert)
	if err != nil {
		return nil, TexChannelReport{}, fmt.Errorf("media: %w", err)
	}

	srcNRGBA := tchnToNRGBA(src)
	w, h := srcNRGBA.Bounds().Dx(), srcNRGBA.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexChannelReport{}, fmt.Errorf("media: source image is empty")
	}

	var maskNRGBA *image.NRGBA
	var maskSameSize bool
	if alphaMask != nil {
		maskNRGBA = tchnToNRGBA(alphaMask)
		mw, mh := maskNRGBA.Bounds().Dx(), maskNRGBA.Bounds().Dy()
		if mw <= 0 || mh <= 0 {
			return nil, TexChannelReport{}, fmt.Errorf("media: alpha mask image is empty")
		}
		maskSameSize = (mw == w && mh == h)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sums [4]float64
	for y := range h {
		v := (float64(y) + 0.5) * invH
		srcRow := y * srcNRGBA.Stride
		outRow := y * out.Stride
		var maskRow int
		if maskSameSize {
			maskRow = y * maskNRGBA.Stride
		}
		for x := range w {
			so := srcRow + x*4
			sr := float64(srcNRGBA.Pix[so+0]) / 255.0
			sg := float64(srcNRGBA.Pix[so+1]) / 255.0
			sb := float64(srcNRGBA.Pix[so+2]) / 255.0
			sa := float64(srcNRGBA.Pix[so+3]) / 255.0
			sl := tchnLuma(sr, sg, sb)

			r := exprs[0].eval(sr, sg, sb, sa, sl, opts.Linear)
			g := exprs[1].eval(sr, sg, sb, sa, sl, opts.Linear)
			b := exprs[2].eval(sr, sg, sb, sa, sl, opts.Linear)
			a := exprs[3].eval(sr, sg, sb, sa, sl, opts.Linear)

			if opts.FlipNormalY {
				g = 1.0 - g
			}

			if opts.Renormalize {
				nx, ny, nz := tchnNormalize3(r*2.0-1.0, g*2.0-1.0, b*2.0-1.0)
				r = nx*0.5 + 0.5
				g = ny*0.5 + 0.5
				b = nz*0.5 + 0.5
			}

			if maskNRGBA != nil {
				var mr, mg, mb float64
				if maskSameSize {
					mo := maskRow + x*4
					mr = float64(maskNRGBA.Pix[mo+0]) / 255.0
					mg = float64(maskNRGBA.Pix[mo+1]) / 255.0
					mb = float64(maskNRGBA.Pix[mo+2]) / 255.0
				} else {
					u := (float64(x) + 0.5) * invW
					mr, mg, mb, _ = tchnSampleBilinear(maskNRGBA, u, v)
				}
				a = tchnClamp01(tchnLuma(mr, mg, mb))
			}

			if opts.Premultiply {
				r *= a
				g *= a
				b *= a
			} else if opts.Unpremultiply {
				if a > 1e-6 {
					r = tchnClamp01(r / a)
					g = tchnClamp01(g / a)
					b = tchnClamp01(b / a)
				} else {
					r, g, b = 0, 0, 0
				}
			}

			ur := tchnToUint8(r)
			ug := tchnToUint8(g)
			ub := tchnToUint8(b)
			ua := tchnToUint8(a)

			do := outRow + x*4
			out.Pix[do+0] = ur
			out.Pix[do+1] = ug
			out.Pix[do+2] = ub
			out.Pix[do+3] = ua

			sums[0] += float64(ur)
			sums[1] += float64(ug)
			sums[2] += float64(ub)
			sums[3] += float64(ua)
		}
	}

	denom := float64(w*h) * 255.0
	rep := TexChannelReport{
		Width:         w,
		Height:        h,
		Swizzle:       swizzle,
		FlipNormalY:   opts.FlipNormalY,
		Renormalized:  opts.Renormalize,
		AlphaInjected: maskNRGBA != nil,
		ChannelMeans: [4]float64{
			tchnRound4(sums[0] / denom),
			tchnRound4(sums[1] / denom),
			tchnRound4(sums[2] / denom),
			tchnRound4(sums[3] / denom),
		},
	}
	if opts.Exprs != [4]string{} || strings.TrimSpace(opts.Invert) != "" {
		rep.Channels = []string{exprs[0].String(), exprs[1].String(), exprs[2].String(), exprs[3].String()}
	}
	rep.Linear = opts.Linear
	return out, rep, nil
}

// TransformTextureChannelsFile decodes inPath (and opts.AlphaMaskPath if set),
// transforms channels via TransformTextureChannels, and writes the result as PNG
// atomically to outPath.
func TransformTextureChannelsFile(inPath, outPath string, opts TexChannelOptions) (TexChannelReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexChannelReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexChannelReport{}, fmt.Errorf("media: output path is empty")
	}

	src, err := tchnDecodeImage(inPath)
	if err != nil {
		return TexChannelReport{}, err
	}

	var alphaMask image.Image
	if strings.TrimSpace(opts.AlphaMaskPath) != "" {
		alphaMask, err = tchnDecodeImage(opts.AlphaMaskPath)
		if err != nil {
			return TexChannelReport{}, fmt.Errorf("alpha mask: %w", err)
		}
	}

	outImg, rep, err := TransformTextureChannels(src, alphaMask, opts)
	if err != nil {
		return TexChannelReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexChannelReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := WritePNG(outPath, outImg); err != nil {
		return TexChannelReport{}, err
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func tchnValidToken(ch byte) bool {
	switch ch {
	case 'r', 'g', 'b', 'a', 'l', 'R', 'G', 'B', 'A', 'L', '0', '1':
		return true
	default:
		return false
	}
}

// tchnExpr is the value of one output channel: a source, read from the input pixel or a constant, and whether it is inverted.
type tchnExpr struct {
	// src is r, g, b or a for a channel, l for luma, v for avg, n for min, x for max, or c for the constant val.
	src    byte
	invert bool
	val    float64
}

// ParseTexChannelExpr validates a channel expression, a swizzle token (r, g, b, a, l, 0, 1, or uppercase R, G, B, A, L to invert), luma, avg, min or max of RGB, or a constant in [0, 1], each optionally after a 1- or ! prefix that inverts it, and returns it in canonical form, such as 1-r or 0.75.
func ParseTexChannelExpr(raw string) (string, error) {
	e, err := tchnParseExpr(raw)
	if err != nil {
		return "", err
	}
	return e.String(), nil
}

// ParseTexChannelInvert validates a set of output channels to invert, a subset of r, g, b and a.
func ParseTexChannelInvert(raw string) (string, error) {
	mask, err := tchnParseInvert(raw)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, c := range "rgba" {
		if mask[i] {
			b.WriteRune(c)
		}
	}
	return b.String(), nil
}

func tchnParseInvert(raw string) ([4]bool, error) {
	var mask [4]bool
	for _, c := range strings.ToLower(strings.TrimSpace(raw)) {
		i := strings.IndexRune("rgba", c)
		if i < 0 {
			return mask, fmt.Errorf("invert %q has invalid channel %q (want a subset of r, g, b, a)", raw, c)
		}
		mask[i] = true
	}
	return mask, nil
}

// tchnResolveExprs builds the expressions of the four output channels: the swizzle token of each, replaced by its expression where one is given, then inverted where invert names the channel.
func tchnResolveExprs(swizzle string, exprs [4]string, invert string) ([4]tchnExpr, error) {
	mask, err := tchnParseInvert(invert)
	if err != nil {
		return [4]tchnExpr{}, err
	}
	var out [4]tchnExpr
	for i := range 4 {
		raw := swizzle[i : i+1]
		if strings.TrimSpace(exprs[i]) != "" {
			raw = exprs[i]
		}
		e, err := tchnParseExpr(raw)
		if err != nil {
			return [4]tchnExpr{}, fmt.Errorf("%s channel: %w", "rgba"[i:i+1], err)
		}
		if mask[i] {
			e = e.flip()
		}
		out[i] = e
	}
	return out, nil
}

func tchnParseExpr(raw string) (tchnExpr, error) {
	s := strings.TrimSpace(raw)
	invert := false
	if rest, ok := strings.CutPrefix(s, "1-"); ok {
		invert, s = true, strings.TrimSpace(rest)
	} else if rest, ok := strings.CutPrefix(s, "!"); ok {
		invert, s = true, strings.TrimSpace(rest)
	}
	if s == "" {
		return tchnExpr{}, fmt.Errorf("expression %q has no operand", raw)
	}
	var e tchnExpr
	if len(s) == 1 && tchnValidToken(s[0]) {
		switch c := s[0]; c {
		case '0', '1':
			e = tchnExpr{src: 'c', val: float64(c - '0')}
		case 'R', 'G', 'B', 'A', 'L':
			e = tchnExpr{src: c + ('a' - 'A'), invert: true}
		default:
			e = tchnExpr{src: c}
		}
	} else {
		switch strings.ToLower(s) {
		case "luma":
			e = tchnExpr{src: 'l'}
		case "avg":
			e = tchnExpr{src: 'v'}
		case "min":
			e = tchnExpr{src: 'n'}
		case "max":
			e = tchnExpr{src: 'x'}
		default:
			v, err := strconv.ParseFloat(s, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return tchnExpr{}, fmt.Errorf("expression %q is not a channel (r, g, b, a, l, luma, avg, min, max) or a constant", raw)
			}
			if v < 0 || v > 1 {
				return tchnExpr{}, fmt.Errorf("constant %g in %q is outside [0, 1]", v, raw)
			}
			e = tchnExpr{src: 'c', val: v}
		}
	}
	if invert {
		e = e.flip()
	}
	return e, nil
}

// flip inverts the expression: a constant becomes 1 minus itself, any other source toggles its inversion.
func (e tchnExpr) flip() tchnExpr {
	if e.src == 'c' {
		e.val = 1 - e.val
	} else {
		e.invert = !e.invert
	}
	return e
}

func (e tchnExpr) String() string {
	var name string
	switch e.src {
	case 'c':
		return strconv.FormatFloat(math.Round(e.val*1e6)/1e6, 'f', -1, 64)
	case 'l':
		name = "luma"
	case 'v':
		name = "avg"
	case 'n':
		name = "min"
	case 'x':
		name = "max"
	default:
		name = string(e.src)
	}
	if e.invert {
		return "1-" + name
	}
	return name
}

// eval returns the expression's value for one pixel of channels r, g, b, a and luma l in [0, 1]; with linear, a value derived from RGB is inverted in linear space.
func (e tchnExpr) eval(r, g, b, a, l float64, linear bool) float64 {
	var v float64
	switch e.src {
	case 'c':
		return e.val
	case 'r':
		v = r
	case 'g':
		v = g
	case 'b':
		v = b
	case 'a':
		v = a
	case 'l':
		v = l
	case 'v':
		v = (r + g + b) / 3
	case 'n':
		v = min(r, g, b)
	case 'x':
		v = max(r, g, b)
	}
	if !e.invert {
		return v
	}
	if linear && e.src != 'a' {
		return tchnLinearToSRGB(1 - tchnSRGBToLinear(v))
	}
	return 1.0 - v
}

func tchnSRGBToLinear(c float64) float64 {
	c = tchnClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tchnLinearToSRGB(c float64) float64 {
	c = tchnClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tchnLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tchnClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tchnToUint8(v float64) uint8 {
	return uint8(math.Round(tchnClamp01(v) * 255.0))
}

func tchnRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tchnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-2 {
		return 0, 0, 1
	}
	inv := 1.0 / l
	return x * inv, y * inv, z * inv
}

func tchnClampInt(i, n int) int {
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tchnSampleBilinear(img *image.NRGBA, u, v float64) (r, g, b, a float64) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx0 := tchnClampInt(x0, w)
	sx1 := tchnClampInt(x0+1, w)
	sy0 := tchnClampInt(y0, h)
	sy1 := tchnClampInt(y0+1, h)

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

func tchnToNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if nrgba, ok := img.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 {
		return nrgba
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			dst.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func tchnDecodeImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("media: decode %s: %w", path, err)
	}
	return img, nil
}
