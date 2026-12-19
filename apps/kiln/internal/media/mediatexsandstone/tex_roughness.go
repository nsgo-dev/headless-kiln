package mediatexsandstone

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexRoughnessOptions configures TexRoughness and TexRoughnessFile.
//
// Preset defaults apply whenever MinSet, MaxSet, or VarianceWeightSet is false.
// For the default "custom" preset, non-zero Min, Max, or VarianceWeight values
// are honored directly; set the corresponding *Set flag to explicitly override
// a preset bound or to pass 0.
type TexRoughnessOptions struct {
	Preset            string
	Min               float64
	MinSet            bool
	Max               float64
	MaxSet            bool
	VarianceWeight    float64
	VarianceWeightSet bool
	Radius            int
	RadiusSet         bool
	Contrast          float64
	ContrastSet       bool
	InvertLuma        bool
	InvertLumaSet     bool
	Smoothness        bool
	Wrap              bool
	WrapSet           bool
}

// DefaultTexRoughnessOptions returns physically-plausible roughness synthesis defaults.
func DefaultTexRoughnessOptions() TexRoughnessOptions {
	return TexRoughnessOptions{
		Preset:         "custom",
		Min:            0.15,
		Max:            0.85,
		VarianceWeight: 0.30,
		Radius:         2,
		RadiusSet:      true,
		Contrast:       1.0,
		ContrastSet:    true,
		InvertLuma:     true,
		InvertLumaSet:  true,
		Smoothness:     false,
		Wrap:           true,
		WrapSet:        true,
	}
}

// TexRoughnessReport summarizes a completed PBR roughness or smoothness synthesis.
type TexRoughnessReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Preset         string  `json:"preset"`
	Min            float64 `json:"min"`
	Max            float64 `json:"max"`
	VarianceWeight float64 `json:"varianceWeight"`
	Radius         int     `json:"radius"`
	Contrast       float64 `json:"contrast"`
	InvertLuma     bool    `json:"invertLuma"`
	Smoothness     bool    `json:"smoothness"`
	Wrap           bool    `json:"wrap"`
	ActualMin      float64 `json:"actualMin"`
	ActualMax      float64 `json:"actualMax"`
	MeanValue      float64 `json:"meanValue"`
}

type trghRoughnessPreset struct {
	min            float64
	max            float64
	varianceWeight float64
}

var trghRoughnessPresets = map[string]trghRoughnessPreset{
	"custom":  {min: 0.15, max: 0.85, varianceWeight: 0.30},
	"metal":   {min: 0.12, max: 0.45, varianceWeight: 0.45},
	"stone":   {min: 0.60, max: 0.95, varianceWeight: 0.35},
	"wood":    {min: 0.35, max: 0.80, varianceWeight: 0.30},
	"plastic": {min: 0.20, max: 0.55, varianceWeight: 0.20},
	"fabric":  {min: 0.75, max: 0.98, varianceWeight: 0.25},
	"wet":     {min: 0.04, max: 0.30, varianceWeight: 0.35},
}

// ListTexRoughnessPresets returns the supported material preset names in canonical order.
func ListTexRoughnessPresets() []string {
	return []string{"custom", "metal", "stone", "wood", "plastic", "fabric", "wet"}
}

type trghRoughnessResolved struct {
	preset         string
	min            float64
	max            float64
	varianceWeight float64
	radius         int
	contrast       float64
	invertLuma     bool
	smoothness     bool
	wrap           bool
}

