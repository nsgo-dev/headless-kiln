package mediatexfoam

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported extraction modes for TexEmissive and TexEmissiveFile.
const (
	TexEmissiveModeLuma   = "luma"
	TexEmissiveModeChroma = "chroma"
	TexEmissiveModeColor  = "color"
)

const (
	temsDefaultThreshold    = 0.75
	temsDefaultSoftness     = 0.1
	temsDefaultMinSat       = 0.4
	temsDefaultColor        = "#00ffff"
	temsDefaultTolerance    = 0.25
	temsMaxTolerance        = 1.74
	temsDefaultIntensity    = 1.0
	temsDefaultGlowRadius   = 0.0
	temsDefaultGlowStrength = 0.5
	temsEmissiveLumaCutoff  = 0.01
)

// TexEmissiveOptions configures TexEmissive and TexEmissiveFile.
// Start from DefaultTexEmissiveOptions when overriding individual fields.
type TexEmissiveOptions struct {
	Mode         string
	Threshold    float64
	Softness     float64
	MinSat       float64
	Color        string
	Tolerance    float64
	Tint         string
	Intensity    float64
	GlowRadius   float64
	GlowStrength float64
	Wrap         bool
}

// DefaultTexEmissiveOptions returns emissive extraction options with defaults set.
func DefaultTexEmissiveOptions() TexEmissiveOptions {
	return TexEmissiveOptions{
		Mode:         TexEmissiveModeLuma,
		Threshold:    temsDefaultThreshold,
		Softness:     temsDefaultSoftness,
		MinSat:       temsDefaultMinSat,
		Color:        temsDefaultColor,
		Tolerance:    temsDefaultTolerance,
		Tint:         "",
		Intensity:    temsDefaultIntensity,
		GlowRadius:   temsDefaultGlowRadius,
		GlowStrength: temsDefaultGlowStrength,
		Wrap:         true,
	}
}

// TexEmissiveReport summarizes a completed PBR emissive map extraction pass.
type TexEmissiveReport struct {
	Input            string  `json:"input,omitempty"`
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Threshold        float64 `json:"threshold"`
	EmissiveFraction float64 `json:"emissiveFraction"`
	MeanLuminance    float64 `json:"meanLuminance"`
	PeakLuminance    float64 `json:"peakLuminance"`
}

type temsResolved struct {
	mode         string
	threshold    float64
	softness     float64
	minSat       float64
	colorR       float64
	colorG       float64
	colorB       float64
	tolerance    float64
	hasTint      bool
	tintR        float64
	tintG        float64
	tintB        float64
	intensity    float64
	glowRadius   float64
	glowStrength float64
	wrap         bool
}

