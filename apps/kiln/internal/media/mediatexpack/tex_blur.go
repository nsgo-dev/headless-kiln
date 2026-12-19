package mediatexpack

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexBlurMode names a texture blur or sharpening filter mode.
type TexBlurMode string

const (
	TexBlurGaussian    TexBlurMode = "gaussian"
	TexBlurBox         TexBlurMode = "box"
	TexBlurBilateral   TexBlurMode = "bilateral"
	TexBlurDirectional TexBlurMode = "directional"
	TexBlurUnsharp     TexBlurMode = "unsharp"
)

// ListTexBlurModes returns all supported texture blur modes in deterministic order.
func ListTexBlurModes() []TexBlurMode {
	return []TexBlurMode{
		TexBlurGaussian,
		TexBlurBox,
		TexBlurBilateral,
		TexBlurDirectional,
		TexBlurUnsharp,
	}
}

// ParseTexBlurMode parses a texture blur mode name.
func ParseTexBlurMode(s string) (TexBlurMode, error) {
	mode := TexBlurMode(strings.ToLower(strings.TrimSpace(s)))
	switch mode {
	case TexBlurGaussian,
		TexBlurBox,
		TexBlurBilateral,
		TexBlurDirectional,
		TexBlurUnsharp:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want gaussian, box, bilateral, directional or unsharp)", s)
	}
}

// TexBlurOptions configures BlurTextureImage and BlurTextureFile.
// Use DefaultTexBlurOptions when overriding fields to zero (such as Amount: 0 or
// PreserveAlpha: false); a bare zero-value TexBlurOptions{} applies Gaussian blur
// with radius 2.0 and alpha preserved.
type TexBlurOptions struct {
	Mode             TexBlurMode
	Radius           float64
	RadiusSet        bool
	SigmaColor       float64
	SigmaColorSet    bool
	AngleDeg         float64
	Amount           float64
	AmountSet        bool
	Threshold        float64
	Tile             bool
	PreserveAlpha    bool
	PreserveAlphaSet bool
}

