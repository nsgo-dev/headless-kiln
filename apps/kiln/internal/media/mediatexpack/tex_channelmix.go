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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Supported color-matrix presets for TexChannelMix.
const (
	TexChannelMixPresetCustom       = "custom"
	TexChannelMixPresetSepia        = "sepia"
	TexChannelMixPresetNightvision  = "nightvision"
	TexChannelMixPresetInfrared     = "infrared"
	TexChannelMixPresetCrossProcess = "cross-process"
	TexChannelMixPresetSwapRB       = "swap-rb"
	TexChannelMixPresetCyberTeal    = "cyber-teal"
	TexChannelMixPresetWarmAmber    = "warm-amber"
	TexChannelMixPresetBleached     = "bleached"
)

// ListTexChannelMixPresets returns all supported preset names in canonical order.
func ListTexChannelMixPresets() []string {
	return []string{
		TexChannelMixPresetCustom,
		TexChannelMixPresetSepia,
		TexChannelMixPresetNightvision,
		TexChannelMixPresetInfrared,
		TexChannelMixPresetCrossProcess,
		TexChannelMixPresetSwapRB,
		TexChannelMixPresetCyberTeal,
		TexChannelMixPresetWarmAmber,
		TexChannelMixPresetBleached,
	}
}

// TexChannelMixOptions configures the 3x3 RGB color-matrix and channel mixer.
// Start from DefaultTexChannelMixOptions() or TexChannelMixPresetOptions(preset).
type TexChannelMixOptions struct {
	Preset        string
	Red           [3]float64
	Green         [3]float64
	Blue          [3]float64
	Offset        [3]float64
	Mix           float64
	Linear        bool
	NormalizeRows bool

	// PresetApplied indicates that Preset's matrix and offset have already been
	// populated into Red/Green/Blue/Offset so TexChannelMix uses them verbatim
	// without overwriting explicit overrides.
	PresetApplied bool
}

// DefaultTexChannelMixOptions returns identity channel-mixing options.
func DefaultTexChannelMixOptions() TexChannelMixOptions {
	return TexChannelMixOptions{
		Preset:        TexChannelMixPresetCustom,
		Red:           [3]float64{1, 0, 0},
		Green:         [3]float64{0, 1, 0},
		Blue:          [3]float64{0, 0, 1},
		Offset:        [3]float64{0, 0, 0},
		Mix:           1.0,
		Linear:        false,
		NormalizeRows: false,
	}
}

// TexChannelMixPresetOptions returns options initialized to the named preset.
// Callers may override any field on the returned struct before calling TexChannelMix.
func TexChannelMixPresetOptions(preset string) (TexChannelMixOptions, error) {
	name, err := tcmxNormalizePreset(preset)
	if err != nil {
		return TexChannelMixOptions{}, err
	}
	opts := tcmxPresetDefaults(name)
	opts.Preset = name
	opts.PresetApplied = true
	return opts, nil
}

// TexChannelMixReport summarizes the dimensions, settings, and before/after
// mean RGB statistics of a channel-mixing pass.
type TexChannelMixReport struct {
	Input         string     `json:"input,omitempty"`
	Output        string     `json:"output,omitempty"`
	Width         int        `json:"width"`
	Height        int        `json:"height"`
	Preset        string     `json:"preset"`
	Mix           float64    `json:"mix"`
	Linear        bool       `json:"linear"`
	MeanRGBBefore [3]float64 `json:"meanRGBBefore"`
	MeanRGBAfter  [3]float64 `json:"meanRGBAfter"`
}

type tcmxResolved struct {
	preset string
	red    [3]float64
	green  [3]float64
	blue   [3]float64
	offset [3]float64
	mix    float64
	linear bool
}