// TexEmissive extracts an opaque 8-bit RGBA PBR emissive map from img using
// Rec.709 luminance, high-saturation chroma, or Euclidean RGB color keying,
// with optional tinting, intensity scaling, and separable Gaussian glow halos.
func TexEmissive(img image.Image, opts TexEmissiveOptions) (*image.NRGBA, TexEmissiveReport, error) {
	if img == nil {
		return nil, TexEmissiveReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexEmissiveReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := temsResolveOptions(opts)
	if err != nil {
		return nil, TexEmissiveReport{}, err
	}

	n := w * h
	baseR := make([]float64, n)
	baseG := make([]float64, n)
	baseB := make([]float64, n)

	lumaEdge0 := math.Max(0.0, cfg.threshold-cfg.softness)
	satEdge0 := math.Max(0.0, cfg.minSat-cfg.softness)

	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			a := float64(in.Pix[po+3]) / 255.0
			if a <= 0 {
				continue
			}
			r := (float64(in.Pix[po+0]) / 255.0) * a
			g := (float64(in.Pix[po+1]) / 255.0) * a
			b := (float64(in.Pix[po+2]) / 255.0) * a

			var weight float64
			switch cfg.mode {
			case TexEmissiveModeLuma:
				luma := temsLuma(r, g, b)
				weight = temsThresholdWeight(luma, lumaEdge0, cfg.threshold, cfg.softness)
			case TexEmissiveModeChroma:
				luma := temsLuma(r, g, b)
				wLuma := temsThresholdWeight(luma, lumaEdge0, cfg.threshold, cfg.softness)
				if wLuma <= 0 {
					continue
				}
				sat := temsSaturation(r, g, b)
				wSat := temsThresholdWeight(sat, satEdge0, cfg.minSat, cfg.softness)
				weight = wLuma * wSat
			case TexEmissiveModeColor:
				dr := r - cfg.colorR
				dg := g - cfg.colorG
				db := b - cfg.colorB
				dist := math.Sqrt(dr*dr + dg*dg + db*db)
				if cfg.softness <= 0 {
					if dist <= cfg.tolerance {
						weight = 1.0
					}
				} else {
					weight = 1.0 - temsSmoothstep(cfg.tolerance, cfg.tolerance+cfg.softness, dist)
				}
			}

			if weight <= 0 {
				continue
			}

			er := r * weight
			eg := g * weight
			eb := b * weight
			if cfg.hasTint {
				er *= cfg.tintR
				eg *= cfg.tintG
				eb *= cfg.tintB
			}
			idx := row + x
			baseR[idx] = er * cfg.intensity
			baseG[idx] = eg * cfg.intensity
			baseB[idx] = eb * cfg.intensity
		}
	}

	var glowR, glowG, glowB []float64
	if cfg.glowRadius > 0 && cfg.glowStrength > 0 {
		kernel := temsGaussianKernel(cfg.glowRadius)
		glowR = temsSeparableBlur(baseR, w, h, kernel, cfg.wrap)
		glowG = temsSeparableBlur(baseG, w, h, kernel, cfg.wrap)
		glowB = temsSeparableBlur(baseB, w, h, kernel, cfg.wrap)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	emissiveCount := 0
	sumLuma := 0.0
	peakLuma := 0.0

	for y := range h {
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			dOff := dRow + x*4

			fr := baseR[idx]
			fg := baseG[idx]
			fb := baseB[idx]
			if glowR != nil {
				fr += glowR[idx] * cfg.glowStrength
				fg += glowG[idx] * cfg.glowStrength
				fb += glowB[idx] * cfg.glowStrength
			}

			qr := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fr))
			qg := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fg))
			qb := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fb))
			out.Pix[dOff+0] = qr
			out.Pix[dOff+1] = qg
			out.Pix[dOff+2] = qb
			out.Pix[dOff+3] = 255

			luma := temsLuma(float64(qr)/255.0, float64(qg)/255.0, float64(qb)/255.0)
			if luma > temsEmissiveLumaCutoff {
				emissiveCount++
			}
			sumLuma += luma
			if luma > peakLuma {
				peakLuma = luma
			}
		}
	}

	report := TexEmissiveReport{
		Width:            w,
		Height:           h,
		Mode:             cfg.mode,
		Threshold:        cfg.threshold,
		EmissiveFraction: temsRound6(float64(emissiveCount) / float64(n)),
		MeanLuminance:    temsRound6(sumLuma / float64(n)),
		PeakLuminance:    temsRound6(peakLuma),
	}
	return out, report, nil
}

