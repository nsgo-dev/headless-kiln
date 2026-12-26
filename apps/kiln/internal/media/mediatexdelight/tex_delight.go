package mediatexdelight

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

// Supported delighting modes for DelightTex.
const (
	TexDelightModeRatio    = "ratio"
	TexDelightModeHighpass = "highpass"
)

const (
	tdltDefaultRadius      = 32
	tdltDefaultStrength    = 0.85
	tdltDefaultShadowFloor = 0.08
	tdltDefaultMaxGain     = 3.0
	tdltDefaultTargetLuma  = 0.0
	tdltBlurPasses         = 3
)

// TexDelightOptions configures DelightTex and DelightTexFile.
// Use DefaultTexDelightOptions when overriding non-zero defaults to zero or
// false (such as Strength: 0, PreserveChroma: false, or Tileable: false); a
// bare zero-value TexDelightOptions{} applies all defaults (Mode="ratio",
// Radius=32, Strength=0.85, ShadowFloor=0.08, MaxGain=3.0, TargetLuma=0,
// PreserveChroma=true, Tileable=true).
type TexDelightOptions struct {
	Mode              string
	Radius            int
	RadiusSet         bool
	Strength          float64
	StrengthSet       bool
	ShadowFloor       float64
	ShadowFloorSet    bool
	MaxGain           float64
	MaxGainSet        bool
	TargetLuma        float64
	TargetLumaSet     bool
	PreserveChroma    bool
	PreserveChromaSet bool
	Tileable          bool
	TileableSet       bool
}

// DefaultTexDelightOptions returns albedo de-lighting options with all defaults explicitly set.
func DefaultTexDelightOptions() TexDelightOptions {
	return TexDelightOptions{
		Mode:              TexDelightModeRatio,
		Radius:            tdltDefaultRadius,
		RadiusSet:         true,
		Strength:          tdltDefaultStrength,
		StrengthSet:       true,
		ShadowFloor:       tdltDefaultShadowFloor,
		ShadowFloorSet:    true,
		MaxGain:           tdltDefaultMaxGain,
		MaxGainSet:        true,
		TargetLuma:        tdltDefaultTargetLuma,
		TargetLumaSet:     true,
		PreserveChroma:    true,
		PreserveChromaSet: true,
		Tileable:          true,
		TileableSet:       true,
	}
}

