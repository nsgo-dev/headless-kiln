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

			r := tchnEvalToken(swizzle[0], sr, sg, sb, sa, sl)
			g := tchnEvalToken(swizzle[1], sr, sg, sb, sa, sl)
			b := tchnEvalToken(swizzle[2], sr, sg, sb, sa, sl)
			a := tchnEvalToken(swizzle[3], sr, sg, sb, sa, sl)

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

func tchnEvalToken(ch byte, r, g, b, a, l float64) float64 {
	switch ch {
	case 'r':
		return r
	case 'g':
		return g
	case 'b':
		return b
	case 'a':
		return a
	case 'l':
		return l
	case 'R':
		return 1.0 - r
	case 'G':
		return 1.0 - g
	case 'B':
		return 1.0 - b
	case 'A':
		return 1.0 - a
	case 'L':
		return 1.0 - l
	case '0':
		return 0.0
	case '1':
		return 1.0
	default:
		return 0.0
	}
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