// TexEmissiveFile reads an input image from inPath, applies TexEmissive, and
// writes the opaque 8-bit RGBA PNG result to outPath.
func TexEmissiveFile(inPath, outPath string, opts TexEmissiveOptions) (TexEmissiveReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexEmissiveReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexEmissiveReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := temsResolveOptions(opts); err != nil {
		return TexEmissiveReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexEmissiveReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexEmissiveReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexEmissiveReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexEmissive(src, opts)
	if err != nil {
		return TexEmissiveReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexEmissiveReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexEmissiveReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func temsResolveOptions(opts TexEmissiveOptions) (temsResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexEmissiveModeLuma
	}
	switch mode {
	case TexEmissiveModeLuma, TexEmissiveModeChroma, TexEmissiveModeColor:
	default:
		return temsResolved{}, fmt.Errorf("media: mode must be luma, chroma, or color, got %q", opts.Mode)
	}

	if !temsFiniteInRange(opts.Threshold, 0, 1) {
		return temsResolved{}, fmt.Errorf("media: threshold must be in [0, 1], got %v", opts.Threshold)
	}
	if !temsFiniteInRange(opts.Softness, 0, 1) {
		return temsResolved{}, fmt.Errorf("media: softness must be in [0, 1], got %v", opts.Softness)
	}
	if !temsFiniteInRange(opts.MinSat, 0, 1) {
		return temsResolved{}, fmt.Errorf("media: min-sat must be in [0, 1], got %v", opts.MinSat)
	}
	if math.IsNaN(opts.Tolerance) || math.IsInf(opts.Tolerance, 0) || opts.Tolerance <= 0 || opts.Tolerance > temsMaxTolerance {
		return temsResolved{}, fmt.Errorf("media: tolerance must be in (0, 1.74], got %v", opts.Tolerance)
	}
	if math.IsNaN(opts.Intensity) || math.IsInf(opts.Intensity, 0) || opts.Intensity <= 0 {
		return temsResolved{}, fmt.Errorf("media: intensity must be > 0, got %v", opts.Intensity)
	}
	if math.IsNaN(opts.GlowRadius) || math.IsInf(opts.GlowRadius, 0) || opts.GlowRadius < 0 {
		return temsResolved{}, fmt.Errorf("media: glow-radius must be >= 0, got %v", opts.GlowRadius)
	}
	if math.IsNaN(opts.GlowStrength) || math.IsInf(opts.GlowStrength, 0) || opts.GlowStrength < 0 {
		return temsResolved{}, fmt.Errorf("media: glow-strength must be >= 0, got %v", opts.GlowStrength)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = temsDefaultColor
	}
	cr, cg, cb, err := temsParseHexRRGGBB(colorStr)
	if err != nil {
		return temsResolved{}, fmt.Errorf("media: color %w", err)
	}

	var hasTint bool
	var tr, tg, tb float64
	if tintStr := strings.TrimSpace(opts.Tint); tintStr != "" {
		tr, tg, tb, err = temsParseHexRRGGBB(tintStr)
		if err != nil {
			return temsResolved{}, fmt.Errorf("media: tint %w", err)
		}
		hasTint = true
	}

	return temsResolved{
		mode:         mode,
		threshold:    opts.Threshold,
		softness:     opts.Softness,
		minSat:       opts.MinSat,
		colorR:       cr,
		colorG:       cg,
		colorB:       cb,
		tolerance:    opts.Tolerance,
		hasTint:      hasTint,
		tintR:        tr,
		tintG:        tg,
		tintB:        tb,
		intensity:    opts.Intensity,
		glowRadius:   opts.GlowRadius,
		glowStrength: opts.GlowStrength,
		wrap:         opts.Wrap,
	}, nil
}

func temsFiniteInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func temsParseHexRRGGBB(raw string) (float64, float64, float64, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, fmt.Errorf("must be a #RRGGBB hex string, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("must be a #RRGGBB hex string, got %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return r, g, b, nil
}

func temsLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func temsSaturation(r, g, b float64) float64 {
	maxC := math.Max(r, math.Max(g, b))
	if maxC <= 1e-12 {
		return 0
	}
	minC := math.Min(r, math.Min(g, b))
	return (maxC - minC) / maxC
}

func temsThresholdWeight(val, edge0, threshold, softness float64) float64 {
	if threshold <= 0 {
		return 1.0
	}
	if softness <= 0 || edge0 >= threshold {
		if val >= threshold {
			return 1.0
		}
		return 0.0
	}
	return temsSmoothstep(edge0, threshold, val)
}

func temsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge0 {
			return 1.0
		}
		return 0.0
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func temsGaussianKernel(sigma float64) []float64 {
	half := int(math.Ceil(3.0 * sigma))
	if half < 1 {
		half = 1
	}
	k := make([]float64, 2*half+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	sum := 0.0
	for i := -half; i <= half; i++ {
		w := math.Exp(-float64(i*i) * inv2s2)
		k[i+half] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range k {
		k[i] *= invSum
	}
	return k
}

func temsCoord(i, n int, wrap bool) int {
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

func temsSeparableBlur(src []float64, w, h int, kernel []float64, wrap bool) []float64 {
	half := len(kernel) / 2
	tmp := make([]float64, len(src))
	dst := make([]float64, len(src))

	// Horizontal pass.
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for k := -half; k <= half; k++ {
				sx := temsCoord(x+k, w, wrap)
				acc += src[row+sx] * kernel[k+half]
			}
			tmp[row+x] = acc
		}
	}

	// Vertical pass.
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for k := -half; k <= half; k++ {
				sy := temsCoord(y+k, h, wrap)
				acc += tmp[sy*w+x] * kernel[k+half]
			}
			dst[row+x] = acc
		}
	}

	return dst
}

func temsRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
