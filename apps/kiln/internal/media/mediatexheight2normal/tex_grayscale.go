package mediatexheight2normal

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

// Supported grayscale conversion modes for TexGrayscale and TexGrayscaleFile.
const (
	TexGrayscaleModeLuma709   = "luma709"
	TexGrayscaleModeLuma601   = "luma601"
	TexGrayscaleModeAverage   = "average"
	TexGrayscaleModeLightness = "lightness"
	TexGrayscaleModeMax       = "max"
	TexGrayscaleModeMin       = "min"
	TexGrayscaleModeWeights   = "weights"
)

const (
	tgryRec709R = 0.2126
	tgryRec709G = 0.7152
	tgryRec709B = 0.0722

	tgryRec601R = 0.299
	tgryRec601G = 0.587
	tgryRec601B = 0.114
)

// TexGrayscaleOptions configures TexGrayscale and TexGrayscaleFile.
// Start from DefaultTexGrayscaleOptions when overriding individual fields.
type TexGrayscaleOptions struct {
	Mode          string
	Weights       [3]float64
	AutoNormalize bool
	Invert        bool
	Tint          string
	PreserveAlpha bool
}

// DefaultTexGrayscaleOptions returns grayscale conversion options with defaults set.
func DefaultTexGrayscaleOptions() TexGrayscaleOptions {
	return TexGrayscaleOptions{
		Mode:          TexGrayscaleModeLuma709,
		Weights:       [3]float64{tgryRec709R, tgryRec709G, tgryRec709B},
		AutoNormalize: false,
		Invert:        false,
		Tint:          "",
		PreserveAlpha: true,
	}
}

// TexGrayscaleReport summarizes a completed grayscale conversion pass.
type TexGrayscaleReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Mode          string  `json:"mode"`
	AutoNormalize bool    `json:"autoNormalize"`
	Invert        bool    `json:"invert"`
	MinBefore     float64 `json:"minBefore"`
	MaxBefore     float64 `json:"maxBefore"`
	MinAfter      float64 `json:"minAfter"`
	MaxAfter      float64 `json:"maxAfter"`
	MeanAfter     float64 `json:"meanAfter"`
}

type tgryResolved struct {
	mode          string
	weights       [3]float64
	autoNormalize bool
	invert        bool
	hasTint       bool
	tintR         float64
	tintG         float64
	tintB         float64
	preserveAlpha bool
}

// TexGrayscale converts img into an 8-bit NRGBA monochrome or tinted grayscale
// image using perceptual luminance, channel statistics, or custom RGB weights,
// with optional linear auto-normalization, inversion, and alpha preservation.
func TexGrayscale(img image.Image, opts TexGrayscaleOptions) (*image.NRGBA, TexGrayscaleReport, error) {
	if img == nil {
		return nil, TexGrayscaleReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexGrayscaleReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tgryResolveOptions(opts)
	if err != nil {
		return nil, TexGrayscaleReport{}, err
	}

	n := w * h
	vals := make([]float64, n)
	minBefore := math.Inf(1)
	maxBefore := math.Inf(-1)

	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0

			v := mediatexpack.Clamp01(tgryEvalPixel(cfg.mode, cfg.weights, r, g, b))
			vals[row+x] = v
			if v < minBefore {
				minBefore = v
			}
			if v > maxBefore {
				maxBefore = v
			}
		}
	}

	span := maxBefore - minBefore
	doNorm := cfg.autoNormalize && span > 1e-12

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	minAfter := math.Inf(1)
	maxAfter := math.Inf(-1)
	sumAfter := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			v := vals[row+x]
			if doNorm {
				v = mediatexpack.Clamp01((v - minBefore) / span)
			}
			if cfg.invert {
				v = 1.0 - v
			}

			if v < minAfter {
				minAfter = v
			}
			if v > maxAfter {
				maxAfter = v
			}
			sumAfter += v

			dOff := dRow + x*4
			if cfg.hasTint {
				out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v * cfg.tintR))
				out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v * cfg.tintG))
				out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v * cfg.tintB))
			} else {
				q := mediatexpack.QuantizeU8(v)
				out.Pix[dOff+0] = q
				out.Pix[dOff+1] = q
				out.Pix[dOff+2] = q
			}
			if cfg.preserveAlpha {
				out.Pix[dOff+3] = in.Pix[sRow+x*4+3]
			} else {
				out.Pix[dOff+3] = 255
			}
		}
	}

	report := TexGrayscaleReport{
		Width:         w,
		Height:        h,
		Mode:          cfg.mode,
		AutoNormalize: cfg.autoNormalize,
		Invert:        cfg.invert,
		MinBefore:     tgryRound6(minBefore),
		MaxBefore:     tgryRound6(maxBefore),
		MinAfter:      tgryRound6(minAfter),
		MaxAfter:      tgryRound6(maxAfter),
		MeanAfter:     tgryRound6(sumAfter / float64(n)),
	}
	return out, report, nil
}