// DefaultTexBlurOptions returns blur options with all defaults explicitly set.
func DefaultTexBlurOptions() TexBlurOptions {
	return TexBlurOptions{
		Mode:             TexBlurGaussian,
		Radius:           2.0,
		RadiusSet:        true,
		SigmaColor:       0.15,
		SigmaColorSet:    true,
		AngleDeg:         0.0,
		Amount:           1.0,
		AmountSet:        true,
		Threshold:        0.0,
		Tile:             false,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// TexBlurReport summarizes a completed texture blur or sharpening pass.
type TexBlurReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Mode           string  `json:"mode"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Radius         float64 `json:"radius"`
	Tile           bool    `json:"tile"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
}

type tblrResolved struct {
	mode          TexBlurMode
	radius        float64
	sigmaColor    float64
	angleDeg      float64
	amount        float64
	threshold     float64
	tile          bool
	preserveAlpha bool
}

// BlurTextureImage applies deterministic CPU texture blurring or unsharp mask
// sharpening to src and returns a new non-premultiplied RGBA image with before/after
// luminance statistics.
func BlurTextureImage(src image.Image, opts TexBlurOptions) (*image.NRGBA, TexBlurReport, error) {
	if src == nil {
		return nil, TexBlurReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBlurReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tblrResolveOptions(opts)
	if err != nil {
		return nil, TexBlurReport{}, err
	}

	buf := make([]float64, w*h*4)
	var sumLumaBefore float64
	for y := range h {
		so := y * in.Stride
		rowOff := y * w * 4
		for x := range w {
			po := so + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			a := float64(in.Pix[po+3]) / 255.0
			idx := rowOff + x*4
			buf[idx+0] = r
			buf[idx+1] = g
			buf[idx+2] = b
			buf[idx+3] = a
			sumLumaBefore += tblrLuma(r, g, b)
		}
	}

	var filtered []float64
	switch cfg.mode {
	case TexBlurGaussian:
		filtered = tblrGaussian(buf, w, h, cfg.radius, cfg.tile)
	case TexBlurBox:
		filtered = tblrBox(buf, w, h, cfg.radius, cfg.tile)
	case TexBlurBilateral:
		filtered = tblrBilateral(buf, w, h, cfg.radius, cfg.sigmaColor, cfg.tile)
	case TexBlurDirectional:
		filtered = tblrDirectional(buf, w, h, cfg.radius, cfg.angleDeg, cfg.tile)
	case TexBlurUnsharp:
		filtered = tblrUnsharp(buf, w, h, cfg.radius, cfg.amount, cfg.threshold, cfg.tile, cfg.preserveAlpha)
	default:
		return nil, TexBlurReport{}, fmt.Errorf("media: unsupported blur mode %q", cfg.mode)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumLumaAfter float64
	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		rowOff := y * w * 4
		for x := range w {
			idx := rowOff + x*4
			qr := QuantizeU8(filtered[idx+0])
			qg := QuantizeU8(filtered[idx+1])
			qb := QuantizeU8(filtered[idx+2])
			qo := do + x*4
			out.Pix[qo+0] = qr
			out.Pix[qo+1] = qg
			out.Pix[qo+2] = qb
			if cfg.preserveAlpha {
				out.Pix[qo+3] = in.Pix[so+x*4+3]
			} else {
				out.Pix[qo+3] = QuantizeU8(filtered[idx+3])
			}
			sumLumaAfter += tblrLuma(float64(qr)/255.0, float64(qg)/255.0, float64(qb)/255.0)
		}
	}

	n := float64(w * h)
	report := TexBlurReport{
		Mode:           string(cfg.mode),
		Width:          w,
		Height:         h,
		Radius:         cfg.radius,
		Tile:           cfg.tile,
		MeanLumaBefore: sumLumaBefore / n,
		MeanLumaAfter:  sumLumaAfter / n,
	}
	return out, report, nil
}

// BlurTextureFile reads a PNG or JPEG texture from inPath, applies BlurTextureImage,
// and atomically writes the result as PNG or JPEG (based on outPath extension) to outPath.
func BlurTextureFile(inPath, outPath string, opts TexBlurOptions) (TexBlurReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBlurReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBlurReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tblrResolveOptions(opts); err != nil {
		return TexBlurReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexBlurReport{}, fmt.Errorf("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBlurReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBlurReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	blurred, report, err := BlurTextureImage(src, opts)
	if err != nil {
		return TexBlurReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBlurReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, blurred, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, blurred)
	}
	if err != nil {
		return TexBlurReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tblrResolveOptions(opts TexBlurOptions) (tblrResolved, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = TexBlurGaussian
	} else {
		var err error
		mode, err = ParseTexBlurMode(string(mode))
		if err != nil {
			return tblrResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 2.0
	}
	if err := tblrCheckRange("radius", radius, 0.5, 64.0); err != nil {
		return tblrResolved{}, err
	}

	sigmaColor := opts.SigmaColor
	if !opts.SigmaColorSet && sigmaColor == 0 {
		sigmaColor = 0.15
	}
	if err := tblrCheckRange("sigma-color", sigmaColor, 0.01, 1.0); err != nil {
		return tblrResolved{}, err
	}

	if math.IsNaN(opts.AngleDeg) || math.IsInf(opts.AngleDeg, 0) {
		return tblrResolved{}, fmt.Errorf("media: angle must be finite, got %v", opts.AngleDeg)
	}

	amount := opts.Amount
	if !opts.AmountSet && amount == 0 {
		amount = 1.0
	}
	if err := tblrCheckRange("amount", amount, 0.0, 5.0); err != nil {
		return tblrResolved{}, err
	}

	if err := tblrCheckRange("threshold", opts.Threshold, 0.0, 1.0); err != nil {
		return tblrResolved{}, err
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	return tblrResolved{
		mode:          mode,
		radius:        radius,
		sigmaColor:    sigmaColor,
		angleDeg:      opts.AngleDeg,
		amount:        amount,
		threshold:     opts.Threshold,
		tile:          opts.Tile,
		preserveAlpha: preserveAlpha,
	}, nil
}

func tblrCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tblrLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tblrIndex(i, n int, tile bool) int {
	if tile {
		m := i % n
		if m < 0 {
			m += n
		}
		return m
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tblrGaussianKernel(sigma float64) []float64 {
	half := int(math.Ceil(3.0 * sigma))
	if half < 1 {
		half = 1
	}
	kernel := make([]float64, 2*half+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	var sum float64
	for i := -half; i <= half; i++ {
		w := math.Exp(-float64(i*i) * inv2s2)
		kernel[i+half] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range kernel {
		kernel[i] *= invSum
	}
	return kernel
}

func tblrConvolveSeparable(src []float64, w, h int, kernel []float64, tile bool) []float64 {
	half := len(kernel) / 2
	tmp := make([]float64, w*h*4)
	dst := make([]float64, w*h*4)

	// Horizontal pass.
	for y := range h {
		rowOff := y * w * 4
		for x := range w {
			var sr, sg, sb, sa float64
			for k := -half; k <= half; k++ {
				wt := kernel[k+half]
				sx := tblrIndex(x+k, w, tile)
				off := rowOff + sx*4
				sr += src[off+0] * wt
				sg += src[off+1] * wt
				sb += src[off+2] * wt
				sa += src[off+3] * wt
			}
			outOff := rowOff + x*4
			tmp[outOff+0] = sr
			tmp[outOff+1] = sg
			tmp[outOff+2] = sb
			tmp[outOff+3] = sa
		}
	}

	// Vertical pass.
	for y := range h {
		rowOff := y * w * 4
		for x := range w {
			var sr, sg, sb, sa float64
			for k := -half; k <= half; k++ {
				wt := kernel[k+half]
				sy := tblrIndex(y+k, h, tile)
				off := (sy*w + x) * 4
				sr += tmp[off+0] * wt
				sg += tmp[off+1] * wt
				sb += tmp[off+2] * wt
				sa += tmp[off+3] * wt
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr
			dst[outOff+1] = sg
			dst[outOff+2] = sb
			dst[outOff+3] = sa
		}
	}
	return dst
}

func tblrGaussian(src []float64, w, h int, radius float64, tile bool) []float64 {
	kernel := tblrGaussianKernel(radius)
	return tblrConvolveSeparable(src, w, h, kernel, tile)
}

func tblrBox(src []float64, w, h int, radius float64, tile bool) []float64 {
	half := int(math.Round(radius))
	if half < 1 {
		half = 1
	}
	size := 2*half + 1
	wt := 1.0 / float64(size)
	kernel := make([]float64, size)
	for i := range kernel {
		kernel[i] = wt
	}
	return tblrConvolveSeparable(src, w, h, kernel, tile)
}

func tblrBilateral(src []float64, w, h int, radius, sigmaColor float64, tile bool) []float64 {
	half := int(math.Ceil(2.0 * radius))
	if half < 1 {
		half = 1
	}
	inv2s2 := 1.0 / (2.0 * radius * radius)
	inv2c2 := 1.0 / (2.0 * sigmaColor * sigmaColor)
	r2Max := half * half

	type tblrTap struct {
		dx, dy int
		ws     float64
	}
	taps := make([]tblrTap, 0, (2*half+1)*(2*half+1))
	for dy := -half; dy <= half; dy++ {
		for dx := -half; dx <= half; dx++ {
			d2 := dx*dx + dy*dy
			if d2 > r2Max {
				continue
			}
			taps = append(taps, tblrTap{
				dx: dx,
				dy: dy,
				ws: math.Exp(-float64(d2) * inv2s2),
			})
		}
	}

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		for x := range w {
			cOff := rowOff + x*4
			cr, cg, cb := src[cOff+0], src[cOff+1], src[cOff+2]

			var sr, sg, sb, sa, wSum float64
			for _, tap := range taps {
				nx := tblrIndex(x+tap.dx, w, tile)
				ny := tblrIndex(y+tap.dy, h, tile)
				nOff := (ny*w + nx) * 4
				nr, ng, nb, na := src[nOff+0], src[nOff+1], src[nOff+2], src[nOff+3]

				dr := nr - cr
				dg := ng - cg
				db := nb - cb
				dc2 := (dr*dr + dg*dg + db*db) / 3.0
				wt := tap.ws * math.Exp(-dc2*inv2c2)

				sr += nr * wt
				sg += ng * wt
				sb += nb * wt
				sa += na * wt
				wSum += wt
			}
			invW := 1.0 / wSum
			dst[cOff+0] = sr * invW
			dst[cOff+1] = sg * invW
			dst[cOff+2] = sb * invW
			dst[cOff+3] = sa * invW
		}
	}
	return dst
}

func tblrSampleBilinear(src []float64, w, h int, fx, fy float64, tile bool) (r, g, b, a float64) {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tblrIndex(x0, w, tile)
	ix1 := tblrIndex(x0+1, w, tile)
	iy0 := tblrIndex(y0, h, tile)
	iy1 := tblrIndex(y0+1, h, tile)

	o00 := (iy0*w + ix0) * 4
	o10 := (iy0*w + ix1) * 4
	o01 := (iy1*w + ix0) * 4
	o11 := (iy1*w + ix1) * 4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r = src[o00+0]*w00 + src[o10+0]*w10 + src[o01+0]*w01 + src[o11+0]*w11
	g = src[o00+1]*w00 + src[o10+1]*w10 + src[o01+1]*w01 + src[o11+1]*w11
	b = src[o00+2]*w00 + src[o10+2]*w10 + src[o01+2]*w01 + src[o11+2]*w11
	a = src[o00+3]*w00 + src[o10+3]*w10 + src[o01+3]*w01 + src[o11+3]*w11
	return r, g, b, a
}

func tblrDirectional(src []float64, w, h int, radius, angleDeg float64, tile bool) []float64 {
	rad := angleDeg * math.Pi / 180.0
	dx := math.Cos(rad)
	dy := math.Sin(rad)

	steps := int(math.Ceil(radius))
	if steps < 1 {
		steps = 1
	}
	count := float64(2*steps + 1)
	invCount := 1.0 / count
	stepScale := radius / float64(steps)

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		fy := float64(y)
		for x := range w {
			fx := float64(x)
			var sr, sg, sb, sa float64
			for s := -steps; s <= steps; s++ {
				t := float64(s) * stepScale
				r, g, b, a := tblrSampleBilinear(src, w, h, fx+t*dx, fy+t*dy, tile)
				sr += r
				sg += g
				sb += b
				sa += a
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr * invCount
			dst[outOff+1] = sg * invCount
			dst[outOff+2] = sb * invCount
			dst[outOff+3] = sa * invCount
		}
	}
	return dst
}

func tblrUnsharp(src []float64, w, h int, radius, amount, threshold float64, tile, preserveAlpha bool) []float64 {
	blurred := tblrGaussian(src, w, h, radius, tile)
	dst := make([]float64, w*h*4)
	for i := 0; i < len(src); i += 4 {
		r, g, b, a := src[i+0], src[i+1], src[i+2], src[i+3]
		br, bg, bb, ba := blurred[i+0], blurred[i+1], blurred[i+2], blurred[i+3]

		lumaDiff := math.Abs(tblrLuma(r, g, b) - tblrLuma(br, bg, bb))
		if lumaDiff >= threshold {
			dst[i+0] = Clamp01(r + amount*(r-br))
			dst[i+1] = Clamp01(g + amount*(g-bg))
			dst[i+2] = Clamp01(b + amount*(b-bb))
		} else {
			dst[i+0] = r
			dst[i+1] = g
			dst[i+2] = b
		}
		if preserveAlpha {
			dst[i+3] = a
		} else if math.Abs(a-ba) >= threshold {
			dst[i+3] = Clamp01(a + amount*(a-ba))
		} else {
			dst[i+3] = a
		}
	}
	return dst
}
