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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexRoughOptions configures SynthesizeTexRough and SynthesizeTexRoughFile.
// Use DefaultTexRoughOptions when overriding non-zero defaults to zero or false
// (such as Min: 0, VarianceWeight: 0, EdgePolish: 0, InvertLuma: false or
// Tileable: false); a bare zero-value TexRoughOptions{} applies all defaults
// (Min=0.2, Max=0.85, InvertLuma=true, VarianceWeight=0.35, EdgePolish=-0.15,
// Radius=2, Contrast=1.0, Gamma=1.0, Gloss=false, Tileable=true).
// Preset, when set, names a material from ListTexRoughPresets whose bounds and variance weight replace the defaults of Min, Max and VarianceWeight that are not set.
type TexRoughOptions struct {
	Preset            string
	Min               float64
	MinSet            bool
	Max               float64
	MaxSet            bool
	InvertLuma        bool
	InvertLumaSet     bool
	VarianceWeight    float64
	VarianceWeightSet bool
	EdgePolish        float64
	EdgePolishSet     bool
	Radius            int
	RadiusSet         bool
	Contrast          float64
	ContrastSet       bool
	Gamma             float64
	GammaSet          bool
	Gloss             bool
	Tileable          bool
	TileableSet       bool
}

// DefaultTexRoughOptions returns roughness synthesis options with all defaults explicitly set.
func DefaultTexRoughOptions() TexRoughOptions {
	return TexRoughOptions{
		Min:               0.2,
		MinSet:            true,
		Max:               0.85,
		MaxSet:            true,
		InvertLuma:        true,
		InvertLumaSet:     true,
		VarianceWeight:    0.35,
		VarianceWeightSet: true,
		EdgePolish:        -0.15,
		EdgePolishSet:     true,
		Radius:            2,
		RadiusSet:         true,
		Contrast:          1.0,
		ContrastSet:       true,
		Gamma:             1.0,
		GammaSet:          true,
		Gloss:             false,
		Tileable:          true,
		TileableSet:       true,
	}
}

