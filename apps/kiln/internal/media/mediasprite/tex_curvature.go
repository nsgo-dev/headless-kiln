package mediasprite

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported output modes for TexCurvature.
const (
	TexCurvatureModeBoth    = "both"
	TexCurvatureModeConvex  = "convex"
	TexCurvatureModeConcave = "concave"

	TexCurvatureMinRadius = 1
	TexCurvatureMaxRadius = 16
)

// TexCurvatureOptions configures TexCurvature and TexCurvatureFile.
type TexCurvatureOptions struct {
	Mode       string
	Strength   float64
	Radius     int
	MultiScale bool
	FlipY      bool
	Wrap       bool
	Blur       float64
	Invert     bool
}

// DefaultTexCurvatureOptions returns the default options for normal-to-curvature extraction.
func DefaultTexCurvatureOptions() TexCurvatureOptions {
	return TexCurvatureOptions{
		Mode:       TexCurvatureModeBoth,
		Strength:   1.0,
		Radius:     1,
		MultiScale: false,
		FlipY:      false,
		Wrap:       true,
		Blur:       0,
		Invert:     false,
	}
}

// TexCurvatureReport summarizes a completed normal-to-curvature mask generation.
type TexCurvatureReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Mode            string  `json:"mode"`
	Strength        float64 `json:"strength"`
	Radius          int     `json:"radius"`
	MultiScale      bool    `json:"multiScale"`
	FlipY           bool    `json:"flipY"`
	Wrap            bool    `json:"wrap"`
	Blur            float64 `json:"blur"`
	Invert          bool    `json:"invert"`
	MinValue        float64 `json:"minValue"`
	MaxValue        float64 `json:"maxValue"`
	MeanValue       float64 `json:"meanValue"`
	ConvexFraction  float64 `json:"convexFraction"`
	ConcaveFraction float64 `json:"concaveFraction"`
}

type tcrvMapResolved struct {
	mode       string
	strength   float64
	radius     int
	multiScale bool
	flipY      bool
	wrap       bool
	blur       float64
	invert     bool
}

// TexCurvature derives a deterministic grayscale curvature, convex edge-wear,
// or concave cavity mask from a tangent-space normal map.
func TexCurvature(img image.Image, opts TexCurvatureOptions) (*image.NRGBA, TexCurvatureReport, error) {
	if img == nil {
		return nil, TexCurvatureReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexCurvatureReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcrvMapResolveOptions(opts)
	if err != nil {
		return nil, TexCurvatureReport{}, err
	}

	n := w * h
	nxBuf := make([]float64, n)
	nyBuf := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			nx := (float64(in.Pix[po+0])/255.0)*2.0 - 1.0
			ny := (float64(in.Pix[po+1])/255.0)*2.0 - 1.0
			if cfg.flipY {
				ny = -ny
			}
			nxBuf[row+x] = nx
			nyBuf[row+x] = ny
		}
	}

	scales := tcrvMapScales(cfg.radius, cfg.multiScale)
	raw := make([]float64, n)
	for _, r := range scales {
		tcrvMapAccumDivergence(raw, nxBuf, nyBuf, w, h, r, cfg.wrap)
	}
	invScales := 1.0 / float64(len(scales))
	for i := range n {
		raw[i] *= invScales
	}

	const tcrvMapDeadband = 1e-5
	convexCount := 0
	concaveCount := 0
	values := make([]float64, n)
	for i := range n {
		c := raw[i]
		if c > tcrvMapDeadband {
			convexCount++
		} else if c < -tcrvMapDeadband {
			concaveCount++
		}
		switch cfg.mode {
		case TexCurvatureModeBoth:
			values[i] = mediatexpack.Clamp01(0.5 + 0.5*c*cfg.strength)
		case TexCurvatureModeConvex:
			values[i] = mediatexpack.Clamp01(c * cfg.strength)
		case TexCurvatureModeConcave:
			values[i] = mediatexpack.Clamp01(-c * cfg.strength)
		}
	}

	if cfg.blur > 0 {
		values = GaussianBlurField(values, w, h, cfg.blur, cfg.wrap)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	minVal := 1.0
	maxVal := 0.0
	sumVal := 0.0

	for y := range h {
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			v := values[row+x]
			if cfg.invert {
				v = 1.0 - v
			}
			q := mediatexpack.QuantizeU8(v)
			qf := float64(q) / 255.0
			if qf < minVal {
				minVal = qf
			}
			if qf > maxVal {
				maxVal = qf
			}
			sumVal += qf

			dOff := dRow + x*4
			out.Pix[dOff+0] = q
			out.Pix[dOff+1] = q
			out.Pix[dOff+2] = q
			out.Pix[dOff+3] = 255
		}
	}

	report := TexCurvatureReport{
		Width:           w,
		Height:          h,
		Mode:            cfg.mode,
		Strength:        cfg.strength,
		Radius:          cfg.radius,
		MultiScale:      cfg.multiScale,
		FlipY:           cfg.flipY,
		Wrap:            cfg.wrap,
		Blur:            cfg.blur,
		Invert:          cfg.invert,
		MinValue:        tcrvMapRound6(minVal),
		MaxValue:        tcrvMapRound6(maxVal),
		MeanValue:       tcrvMapRound6(sumVal / float64(n)),
		ConvexFraction:  tcrvMapRound6(float64(convexCount) / float64(n)),
		ConcaveFraction: tcrvMapRound6(float64(concaveCount) / float64(n)),
	}
	return out, report, nil
}