// TexRoughness synthesizes a physically bounded PBR roughness (or Unity smoothness)
// grayscale RGBA map from an albedo or height texture.
func TexRoughness(img image.Image, opts TexRoughnessOptions) (*image.NRGBA, TexRoughnessReport, error) {
	if img == nil {
		return nil, TexRoughnessReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexRoughnessReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := trghRoughnessResolveOptions(opts)
	if err != nil {
		return nil, TexRoughnessReport{}, err
	}

	n := w * h
	luma := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			luma[row+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}

	var localStd []float64
	if cfg.varianceWeight > 0 {
		localStd = trghRoughnessLocalStdDev(luma, w, h, cfg.radius, cfg.wrap)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	span := cfg.max - cfg.min
	baseWeight := 1.0 - cfg.varianceWeight

	sumVal := 0.0
	actualMin := 1.0
	actualMax := 0.0

	for y := range h {
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			base := luma[idx]
			if cfg.invertLuma {
				base = 1.0 - base
			}

			signal := base
			if cfg.varianceWeight > 0 {
				// Standard deviation of values in [0, 1] is bounded by 0.5 (Popoviciu).
				normStd := mediatexpack.Clamp01(localStd[idx] * 2.0)
				signal = baseWeight*base + cfg.varianceWeight*normStd
			}

			if cfg.contrast != 1.0 {
				signal = mediatexpack.Clamp01((signal-0.5)*cfg.contrast + 0.5)
			} else {
				signal = mediatexpack.Clamp01(signal)
			}

			rough := cfg.min + signal*span
			if rough < cfg.min {
				rough = cfg.min
			}
			if rough > cfg.max {
				rough = cfg.max
			}

			val := rough
			if cfg.smoothness {
				val = 1.0 - rough
			}

			u := trghRoughnessToU8(val)
			dOff := dRow + x*4
			out.Pix[dOff+0] = u
			out.Pix[dOff+1] = u
			out.Pix[dOff+2] = u
			out.Pix[dOff+3] = 255

			fv := float64(u) / 255.0
			sumVal += fv
			if fv < actualMin {
				actualMin = fv
			}
			if fv > actualMax {
				actualMax = fv
			}
		}
	}

	report := TexRoughnessReport{
		Width:          w,
		Height:         h,
		Preset:         cfg.preset,
		Min:            trghRoughnessRound6(cfg.min),
		Max:            trghRoughnessRound6(cfg.max),
		VarianceWeight: trghRoughnessRound6(cfg.varianceWeight),
		Radius:         cfg.radius,
		Contrast:       trghRoughnessRound6(cfg.contrast),
		InvertLuma:     cfg.invertLuma,
		Smoothness:     cfg.smoothness,
		Wrap:           cfg.wrap,
		ActualMin:      trghRoughnessRound6(actualMin),
		ActualMax:      trghRoughnessRound6(actualMax),
		MeanValue:      trghRoughnessRound6(sumVal / float64(n)),
	}
	return out, report, nil
}

// TexRoughnessFile reads an albedo or height texture from inPath, synthesizes a
// PBR roughness or Unity smoothness map with TexRoughness, and atomically writes
// the grayscale RGBA result to outPath.
func TexRoughnessFile(inPath, outPath string, opts TexRoughnessOptions) (TexRoughnessReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexRoughnessReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexRoughnessReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := trghRoughnessResolveOptions(opts); err != nil {
		return TexRoughnessReport{}, err
	}
	if err := trghRoughnessCheckOutputExt(outPath); err != nil {
		return TexRoughnessReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexRoughnessReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexRoughnessReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := TexRoughness(src, opts)
	if err != nil {
		return TexRoughnessReport{}, err
	}

	if err := trghRoughnessWriteImage(outPath, out); err != nil {
		return TexRoughnessReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func trghRoughnessResolveOptions(opts TexRoughnessOptions) (trghRoughnessResolved, error) {
	presetName := strings.ToLower(strings.TrimSpace(opts.Preset))
	if presetName == "" {
		presetName = "custom"
	}
	preset, ok := trghRoughnessPresets[presetName]
	if !ok {
		return trghRoughnessResolved{}, fmt.Errorf("media: unknown preset %q (want one of %s)", opts.Preset, strings.Join(ListTexRoughnessPresets(), ", "))
	}

	minVal := preset.min
	if opts.MinSet || (presetName == "custom" && opts.Min != 0) {
		minVal = opts.Min
	}
	if err := trghRoughnessCheckRange("min", minVal, 0, 1); err != nil {
		return trghRoughnessResolved{}, err
	}

	maxVal := preset.max
	if opts.MaxSet || (presetName == "custom" && opts.Max != 0) {
		maxVal = opts.Max
	}
	if err := trghRoughnessCheckRange("max", maxVal, 0, 1); err != nil {
		return trghRoughnessResolved{}, err
	}
	if minVal > maxVal {
		return trghRoughnessResolved{}, fmt.Errorf("media: min (%v) must be <= max (%v)", minVal, maxVal)
	}

	varianceWeight := preset.varianceWeight
	if opts.VarianceWeightSet || (presetName == "custom" && opts.VarianceWeight != 0) {
		varianceWeight = opts.VarianceWeight
	}
	if err := trghRoughnessCheckRange("variance", varianceWeight, 0, 1); err != nil {
		return trghRoughnessResolved{}, err
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 2
	}
	if radius < 1 || radius > 16 {
		return trghRoughnessResolved{}, fmt.Errorf("media: radius must be between 1 and 16, got %d", radius)
	}

	contrast := opts.Contrast
	if !opts.ContrastSet && contrast == 0 {
		contrast = 1.0
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
		return trghRoughnessResolved{}, fmt.Errorf("media: contrast must be greater than 0, got %v", contrast)
	}

	invertLuma := opts.InvertLuma
	if !opts.InvertLumaSet {
		invertLuma = true
	}

	wrap := opts.Wrap
	if !opts.WrapSet {
		wrap = true
	}

	return trghRoughnessResolved{
		preset:         presetName,
		min:            minVal,
		max:            maxVal,
		varianceWeight: varianceWeight,
		radius:         radius,
		contrast:       contrast,
		invertLuma:     invertLuma,
		smoothness:     opts.Smoothness,
		wrap:           wrap,
	}, nil
}

func trghRoughnessCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

// trghRoughnessLocalStdDev computes the population standard deviation of luma
// in a (2*radius+1)x(2*radius+1) box neighborhood using a separable box filter.
func trghRoughnessLocalStdDev(luma []float64, w, h, radius int, wrap bool) []float64 {
	n := w * h
	hMean := make([]float64, n)
	hSq := make([]float64, n)
	win := float64(2*radius + 1)

	for y := range h {
		row := y * w
		for x := range w {
			sum := 0.0
			sumSq := 0.0
			for dx := -radius; dx <= radius; dx++ {
				sx := trghRoughnessCoord(x+dx, w, wrap)
				v := luma[row+sx]
				sum += v
				sumSq += v * v
			}
			hMean[row+x] = sum / win
			hSq[row+x] = sumSq / win
		}
	}

	std := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			sum := 0.0
			sumSq := 0.0
			for dy := -radius; dy <= radius; dy++ {
				sy := trghRoughnessCoord(y+dy, h, wrap)
				idx := sy*w + x
				sum += hMean[idx]
				sumSq += hSq[idx]
			}
			mean := sum / win
			meanSq := sumSq / win
			variance := meanSq - mean*mean
			if variance < 1e-12 {
				variance = 0
			}
			std[row+x] = math.Sqrt(variance)
		}
	}
	return std
}

func trghRoughnessCoord(i, n int, wrap bool) int {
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

func trghRoughnessCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return fmt.Errorf("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func trghRoughnessWriteImage(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	default:
		return mediaexr.WritePNG(path, img)
	}
}

func trghRoughnessToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func trghRoughnessRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