// TexRoughReport summarizes a completed PBR roughness or gloss map synthesis pass.
type TexRoughReport struct {
	Input     string  `json:"input,omitempty"`
	Output    string  `json:"output,omitempty"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	MeanValue float64 `json:"meanValue"`
	MinValue  float64 `json:"minValue"`
	MaxValue  float64 `json:"maxValue"`
	Gloss     bool    `json:"gloss"`
	Tileable  bool    `json:"tileable"`
	Preset    string  `json:"preset,omitempty"`
}

// texRoughPreset is the roughness range and micro-variance weight of a material.
type texRoughPreset struct {
	min, max, varianceWeight float64
}

var texRoughPresets = map[string]texRoughPreset{
	"metal":   {min: 0.12, max: 0.45, varianceWeight: 0.45},
	"stone":   {min: 0.60, max: 0.95, varianceWeight: 0.35},
	"wood":    {min: 0.35, max: 0.80, varianceWeight: 0.30},
	"plastic": {min: 0.20, max: 0.55, varianceWeight: 0.20},
	"fabric":  {min: 0.75, max: 0.98, varianceWeight: 0.25},
	"wet":     {min: 0.04, max: 0.30, varianceWeight: 0.35},
}

// ListTexRoughPresets returns the material presets of TexRoughOptions.Preset in canonical order.
func ListTexRoughPresets() []string {
	return []string{"metal", "stone", "wood", "plastic", "fabric", "wet"}
}

// TexRoughPresetValues returns the roughness range and micro-variance weight of a material preset, or false when name is not one.
func TexRoughPresetValues(name string) (minRough, maxRough, varianceWeight float64, ok bool) {
	p, ok := texRoughPresets[strings.ToLower(strings.TrimSpace(name))]
	return p.min, p.max, p.varianceWeight, ok
}

type trghResolved struct {
	preset         string
	min            float64
	max            float64
	invertLuma     bool
	varianceWeight float64
	edgePolish     float64
	radius         int
	contrast       float64
	gamma          float64
	gloss          bool
	tileable       bool
}

// SynthesizeTexRough generates a deterministic physically calibrated PBR
// roughness (or inverted glossiness) map from an input albedo or heightmap
// image while preserving its alpha channel.
func SynthesizeTexRough(src image.Image, opts TexRoughOptions) (*image.NRGBA, TexRoughReport, error) {
	if src == nil {
		return nil, TexRoughReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexRoughReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := trghResolveOptions(opts)
	if err != nil {
		return nil, TexRoughReport{}, err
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

	var micro []float64
	if cfg.varianceWeight > 0 {
		micro = trghLocalMicroContrast(luma, w, h, cfg.radius, cfg.tileable)
	}
	var edge []float64
	if cfg.edgePolish != 0 {
		edge = trghSobelEdges(luma, w, h, cfg.tileable)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	span := cfg.max - cfg.min
	sumVal := 0.0
	minVal := 1.0
	maxVal := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			base := luma[idx]
			if cfg.invertLuma {
				base = 1.0 - base
			}

			sig := base
			if micro != nil {
				sig += cfg.varianceWeight * micro[idx]
			}
			if edge != nil {
				sig += cfg.edgePolish * edge[idx]
			}
			sig = mediatexpack.Clamp01(sig)

			if cfg.contrast != 1.0 {
				sig = mediatexpack.Clamp01((sig-0.5)*cfg.contrast + 0.5)
			}
			if cfg.gamma != 1.0 {
				sig = math.Pow(sig, cfg.gamma)
			}

			rough := mediatexpack.Clamp01(cfg.min + sig*span)
			val := rough
			if cfg.gloss {
				val = 1.0 - rough
			}

			q := mediatexpack.QuantizeU8(val)
			qf := float64(q) / 255.0
			sumVal += qf
			if qf < minVal {
				minVal = qf
			}
			if qf > maxVal {
				maxVal = qf
			}

			dOff := dRow + x*4
			out.Pix[dOff+0] = q
			out.Pix[dOff+1] = q
			out.Pix[dOff+2] = q
			out.Pix[dOff+3] = in.Pix[sRow+x*4+3]
		}
	}

	report := TexRoughReport{
		Width:     w,
		Height:    h,
		Min:       cfg.min,
		Max:       cfg.max,
		MeanValue: trghRound6(sumVal / float64(n)),
		MinValue:  trghRound6(minVal),
		MaxValue:  trghRound6(maxVal),
		Gloss:     cfg.gloss,
		Tileable:  cfg.tileable,
		Preset:    cfg.preset,
	}
	return out, report, nil
}

// SynthesizeTexRoughFile reads an image from inPath, synthesizes a PBR roughness (or gloss) map, and atomically writes the 8-bit grayscale RGBA image to outPath as PNG, or as JPEG for a .jpg or .jpeg path.
func SynthesizeTexRoughFile(inPath, outPath string, opts TexRoughOptions) (TexRoughReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexRoughReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexRoughReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := trghResolveOptions(opts); err != nil {
		return TexRoughReport{}, err
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexRoughReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexRoughReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexRoughReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := SynthesizeTexRough(src, opts)
	if err != nil {
		return TexRoughReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexRoughReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if ext == ".png" {
		err = mediaexr.WritePNG(outPath, outImg)
	} else {
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	}
	if err != nil {
		return TexRoughReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func trghResolveOptions(opts TexRoughOptions) (trghResolved, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset != "" {
		pMin, pMax, pVar, ok := TexRoughPresetValues(preset)
		if !ok {
			return trghResolved{}, fmt.Errorf("media: unknown roughness preset %q (want %s)", opts.Preset, strings.Join(ListTexRoughPresets(), ", "))
		}
		if !opts.MinSet {
			opts.Min, opts.MinSet = pMin, true
		}
		if !opts.MaxSet {
			opts.Max, opts.MaxSet = pMax, true
		}
		if !opts.VarianceWeightSet {
			opts.VarianceWeight, opts.VarianceWeightSet = pVar, true
		}
	}

	minVal := opts.Min
	if !opts.MinSet && minVal == 0 {
		minVal = 0.2
	}
	if err := trghCheckRange("min", minVal, 0.0, 1.0); err != nil {
		return trghResolved{}, err
	}

	maxVal := opts.Max
	if !opts.MaxSet && maxVal == 0 {
		maxVal = 0.85
	}
	if err := trghCheckRange("max", maxVal, 0.0, 1.0); err != nil {
		return trghResolved{}, err
	}
	if minVal > maxVal {
		return trghResolved{}, fmt.Errorf("media: min (%v) must be <= max (%v)", minVal, maxVal)
	}

	invertLuma := opts.InvertLuma
	if !opts.InvertLumaSet {
		invertLuma = true
	}

	varianceWeight := opts.VarianceWeight
	if !opts.VarianceWeightSet && varianceWeight == 0 {
		varianceWeight = 0.35
	}
	if err := trghCheckRange("variance-weight", varianceWeight, 0.0, 1.0); err != nil {
		return trghResolved{}, err
	}

	edgePolish := opts.EdgePolish
	if !opts.EdgePolishSet && edgePolish == 0 {
		edgePolish = -0.15
	}
	if err := trghCheckRange("edge-polish", edgePolish, -1.0, 1.0); err != nil {
		return trghResolved{}, err
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 2
	}
	if radius < 1 || radius > 32 {
		return trghResolved{}, fmt.Errorf("media: radius must be between 1 and 32, got %d", radius)
	}

	contrast := opts.Contrast
	if !opts.ContrastSet && contrast == 0 {
		contrast = 1.0
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0.0 {
		return trghResolved{}, fmt.Errorf("media: contrast must be greater than 0, got %v", contrast)
	}

	gamma := opts.Gamma
	if !opts.GammaSet && gamma == 0 {
		gamma = 1.0
	}
	if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0.0 {
		return trghResolved{}, fmt.Errorf("media: gamma must be greater than 0, got %v", gamma)
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	return trghResolved{
		preset:         preset,
		min:            minVal,
		max:            maxVal,
		invertLuma:     invertLuma,
		varianceWeight: varianceWeight,
		edgePolish:     edgePolish,
		radius:         radius,
		contrast:       contrast,
		gamma:          gamma,
		gloss:          opts.Gloss,
		tileable:       tileable,
	}, nil
}

func trghCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

// trghLocalMicroContrast computes local luminance standard deviation in a
// (2*radius+1)x(2*radius+1) box window via two separable 1D passes and scales
// it into [0,1] (a full 0/1 checkerboard reaches 1.0).
func trghLocalMicroContrast(luma []float64, w, h, radius int, tileable bool) []float64 {
	n := w * h
	hMean := make([]float64, n)
	hMean2 := make([]float64, n)
	invWin := 1.0 / float64(2*radius+1)

	for y := range h {
		row := y * w
		for x := range w {
			var s, s2 float64
			for dx := -radius; dx <= radius; dx++ {
				nx := trghCoord(x+dx, w, tileable)
				v := luma[row+nx]
				s += v
				s2 += v * v
			}
			hMean[row+x] = s * invWin
			hMean2[row+x] = s2 * invWin
		}
	}

	out := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			var s, s2 float64
			for dy := -radius; dy <= radius; dy++ {
				ny := trghCoord(y+dy, h, tileable)
				idx := ny*w + x
				s += hMean[idx]
				s2 += hMean2[idx]
			}
			mu := s * invWin
			mu2 := s2 * invWin
			variance := mu2 - mu*mu
			if variance < 0 {
				variance = 0
			}
			out[row+x] = mediatexpack.Clamp01(math.Sqrt(variance) * 2.0)
		}
	}
	return out
}

// trghSobelEdges computes normalized [0,1] Sobel gradient magnitude on luma.
func trghSobelEdges(luma []float64, w, h int, tileable bool) []float64 {
	out := make([]float64, w*h)
	for y := range h {
		ym := trghCoord(y-1, h, tileable) * w
		y0 := y * w
		yp := trghCoord(y+1, h, tileable) * w
		for x := range w {
			xm := trghCoord(x-1, w, tileable)
			xp := trghCoord(x+1, w, tileable)

			l00 := luma[ym+xm]
			l10 := luma[ym+x]
			l20 := luma[ym+xp]
			l01 := luma[y0+xm]
			l21 := luma[y0+xp]
			l02 := luma[yp+xm]
			l12 := luma[yp+x]
			l22 := luma[yp+xp]

			gx := (l20 + 2.0*l21 + l22) - (l00 + 2.0*l01 + l02)
			gy := (l02 + 2.0*l12 + l22) - (l00 + 2.0*l10 + l20)
			out[y0+x] = mediatexpack.Clamp01(math.Hypot(gx, gy) / 4.0)
		}
	}
	return out
}

func trghCoord(i, n int, tileable bool) int {
	if tileable {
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

func trghRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