// TexGrayscaleFile reads an input image from inPath, applies TexGrayscale, and
// writes the 8-bit NRGBA PNG result to outPath.
func TexGrayscaleFile(inPath, outPath string, opts TexGrayscaleOptions) (TexGrayscaleReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexGrayscaleReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexGrayscaleReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tgryResolveOptions(opts); err != nil {
		return TexGrayscaleReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexGrayscaleReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexGrayscaleReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexGrayscaleReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexGrayscale(src, opts)
	if err != nil {
		return TexGrayscaleReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexGrayscaleReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexGrayscaleReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tgryResolveOptions(opts TexGrayscaleOptions) (tgryResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexGrayscaleModeLuma709
	}
	switch mode {
	case TexGrayscaleModeLuma709,
		TexGrayscaleModeLuma601,
		TexGrayscaleModeAverage,
		TexGrayscaleModeLightness,
		TexGrayscaleModeMax,
		TexGrayscaleModeMin,
		TexGrayscaleModeWeights:
	default:
		return tgryResolved{}, fmt.Errorf("media: mode must be luma709, luma601, average, lightness, max, min, or weights, got %q", opts.Mode)
	}

	for i, w := range opts.Weights {
		if math.IsNaN(w) || math.IsInf(w, 0) {
			return tgryResolved{}, fmt.Errorf("media: weights[%d] must be finite, got %v", i, w)
		}
	}

	var hasTint bool
	var tr, tg, tb float64
	if tintStr := strings.TrimSpace(opts.Tint); tintStr != "" {
		var err error
		tr, tg, tb, err = tgryParseHexRRGGBB(tintStr)
		if err != nil {
			return tgryResolved{}, fmt.Errorf("media: tint %w", err)
		}
		hasTint = true
	}

	return tgryResolved{
		mode:          mode,
		weights:       opts.Weights,
		autoNormalize: opts.AutoNormalize,
		invert:        opts.Invert,
		hasTint:       hasTint,
		tintR:         tr,
		tintG:         tg,
		tintB:         tb,
		preserveAlpha: opts.PreserveAlpha,
	}, nil
}

func tgryEvalPixel(mode string, weights [3]float64, r, g, b float64) float64 {
	switch mode {
	case TexGrayscaleModeLuma709:
		return tgryRec709R*r + tgryRec709G*g + tgryRec709B*b
	case TexGrayscaleModeLuma601:
		return tgryRec601R*r + tgryRec601G*g + tgryRec601B*b
	case TexGrayscaleModeAverage:
		return (r + g + b) / 3.0
	case TexGrayscaleModeLightness:
		maxC := math.Max(r, math.Max(g, b))
		minC := math.Min(r, math.Min(g, b))
		return 0.5 * (maxC + minC)
	case TexGrayscaleModeMax:
		return math.Max(r, math.Max(g, b))
	case TexGrayscaleModeMin:
		return math.Min(r, math.Min(g, b))
	case TexGrayscaleModeWeights:
		return weights[0]*r + weights[1]*g + weights[2]*b
	default:
		return tgryRec709R*r + tgryRec709G*g + tgryRec709B*b
	}
}

func tgryParseHexRRGGBB(raw string) (float64, float64, float64, error) {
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

func tgryRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