// TexChannelMix multiplies each pixel's RGB channels by a 3x3 color matrix plus
// an additive bias offset, optionally in IEC linear light, blending with the
// original RGB by opts.Mix while preserving alpha untouched.
func TexChannelMix(img image.Image, opts TexChannelMixOptions) (*image.NRGBA, TexChannelMixReport, error) {
	if img == nil {
		return nil, TexChannelMixReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexChannelMixReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcmxResolveOptions(opts)
	if err != nil {
		return nil, TexChannelMixReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumBefore, sumAfter [3]float64

	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		for x := range w {
			po := so + x*4
			r0 := float64(in.Pix[po+0]) / 255.0
			g0 := float64(in.Pix[po+1]) / 255.0
			b0 := float64(in.Pix[po+2]) / 255.0
			a0 := in.Pix[po+3]

			sumBefore[0] += r0
			sumBefore[1] += g0
			sumBefore[2] += b0

			r1, g1, b1 := tcmxApplyPixel(r0, g0, b0, cfg)

			qr := QuantizeU8(r1)
			qg := QuantizeU8(g1)
			qb := QuantizeU8(b1)

			qo := do + x*4
			out.Pix[qo+0] = qr
			out.Pix[qo+1] = qg
			out.Pix[qo+2] = qb
			out.Pix[qo+3] = a0

			sumAfter[0] += float64(qr) / 255.0
			sumAfter[1] += float64(qg) / 255.0
			sumAfter[2] += float64(qb) / 255.0
		}
	}

	n := float64(w * h)
	report := TexChannelMixReport{
		Width:  w,
		Height: h,
		Preset: cfg.preset,
		Mix:    cfg.mix,
		Linear: cfg.linear,
		MeanRGBBefore: [3]float64{
			sumBefore[0] / n,
			sumBefore[1] / n,
			sumBefore[2] / n,
		},
		MeanRGBAfter: [3]float64{
			sumAfter[0] / n,
			sumAfter[1] / n,
			sumAfter[2] / n,
		},
	}
	return out, report, nil
}

// TexChannelMixFile reads an input image from inPath, applies TexChannelMix,
// and atomically writes the resulting image to outPath (PNG or JPEG by extension).
func TexChannelMixFile(inPath, outPath string, opts TexChannelMixOptions) (TexChannelMixReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexChannelMixReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexChannelMixReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcmxResolveOptions(opts); err != nil {
		return TexChannelMixReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexChannelMixReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexChannelMixReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexChannelMixReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	mixed, report, err := TexChannelMix(src, opts)
	if err != nil {
		return TexChannelMixReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexChannelMixReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, mixed, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, mixed)
	}
	if err != nil {
		return TexChannelMixReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcmxNormalizePreset(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return TexChannelMixPresetCustom, nil
	}
	switch name {
	case TexChannelMixPresetCustom,
		TexChannelMixPresetSepia,
		TexChannelMixPresetNightvision,
		TexChannelMixPresetInfrared,
		TexChannelMixPresetCrossProcess,
		TexChannelMixPresetSwapRB,
		TexChannelMixPresetCyberTeal,
		TexChannelMixPresetWarmAmber,
		TexChannelMixPresetBleached:
		return name, nil
	default:
		return "", fmt.Errorf("media: unknown channelmix preset %q (want %s)", raw, strings.Join(ListTexChannelMixPresets(), ", "))
	}
}

func tcmxPresetDefaults(preset string) TexChannelMixOptions {
	opts := DefaultTexChannelMixOptions()
	opts.Preset = preset
	switch preset {
	case TexChannelMixPresetSepia:
		opts.Red = [3]float64{0.393, 0.769, 0.189}
		opts.Green = [3]float64{0.349, 0.686, 0.168}
		opts.Blue = [3]float64{0.272, 0.534, 0.131}
	case TexChannelMixPresetNightvision:
		opts.Red = [3]float64{0.05, 0.12, 0.03}
		opts.Green = [3]float64{0.30, 0.95, 0.25}
		opts.Blue = [3]float64{0.04, 0.14, 0.05}
		opts.Offset = [3]float64{0, 0.02, 0}
	case TexChannelMixPresetInfrared:
		opts.Red = [3]float64{0.20, 0.90, -0.10}
		opts.Green = [3]float64{0.25, 0.45, 0.30}
		opts.Blue = [3]float64{0.70, -0.10, 0.40}
	case TexChannelMixPresetCrossProcess:
		opts.Red = [3]float64{1.18, -0.10, -0.05}
		opts.Green = [3]float64{-0.05, 1.12, 0.02}
		opts.Blue = [3]float64{-0.08, 0.10, 1.15}
		opts.Offset = [3]float64{-0.02, 0.02, 0.04}
	case TexChannelMixPresetSwapRB:
		opts.Red = [3]float64{0, 0, 1}
		opts.Green = [3]float64{0, 1, 0}
		opts.Blue = [3]float64{1, 0, 0}
	case TexChannelMixPresetCyberTeal:
		opts.Red = [3]float64{0.92, -0.08, 0.12}
		opts.Green = [3]float64{0.04, 1.04, 0.10}
		opts.Blue = [3]float64{-0.05, 0.22, 1.05}
		opts.Offset = [3]float64{-0.02, 0.01, 0.03}
	case TexChannelMixPresetWarmAmber:
		opts.Red = [3]float64{1.12, 0.10, -0.04}
		opts.Green = [3]float64{0.04, 0.98, -0.02}
		opts.Blue = [3]float64{-0.04, -0.04, 0.82}
		opts.Offset = [3]float64{0.02, 0.01, -0.01}
	case TexChannelMixPresetBleached:
		opts.Red = [3]float64{0.62, 0.42, 0.08}
		opts.Green = [3]float64{0.24, 0.72, 0.12}
		opts.Blue = [3]float64{0.18, 0.36, 0.56}
		opts.Offset = [3]float64{-0.04, -0.04, -0.04}
	}
	return opts
}

func tcmxResolveOptions(opts TexChannelMixOptions) (tcmxResolved, error) {
	preset, err := tcmxNormalizePreset(opts.Preset)
	if err != nil {
		return tcmxResolved{}, err
	}
	if err := tcmxValidateNumeric(opts); err != nil {
		return tcmxResolved{}, err
	}

	merged := opts
	if !opts.PresetApplied && preset != TexChannelMixPresetCustom {
		def := DefaultTexChannelMixOptions()
		p := tcmxPresetDefaults(preset)
		var zero [3]float64
		if merged.Red == def.Red || merged.Red == zero {
			merged.Red = p.Red
		}
		if merged.Green == def.Green || merged.Green == zero {
			merged.Green = p.Green
		}
		if merged.Blue == def.Blue || merged.Blue == zero {
			merged.Blue = p.Blue
		}
		if merged.Offset == def.Offset {
			merged.Offset = p.Offset
		}
	}

	if err := tcmxValidateNumeric(merged); err != nil {
		return tcmxResolved{}, err
	}

	red := merged.Red
	green := merged.Green
	blue := merged.Blue
	if merged.NormalizeRows {
		red = tcmxNormalizeRow(red)
		green = tcmxNormalizeRow(green)
		blue = tcmxNormalizeRow(blue)
	}

	return tcmxResolved{
		preset: preset,
		red:    red,
		green:  green,
		blue:   blue,
		offset: merged.Offset,
		mix:    merged.Mix,
		linear: merged.Linear,
	}, nil
}

func tcmxValidateNumeric(opts TexChannelMixOptions) error {
	if err := tcmxCheckFiniteVec3("red", opts.Red); err != nil {
		return err
	}
	if err := tcmxCheckFiniteVec3("green", opts.Green); err != nil {
		return err
	}
	if err := tcmxCheckFiniteVec3("blue", opts.Blue); err != nil {
		return err
	}
	for i, v := range opts.Offset {
		if err := tcmxCheckRange(fmt.Sprintf("offset[%d]", i), v, -1, 1); err != nil {
			return err
		}
	}
	if err := tcmxCheckRange("mix", opts.Mix, 0, 1); err != nil {
		return err
	}
	return nil
}

func tcmxCheckFiniteVec3(name string, v [3]float64) error {
	for i, c := range v {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return fmt.Errorf("media: %s[%d] must be finite, got %v", name, i, c)
		}
	}
	return nil
}

func tcmxCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcmxNormalizeRow(row [3]float64) [3]float64 {
	sum := row[0] + row[1] + row[2]
	if sum == 0 {
		return row
	}
	return [3]float64{row[0] / sum, row[1] / sum, row[2] / sum}
}

func tcmxApplyPixel(r, g, b float64, cfg tcmxResolved) (float64, float64, float64) {
	if cfg.linear {
		lr := tcmxSRGBToLinear(r)
		lg := tcmxSRGBToLinear(g)
		lb := tcmxSRGBToLinear(b)

		mr := Clamp01(cfg.red[0]*lr + cfg.red[1]*lg + cfg.red[2]*lb + cfg.offset[0])
		mg := Clamp01(cfg.green[0]*lr + cfg.green[1]*lg + cfg.green[2]*lb + cfg.offset[1])
		mb := Clamp01(cfg.blue[0]*lr + cfg.blue[1]*lg + cfg.blue[2]*lb + cfg.offset[2])

		outLR := Clamp01(lr + (mr-lr)*cfg.mix)
		outLG := Clamp01(lg + (mg-lg)*cfg.mix)
		outLB := Clamp01(lb + (mb-lb)*cfg.mix)

		return tcmxLinearToSRGB(outLR), tcmxLinearToSRGB(outLG), tcmxLinearToSRGB(outLB)
	}

	mr := Clamp01(cfg.red[0]*r + cfg.red[1]*g + cfg.red[2]*b + cfg.offset[0])
	mg := Clamp01(cfg.green[0]*r + cfg.green[1]*g + cfg.green[2]*b + cfg.offset[1])
	mb := Clamp01(cfg.blue[0]*r + cfg.blue[1]*g + cfg.blue[2]*b + cfg.offset[2])

	outR := Clamp01(r + (mr-r)*cfg.mix)
	outG := Clamp01(g + (mg-g)*cfg.mix)
	outB := Clamp01(b + (mb-b)*cfg.mix)
	return outR, outG, outB
}

func tcmxSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tcmxLinearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}
