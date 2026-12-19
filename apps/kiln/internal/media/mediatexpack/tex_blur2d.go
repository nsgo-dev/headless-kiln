package mediatexpack

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// TexBlur2DModeGaussian applies a separable 2D Gaussian blur with sigma equal to Radius.
	TexBlur2DModeGaussian = "gaussian"
	// TexBlur2DModeBox applies a separable fast box blur of half-width round(Radius).
	TexBlur2DModeBox = "box"
	// TexBlur2DModeMotion applies a directional linear motion blur along Angle over Radius pixels.
	TexBlur2DModeMotion = "motion"
	// TexBlur2DModeZoom applies a radial zoom motion blur emanating from (CenterX, CenterY).
	TexBlur2DModeZoom = "zoom"
	// TexBlur2DModeSpin applies a rotational spin blur around (CenterX, CenterY) over Angle degrees.
	TexBlur2DModeSpin = "spin"

	tb2dDefaultRadius     = 3.0
	tb2dDefaultIterations = 1
	tb2dMinIterations     = 1
	tb2dMaxIterations     = 8
	tb2dDefaultStrength   = 0.15
	tb2dDefaultSamples    = 16
	tb2dMinSamples        = 2
	tb2dMaxSamples        = 128
	tb2dDefaultCenter     = 0.5
	tb2dDefaultSpinAngle  = 15.0
)

// TexBlur2DOptions configures TexBlur2D and TexBlur2DFile.
// Use DefaultTexBlur2DOptions when overriding non-zero defaults to zero (such as
// CenterX: 0 or CenterY: 0); a zero-value TexBlur2DOptions{} applies all defaults.
type TexBlur2DOptions struct {
	Mode          string
	Radius        float64
	RadiusSet     bool
	Iterations    int
	IterationsSet bool
	Angle         float64
	Strength      float64
	StrengthSet   bool
	Samples       int
	SamplesSet    bool
	CenterX       float64
	CenterXSet    bool
	CenterY       float64
	CenterYSet    bool
	Wrap          bool
}

// DefaultTexBlur2DOptions returns TexBlur2DOptions with all defaults explicitly populated.
func DefaultTexBlur2DOptions() TexBlur2DOptions {
	return TexBlur2DOptions{
		Mode:          TexBlur2DModeGaussian,
		Radius:        tb2dDefaultRadius,
		RadiusSet:     true,
		Iterations:    tb2dDefaultIterations,
		IterationsSet: true,
		Angle:         0,
		Strength:      tb2dDefaultStrength,
		StrengthSet:   true,
		Samples:       tb2dDefaultSamples,
		SamplesSet:    true,
		CenterX:       tb2dDefaultCenter,
		CenterXSet:    true,
		CenterY:       tb2dDefaultCenter,
		CenterYSet:    true,
		Wrap:          false,
	}
}