// TexDelightReport summarizes a completed albedo de-lighting pass.
type TexDelightReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Mode           string  `json:"mode"`
	Radius         int     `json:"radius"`
	Strength       float64 `json:"strength"`
	ShadowFloor    float64 `json:"shadowFloor"`
	MaxGain        float64 `json:"maxGain"`
	TargetLuma     float64 `json:"targetLuma"`
	PreserveChroma bool    `json:"preserveChroma"`
	Tileable       bool    `json:"tileable"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
	LumaStdBefore  float64 `json:"lumaStdBefore"`
	LumaStdAfter   float64 `json:"lumaStdAfter"`
}

type tdltResolved struct {
	mode           string
	radius         int
	strength       float64
	shadowFloor    float64
	maxGain        float64
	targetLuma     float64
	preserveChroma bool
	tileable       bool
}

// DelightTex removes uneven low-frequency baked directional shadows and
// lighting gradients from src while preserving local surface color, micro-detail,
// and the input alpha channel.
func DelightTex(src image.Image, opts TexDelightOptions) (*image.NRGBA, TexDelightReport, error) {
	if src == nil {
		return nil, TexDelightReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexDelightReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tdltResolveOptions(opts)
	if err != nil {
		return nil, TexDelightReport{}, err
	}

	n := w * h
	luma := make([]float64, n)
	sumBefore := 0.0
	sumSqBefore := 0.0
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			l := tdltLuma(r, g, b)
			luma[row+x] = l
			sumBefore += l
			sumSqBefore += l * l
		}
	}

	meanBefore := sumBefore / float64(n)
	stdBefore := tdltStdDev(meanBefore, sumSqBefore/float64(n))

	targetLuma := cfg.targetLuma
	if targetLuma == 0 {
		targetLuma = meanBefore
	}

	lowLuma := tdltBoxBlur3Pass(luma, w, h, cfg.radius, cfg.tileable)
	minGain := 1.0 / cfg.maxGain

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sumAfter := 0.0
	sumSqAfter := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			idx := row + x
			sOff := sRow + x*4
			dOff := dRow + x*4

			r := float64(in.Pix[sOff+0]) / 255.0
			g := float64(in.Pix[sOff+1]) / 255.0
			b := float64(in.Pix[sOff+2]) / 255.0

			var outR, outG, outB float64
			switch cfg.mode {
			case TexDelightModeRatio:
				denom := lowLuma[idx]
				if denom < cfg.shadowFloor {
					denom = cfg.shadowFloor
				}
				rawGain := targetLuma / denom
				gain := tdltLerp(1.0, rawGain, cfg.strength)
				if gain < minGain {
					gain = minGain
				} else if gain > cfg.maxGain {
					gain = cfg.maxGain
				}

				r1 := r * gain
				g1 := g * gain
				b1 := b * gain
				if cfg.preserveChroma {
					outR, outG, outB = tdltPreserveHueClamp(r1, g1, b1, mediatexpack.Clamp01(luma[idx]*gain))
				} else {
					outR = mediatexpack.Clamp01(r1)
					outG = mediatexpack.Clamp01(g1)
					outB = mediatexpack.Clamp01(b1)
				}
			case TexDelightModeHighpass:
				delta := (lowLuma[idx] - targetLuma) * cfg.strength
				outR = mediatexpack.Clamp01(r - delta)
				outG = mediatexpack.Clamp01(g - delta)
				outB = mediatexpack.Clamp01(b - delta)
			}

			qr := mediatexpack.QuantizeU8(outR)
			qg := mediatexpack.QuantizeU8(outG)
			qb := mediatexpack.QuantizeU8(outB)
			out.Pix[dOff+0] = qr
			out.Pix[dOff+1] = qg
			out.Pix[dOff+2] = qb
			out.Pix[dOff+3] = in.Pix[sOff+3]

			la := tdltLuma(float64(qr)/255.0, float64(qg)/255.0, float64(qb)/255.0)
			sumAfter += la
			sumSqAfter += la * la
		}
	}

	meanAfter := sumAfter / float64(n)
	stdAfter := tdltStdDev(meanAfter, sumSqAfter/float64(n))

	report := TexDelightReport{
		Width:          w,
		Height:         h,
		Mode:           cfg.mode,
		Radius:         cfg.radius,
		Strength:       cfg.strength,
		ShadowFloor:    cfg.shadowFloor,
		MaxGain:        cfg.maxGain,
		TargetLuma:     tdltRound6(targetLuma),
		PreserveChroma: cfg.preserveChroma,
		Tileable:       cfg.tileable,
		MeanLumaBefore: tdltRound6(meanBefore),
		MeanLumaAfter:  tdltRound6(meanAfter),
		LumaStdBefore:  tdltRound6(stdBefore),
		LumaStdAfter:   tdltRound6(stdAfter),
	}
	return out, report, nil
}

// DelightTexFile reads an input image from inPath, applies DelightTex, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func DelightTexFile(inPath, outPath string, opts TexDelightOptions) (TexDelightReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexDelightReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexDelightReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tdltResolveOptions(opts); err != nil {
		return TexDelightReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexDelightReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexDelightReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexDelightReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := DelightTex(src, opts)
	if err != nil {
		return TexDelightReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexDelightReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexDelightReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tdltResolveOptions(opts TexDelightOptions) (tdltResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexDelightModeRatio
	}
	switch mode {
	case TexDelightModeRatio, TexDelightModeHighpass:
	default:
		return tdltResolved{}, fmt.Errorf("media: mode must be %q or %q, got %q",
			TexDelightModeRatio, TexDelightModeHighpass, opts.Mode)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = tdltDefaultRadius
	}
	if radius < 1 || radius > 128 {
		return tdltResolved{}, fmt.Errorf("media: radius must be between 1 and 128, got %d", radius)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = tdltDefaultStrength
	}
	if err := tdltCheckRange("strength", strength, 0.0, 1.0); err != nil {
		return tdltResolved{}, err
	}

	shadowFloor := opts.ShadowFloor
	if !opts.ShadowFloorSet && shadowFloor == 0 {
		shadowFloor = tdltDefaultShadowFloor
	}
	if err := tdltCheckRange("shadow-floor", shadowFloor, 0.01, 0.5); err != nil {
		return tdltResolved{}, err
	}

	maxGain := opts.MaxGain
	if !opts.MaxGainSet && maxGain == 0 {
		maxGain = tdltDefaultMaxGain
	}
	if err := tdltCheckRange("max-gain", maxGain, 1.0, 8.0); err != nil {
		return tdltResolved{}, err
	}

	targetLuma := opts.TargetLuma
	if !opts.TargetLumaSet && targetLuma == 0 {
		targetLuma = tdltDefaultTargetLuma
	}
	if err := tdltCheckRange("target-luma", targetLuma, 0.0, 1.0); err != nil {
		return tdltResolved{}, err
	}

	preserveChroma := opts.PreserveChroma
	if !opts.PreserveChromaSet {
		preserveChroma = true
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	return tdltResolved{
		mode:           mode,
		radius:         radius,
		strength:       strength,
		shadowFloor:    shadowFloor,
		maxGain:        maxGain,
		targetLuma:     targetLuma,
		preserveChroma: preserveChroma,
		tileable:       tileable,
	}, nil
}

func tdltCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tdltLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tdltStdDev(mean, meanSq float64) float64 {
	v := meanSq - mean*mean
	if v <= 0 {
		return 0
	}
	return math.Sqrt(v)
}

func tdltLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// tdltPreserveHueClamp projects out-of-gamut scaled RGB back into [0,1] along
// the line toward targetLuma so hue ratios remain intact instead of shifting
// when one channel clips.
func tdltPreserveHueClamp(r, g, b, targetLuma float64) (float64, float64, float64) {
	maxC := math.Max(r, math.Max(g, b))
	if maxC > 1.0 {
		if targetLuma >= 1.0 {
			return 1.0, 1.0, 1.0
		}
		denom := maxC - targetLuma
		if denom > 0 {
			scale := (1.0 - targetLuma) / denom
			r = targetLuma + (r-targetLuma)*scale
			g = targetLuma + (g-targetLuma)*scale
			b = targetLuma + (b-targetLuma)*scale
		}
	}
	return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
}

// tdltBoxBlur3Pass approximates a wide-radius 2D Gaussian low-pass filter via
// three separable horizontal+vertical sliding-window box blur passes.
func tdltBoxBlur3Pass(src []float64, w, h, radius int, tileable bool) []float64 {
	n := w * h
	cur := make([]float64, n)
	copy(cur, src)
	tmp := make([]float64, n)
	invWin := 1.0 / float64(2*radius+1)

	for range tdltBlurPasses {
		// Horizontal pass: cur -> tmp.
		for y := range h {
			row := y * w
			sum := 0.0
			for dx := -radius; dx <= radius; dx++ {
				sum += cur[row+tdltCoord(dx, w, tileable)]
			}
			tmp[row] = sum * invWin
			for x := 1; x < w; x++ {
				sub := cur[row+tdltCoord(x-radius-1, w, tileable)]
				add := cur[row+tdltCoord(x+radius, w, tileable)]
				sum += add - sub
				tmp[row+x] = sum * invWin
			}
		}

		// Vertical pass: tmp -> cur.
		for x := range w {
			sum := 0.0
			for dy := -radius; dy <= radius; dy++ {
				sum += tmp[tdltCoord(dy, h, tileable)*w+x]
			}
			cur[x] = sum * invWin
			for y := 1; y < h; y++ {
				sub := tmp[tdltCoord(y-radius-1, h, tileable)*w+x]
				add := tmp[tdltCoord(y+radius, h, tileable)*w+x]
				sum += add - sub
				cur[y*w+x] = sum * invWin
			}
		}
	}

	return cur
}

func tdltCoord(i, n int, tileable bool) int {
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

func tdltRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