// TexCurvatureFile reads a tangent-space normal map from inPath, generates a
// curvature mask with TexCurvature, and writes the grayscale RGBA PNG to outPath.
func TexCurvatureFile(inPath, outPath string, opts TexCurvatureOptions) (TexCurvatureReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCurvatureReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexCurvatureReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcrvMapResolveOptions(opts); err != nil {
		return TexCurvatureReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexCurvatureReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexCurvatureReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexCurvatureReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexCurvature(src, opts)
	if err != nil {
		return TexCurvatureReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexCurvatureReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexCurvatureReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcrvMapResolveOptions(opts TexCurvatureOptions) (tcrvMapResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexCurvatureModeBoth
	}
	switch mode {
	case TexCurvatureModeBoth, TexCurvatureModeConvex, TexCurvatureModeConcave:
	default:
		return tcrvMapResolved{}, fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexCurvatureModeBoth, TexCurvatureModeConvex, TexCurvatureModeConcave, opts.Mode)
	}

	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength <= 0 {
		return tcrvMapResolved{}, fmt.Errorf("media: strength must be greater than 0, got %v", opts.Strength)
	}
	if opts.Radius < TexCurvatureMinRadius || opts.Radius > TexCurvatureMaxRadius {
		return tcrvMapResolved{}, fmt.Errorf("media: radius must be between %d and %d, got %d",
			TexCurvatureMinRadius, TexCurvatureMaxRadius, opts.Radius)
	}
	if math.IsNaN(opts.Blur) || math.IsInf(opts.Blur, 0) || opts.Blur < 0 {
		return tcrvMapResolved{}, fmt.Errorf("media: blur must be >= 0, got %v", opts.Blur)
	}

	return tcrvMapResolved{
		mode:       mode,
		strength:   opts.Strength,
		radius:     opts.Radius,
		multiScale: opts.MultiScale,
		flipY:      opts.FlipY,
		wrap:       opts.Wrap,
		blur:       opts.Blur,
		invert:     opts.Invert,
	}, nil
}

func tcrvMapScales(radius int, multiScale bool) []int {
	if !multiScale {
		return []int{radius}
	}
	var scales []int
	for r := 1; r <= radius; r *= 2 {
		scales = append(scales, r)
	}
	return scales
}

// tcrvMapAccumDivergence accumulates tangent-space normal divergence
// div(nx, ny) = d(nx)/dx + d(ny)/dy_gl into dst using step radius r.
// In OpenGL (+Y up) coordinates, +y_gl points upward (smaller image y), so
// outward-pointing convex bumps produce positive divergence and inward-pointing
// concave pits produce negative divergence.
func tcrvMapAccumDivergence(dst, nxBuf, nyBuf []float64, w, h, step int, wrap bool) {
	for y := range h {
		row := y * w
		yUp := tcrvMapCoord(y-step, h, wrap) * w
		yDn := tcrvMapCoord(y+step, h, wrap) * w
		for x := range w {
			xL := tcrvMapCoord(x-step, w, wrap)
			xR := tcrvMapCoord(x+step, w, wrap)
			dNx := nxBuf[row+xR] - nxBuf[row+xL]
			dNyGL := nyBuf[yUp+x] - nyBuf[yDn+x]
			dst[row+x] += 0.25 * (dNx + dNyGL)
		}
	}
}

// GaussianBlurField blurs a w x h field of values in [0, 1] with a separable Gaussian of standard deviation sigma pixels, wrapping around the borders when wrap is set and clamping to them otherwise, and clamps the result to [0, 1].
func GaussianBlurField(src []float64, w, h int, sigma float64, wrap bool) []float64 {
	half := max(1, int(math.Ceil(3.0*sigma)))
	kernel := make([]float64, 2*half+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	sum := 0.0
	for k := -half; k <= half; k++ {
		wt := math.Exp(-float64(k*k) * inv2s2)
		kernel[k+half] = wt
		sum += wt
	}
	invSum := 1.0 / sum
	for i := range kernel {
		kernel[i] *= invSum
	}

	n := w * h
	horiz := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for k := -half; k <= half; k++ {
				sx := tcrvMapCoord(x+k, w, wrap)
				acc += src[row+sx] * kernel[k+half]
			}
			horiz[row+x] = acc
		}
	}

	out := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for k := -half; k <= half; k++ {
				sy := tcrvMapCoord(y+k, h, wrap)
				acc += horiz[sy*w+x] * kernel[k+half]
			}
			out[row+x] = mediatexpack.Clamp01(acc)
		}
	}
	return out
}

func tcrvMapCoord(i, n int, wrap bool) int {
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

func tcrvMapRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