// TexBlur2DReport summarizes a completed multi-mode 2D blur pass.
type TexBlur2DReport struct {
	Input     string  `json:"input,omitempty"`
	Output    string  `json:"output,omitempty"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Mode      string  `json:"mode"`
	Radius    float64 `json:"radius"`
	Angle     float64 `json:"angle"`
	Samples   int     `json:"samples"`
	Wrap      bool    `json:"wrap"`
	MeanDelta float64 `json:"meanDelta"`
}

type tb2dResolved struct {
	mode       string
	radius     float64
	iterations int
	angle      float64
	strength   float64
	samples    int
	centerX    float64
	centerY    float64
	wrap       bool
}

// TexBlur2D applies a deterministic CPU multi-mode blur filter (gaussian, box,
// motion, zoom, or spin) in premultiplied-alpha space and returns a new
// non-premultiplied RGBA image along with summary statistics.
func TexBlur2D(img image.Image, opts TexBlur2DOptions) (*image.NRGBA, TexBlur2DReport, error) {
	if img == nil {
		return nil, TexBlur2DReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBlur2DReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tb2dResolveOptions(opts)
	if err != nil {
		return nil, TexBlur2DReport{}, err
	}

	// Convert to premultiplied linear-alpha float64 buffer so semi-transparent
	// sprites never pick up dark halo fringes from transparent pixels.
	src := make([]float64, w*h*4)
	const inv255 = 1.0 / 255.0
	for y := range h {
		sRow := y * in.Stride
		rowOff := y * w * 4
		for x := range w {
			sOff := sRow + x*4
			a := float64(in.Pix[sOff+3]) * inv255
			idx := rowOff + x*4
			src[idx+0] = float64(in.Pix[sOff+0]) * inv255 * a
			src[idx+1] = float64(in.Pix[sOff+1]) * inv255 * a
			src[idx+2] = float64(in.Pix[sOff+2]) * inv255 * a
			src[idx+3] = a
		}
	}

	var filtered []float64
	switch cfg.mode {
	case TexBlur2DModeGaussian:
		filtered = tb2dGaussian(src, w, h, cfg.radius, cfg.wrap)
	case TexBlur2DModeBox:
		filtered = tb2dBox(src, w, h, cfg.radius, cfg.iterations, cfg.wrap)
	case TexBlur2DModeMotion:
		filtered = tb2dMotion(src, w, h, cfg.radius, cfg.angle, cfg.samples, cfg.wrap)
	case TexBlur2DModeZoom:
		filtered = tb2dZoom(src, w, h, cfg.centerX, cfg.centerY, cfg.strength, cfg.samples, cfg.wrap)
	case TexBlur2DModeSpin:
		filtered = tb2dSpin(src, w, h, cfg.centerX, cfg.centerY, cfg.angle, cfg.samples, cfg.wrap)
	default:
		return nil, TexBlur2DReport{}, fmt.Errorf("media: unsupported blur2d mode %q", cfg.mode)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		dRow := y * out.Stride
		rowOff := y * w * 4
		for x := range w {
			idx := rowOff + x*4
			dOff := dRow + x*4
			a := Clamp01(filtered[idx+3])
			if a > 1e-6 {
				invA := 1.0 / a
				out.Pix[dOff+0] = QuantizeU8(Clamp01(filtered[idx+0] * invA))
				out.Pix[dOff+1] = QuantizeU8(Clamp01(filtered[idx+1] * invA))
				out.Pix[dOff+2] = QuantizeU8(Clamp01(filtered[idx+2] * invA))
				out.Pix[dOff+3] = QuantizeU8(a)
			} else {
				out.Pix[dOff+0] = 0
				out.Pix[dOff+1] = 0
				out.Pix[dOff+2] = 0
				out.Pix[dOff+3] = 0
			}
		}
	}

	meanDelta := tb2dComputeMeanDelta(in, out, w, h)
	report := TexBlur2DReport{
		Width:     w,
		Height:    h,
		Mode:      cfg.mode,
		Radius:    cfg.radius,
		Angle:     cfg.angle,
		Samples:   cfg.samples,
		Wrap:      cfg.wrap,
		MeanDelta: tb2dRound6(meanDelta),
	}
	return out, report, nil
}

// TexBlur2DFile reads an input image from inPath, applies TexBlur2D, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func TexBlur2DFile(inPath, outPath string, opts TexBlur2DOptions) (TexBlur2DReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBlur2DReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBlur2DReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tb2dResolveOptions(opts); err != nil {
		return TexBlur2DReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexBlur2DReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBlur2DReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBlur2DReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexBlur2D(src, opts)
	if err != nil {
		return TexBlur2DReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBlur2DReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexBlur2DReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tb2dResolveOptions(opts TexBlur2DOptions) (tb2dResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexBlur2DModeGaussian
	}
	switch mode {
	case TexBlur2DModeGaussian,
		TexBlur2DModeBox,
		TexBlur2DModeMotion,
		TexBlur2DModeZoom,
		TexBlur2DModeSpin:
	default:
		return tb2dResolved{}, fmt.Errorf("media: unknown mode %q (want gaussian, box, motion, zoom, or spin)", opts.Mode)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tb2dDefaultRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
		return tb2dResolved{}, fmt.Errorf("media: radius must be > 0, got %v", radius)
	}

	iterations := opts.Iterations
	if !opts.IterationsSet && iterations == 0 {
		iterations = tb2dDefaultIterations
	}
	if iterations < tb2dMinIterations || iterations > tb2dMaxIterations {
		return tb2dResolved{}, fmt.Errorf("media: iterations must be between %d and %d, got %d", tb2dMinIterations, tb2dMaxIterations, iterations)
	}

	angle := opts.Angle
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return tb2dResolved{}, fmt.Errorf("media: angle must be finite, got %v", angle)
	}
	if mode == TexBlur2DModeSpin && angle == 0 {
		angle = tb2dDefaultSpinAngle
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tb2dDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return tb2dResolved{}, fmt.Errorf("media: strength must be in [0, 1], got %v", strength)
	}
	if mode == TexBlur2DModeZoom && strength <= 0 {
		return tb2dResolved{}, fmt.Errorf("media: strength must be in (0, 1] for zoom mode, got %v", strength)
	}

	samples := opts.Samples
	if !opts.SamplesSet && samples == 0 {
		samples = tb2dDefaultSamples
	}
	if samples < tb2dMinSamples || samples > tb2dMaxSamples {
		return tb2dResolved{}, fmt.Errorf("media: samples must be between %d and %d, got %d", tb2dMinSamples, tb2dMaxSamples, samples)
	}

	centerX := opts.CenterX
	if !opts.CenterXSet && centerX == 0 {
		centerX = tb2dDefaultCenter
	}
	if math.IsNaN(centerX) || math.IsInf(centerX, 0) {
		return tb2dResolved{}, fmt.Errorf("media: center-x must be finite, got %v", centerX)
	}

	centerY := opts.CenterY
	if !opts.CenterYSet && centerY == 0 {
		centerY = tb2dDefaultCenter
	}
	if math.IsNaN(centerY) || math.IsInf(centerY, 0) {
		return tb2dResolved{}, fmt.Errorf("media: center-y must be finite, got %v", centerY)
	}

	return tb2dResolved{
		mode:       mode,
		radius:     radius,
		iterations: iterations,
		angle:      angle,
		strength:   strength,
		samples:    samples,
		centerX:    centerX,
		centerY:    centerY,
		wrap:       opts.Wrap,
	}, nil
}

func tb2dIndex(i, n int, wrap bool) int {
	if wrap {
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

func tb2dGaussianKernel(sigma float64) []float64 {
	half := int(math.Ceil(3.0 * sigma))
	if half < 1 {
		half = 1
	}
	kernel := make([]float64, 2*half+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	sum := 0.0
	for i := -half; i <= half; i++ {
		wt := math.Exp(-float64(i*i) * inv2s2)
		kernel[i+half] = wt
		sum += wt
	}
	invSum := 1.0 / sum
	for i := range kernel {
		kernel[i] *= invSum
	}
	return kernel
}

func tb2dConvolveSeparable(src []float64, w, h int, kernel []float64, wrap bool) []float64 {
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
				sx := tb2dIndex(x+k, w, wrap)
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
				sy := tb2dIndex(y+k, h, wrap)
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

func tb2dGaussian(src []float64, w, h int, sigma float64, wrap bool) []float64 {
	kernel := tb2dGaussianKernel(sigma)
	return tb2dConvolveSeparable(src, w, h, kernel, wrap)
}

func tb2dBox(src []float64, w, h int, radius float64, iterations int, wrap bool) []float64 {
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
	cur := src
	for range iterations {
		cur = tb2dConvolveSeparable(cur, w, h, kernel, wrap)
	}
	return cur
}

func tb2dSampleBilinear(src []float64, w, h int, fx, fy float64, wrap bool) (r, g, b, a float64) {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tb2dIndex(x0, w, wrap)
	ix1 := tb2dIndex(x0+1, w, wrap)
	iy0 := tb2dIndex(y0, h, wrap)
	iy1 := tb2dIndex(y0+1, h, wrap)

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

func tb2dMotion(src []float64, w, h int, radius, angleDeg float64, samples int, wrap bool) []float64 {
	rad := angleDeg * math.Pi / 180.0
	dx := math.Cos(rad)
	dy := math.Sin(rad)

	invSamples := 1.0 / float64(samples)
	denom := float64(samples - 1)
	offsetsX := make([]float64, samples)
	offsetsY := make([]float64, samples)
	for s := range samples {
		t := (float64(s)/denom - 0.5) * radius
		offsetsX[s] = t * dx
		offsetsY[s] = t * dy
	}

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		fy := float64(y)
		for x := range w {
			fx := float64(x)
			var sr, sg, sb, sa float64
			for s := range samples {
				r, g, b, a := tb2dSampleBilinear(src, w, h, fx+offsetsX[s], fy+offsetsY[s], wrap)
				sr += r
				sg += g
				sb += b
				sa += a
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr * invSamples
			dst[outOff+1] = sg * invSamples
			dst[outOff+2] = sb * invSamples
			dst[outOff+3] = sa * invSamples
		}
	}
	return dst
}

func tb2dZoom(src []float64, w, h int, centerX, centerY, strength float64, samples int, wrap bool) []float64 {
	cx := centerX * float64(w-1)
	cy := centerY * float64(h-1)

	invSamples := 1.0 / float64(samples)
	denom := float64(samples - 1)
	scales := make([]float64, samples)
	for s := range samples {
		scales[s] = 1.0 - strength*(float64(s)/denom)
	}

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		vy := float64(y) - cy
		for x := range w {
			vx := float64(x) - cx
			var sr, sg, sb, sa float64
			for s := range samples {
				sc := scales[s]
				r, g, b, a := tb2dSampleBilinear(src, w, h, cx+vx*sc, cy+vy*sc, wrap)
				sr += r
				sg += g
				sb += b
				sa += a
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr * invSamples
			dst[outOff+1] = sg * invSamples
			dst[outOff+2] = sb * invSamples
			dst[outOff+3] = sa * invSamples
		}
	}
	return dst
}

func tb2dSpin(src []float64, w, h int, centerX, centerY, angleDeg float64, samples int, wrap bool) []float64 {
	cx := centerX * float64(w-1)
	cy := centerY * float64(h-1)
	arcRad := angleDeg * math.Pi / 180.0

	invSamples := 1.0 / float64(samples)
	denom := float64(samples - 1)
	cosT := make([]float64, samples)
	sinT := make([]float64, samples)
	for s := range samples {
		theta := (float64(s)/denom - 0.5) * arcRad
		cosT[s] = math.Cos(theta)
		sinT[s] = math.Sin(theta)
	}

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		vy := float64(y) - cy
		for x := range w {
			vx := float64(x) - cx
			var sr, sg, sb, sa float64
			for s := range samples {
				sx := cx + vx*cosT[s] - vy*sinT[s]
				sy := cy + vx*sinT[s] + vy*cosT[s]
				r, g, b, a := tb2dSampleBilinear(src, w, h, sx, sy, wrap)
				sr += r
				sg += g
				sb += b
				sa += a
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr * invSamples
			dst[outOff+1] = sg * invSamples
			dst[outOff+2] = sb * invSamples
			dst[outOff+3] = sa * invSamples
		}
	}
	return dst
}

func tb2dComputeMeanDelta(in, out *image.NRGBA, w, h int) float64 {
	const inv255 = 1.0 / 255.0
	sum := 0.0
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			dr := math.Abs(float64(out.Pix[dOff+0])-float64(in.Pix[sOff+0])) * inv255
			dg := math.Abs(float64(out.Pix[dOff+1])-float64(in.Pix[sOff+1])) * inv255
			db := math.Abs(float64(out.Pix[dOff+2])-float64(in.Pix[sOff+2])) * inv255
			da := math.Abs(float64(out.Pix[dOff+3])-float64(in.Pix[sOff+3])) * inv255
			sum += (dr + dg + db + da) * 0.25
		}
	}
	return sum / float64(w*h)
}

func tb2dRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
