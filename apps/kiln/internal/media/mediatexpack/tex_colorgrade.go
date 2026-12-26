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

// Supported look presets for TexColorGrade.
const (
	TexColorGradePresetNone      = "none"
	TexColorGradePresetCinematic = "cinematic"
	TexColorGradePresetWarm      = "warm"
	TexColorGradePresetCold      = "cold"
	TexColorGradePresetNoir      = "noir"
	TexColorGradePresetVintage   = "vintage"
	TexColorGradePresetCyberpunk = "cyberpunk"
)

// TexColorGradeOptions configures the ASC-CDL lift/gamma/gain color grading,
// exposure, white balance, contrast, saturation, vibrance, and look preset pipeline.
// Start from DefaultTexColorGradeOptions() or TexColorGradePresetOptions(preset).
type TexColorGradeOptions struct {
	Preset      string
	Exposure    float64
	Temperature float64
	Tint        float64
	Lift        [3]float64
	Gamma       [3]float64
	Gain        [3]float64
	Contrast    float64
	Saturation  float64
	Vibrance    float64

	// Brightness is added to every channel with the contrast.
	Brightness float64
	// HSVSaturation and Value multiply the saturation and value of each color in HSV, where Saturation moves it toward its luminance.
	HSVSaturation float64
	Value         float64
	// TintColor, a #RRGGBB color or empty, multiplies the image by TintStrength of the way.
	TintColor    string
	TintStrength float64

	// PresetApplied indicates that Preset's parameters have already been populated
	// into the numeric fields above, so TexColorGrade uses them verbatim without
	// overwriting fields that happen to equal identity defaults.
	PresetApplied bool
}

// DefaultTexColorGradeOptions returns identity color grading options.
func DefaultTexColorGradeOptions() TexColorGradeOptions {
	return TexColorGradeOptions{
		Preset:      TexColorGradePresetNone,
		Exposure:    0,
		Temperature: 0,
		Tint:        0,
		Lift:        [3]float64{0, 0, 0},
		Gamma:       [3]float64{1, 1, 1},
		Gain:        [3]float64{1, 1, 1},
		Contrast:    1,
		Saturation:  1,
		Vibrance:    0,

		HSVSaturation: 1,
		Value:         1,
		TintStrength:  0.5,
	}
}

// TexColorGradePresetOptions returns options initialized to the named look preset.
// Callers may override any field on the returned struct before calling TexColorGrade.
func TexColorGradePresetOptions(preset string) (TexColorGradeOptions, error) {
	name, err := tcgdNormalizePreset(preset)
	if err != nil {
		return TexColorGradeOptions{}, err
	}
	opts := tcgdPresetDefaults(name)
	opts.Preset = name
	opts.PresetApplied = true
	return opts, nil
}

// TexColorGradeReport summarizes the dimensions, preset, and before/after
// luminance and saturation statistics of a color grading pass.
type TexColorGradeReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Preset         string  `json:"preset"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
	MeanSatBefore  float64 `json:"meanSatBefore"`
	MeanSatAfter   float64 `json:"meanSatAfter"`
}

type tcgdResolved struct {
	preset      string
	exposure    float64
	temperature float64
	tint        float64
	lift        [3]float64
	gamma       [3]float64
	gain        [3]float64
	contrast    float64
	saturation  float64
	vibrance    float64
	brightness  float64
	hsvSat      float64
	value       float64
	tintMul     [3]float64
}

// TexColorGrade applies deterministic color grading (exposure, white balance
// temperature/tint, ASC-CDL lift/gamma/gain, contrast and brightness, saturation, vibrance,
// HSV saturation and value, multiply tint, and optional look preset) to img while preserving the alpha channel.
func TexColorGrade(img image.Image, opts TexColorGradeOptions) (*image.NRGBA, TexColorGradeReport, error) {
	if img == nil {
		return nil, TexColorGradeReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexColorGradeReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcgdResolveOptions(opts)
	if err != nil {
		return nil, TexColorGradeReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumLumaBefore, sumLumaAfter, sumSatBefore, sumSatAfter float64

	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		for x := range w {
			po := so + x*4
			r0 := float64(in.Pix[po+0]) / 255.0
			g0 := float64(in.Pix[po+1]) / 255.0
			b0 := float64(in.Pix[po+2]) / 255.0
			a0 := in.Pix[po+3]

			sumLumaBefore += tcgdLuma(r0, g0, b0)
			sumSatBefore += tcgdSat(r0, g0, b0)

			r1, g1, b1 := tcgdApply(r0, g0, b0, cfg)

			qr := QuantizeU8(r1)
			qg := QuantizeU8(g1)
			qb := QuantizeU8(b1)

			qo := do + x*4
			out.Pix[qo+0] = qr
			out.Pix[qo+1] = qg
			out.Pix[qo+2] = qb
			out.Pix[qo+3] = a0

			rf := float64(qr) / 255.0
			gf := float64(qg) / 255.0
			bf := float64(qb) / 255.0
			sumLumaAfter += tcgdLuma(rf, gf, bf)
			sumSatAfter += tcgdSat(rf, gf, bf)
		}
	}

	n := float64(w * h)
	report := TexColorGradeReport{
		Width:          w,
		Height:         h,
		Preset:         cfg.preset,
		MeanLumaBefore: sumLumaBefore / n,
		MeanLumaAfter:  sumLumaAfter / n,
		MeanSatBefore:  sumSatBefore / n,
		MeanSatAfter:   sumSatAfter / n,
	}
	return out, report, nil
}

// TexColorGradeFile reads an input image from inPath, applies TexColorGrade,
// and atomically writes the graded image to outPath (PNG or JPEG by extension).
func TexColorGradeFile(inPath, outPath string, opts TexColorGradeOptions) (TexColorGradeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexColorGradeReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexColorGradeReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcgdResolveOptions(opts); err != nil {
		return TexColorGradeReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexColorGradeReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexColorGradeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexColorGradeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	graded, report, err := TexColorGrade(src, opts)
	if err != nil {
		return TexColorGradeReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexColorGradeReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, graded, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, graded)
	}
	if err != nil {
		return TexColorGradeReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcgdNormalizePreset(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return TexColorGradePresetNone, nil
	}
	switch name {
	case TexColorGradePresetNone,
		TexColorGradePresetCinematic,
		TexColorGradePresetWarm,
		TexColorGradePresetCold,
		TexColorGradePresetNoir,
		TexColorGradePresetVintage,
		TexColorGradePresetCyberpunk:
		return name, nil
	default:
		return "", fmt.Errorf("media: unknown colorgrade preset %q (want none, cinematic, warm, cold, noir, vintage or cyberpunk)", raw)
	}
}

func tcgdPresetDefaults(preset string) TexColorGradeOptions {
	opts := DefaultTexColorGradeOptions()
	opts.Preset = preset
	switch preset {
	case TexColorGradePresetCinematic:
		opts.Lift = [3]float64{-0.04, 0.01, 0.04}
		opts.Gamma = [3]float64{1.0, 0.98, 0.96}
		opts.Gain = [3]float64{1.08, 1.02, 0.92}
		opts.Contrast = 1.15
		opts.Saturation = 0.92
		opts.Vibrance = 0.15
	case TexColorGradePresetWarm:
		opts.Temperature = 0.35
		opts.Tint = 0.05
		opts.Gain = [3]float64{1.05, 1.01, 0.95}
		opts.Saturation = 1.08
		opts.Vibrance = 0.10
	case TexColorGradePresetCold:
		opts.Temperature = -0.35
		opts.Tint = -0.05
		opts.Lift = [3]float64{-0.02, 0.0, 0.03}
		opts.Gain = [3]float64{0.94, 0.99, 1.08}
		opts.Contrast = 1.08
		opts.Saturation = 0.90
	case TexColorGradePresetNoir:
		opts.Lift = [3]float64{-0.04, -0.04, -0.04}
		opts.Gamma = [3]float64{0.95, 0.95, 0.95}
		opts.Gain = [3]float64{1.10, 1.10, 1.10}
		opts.Contrast = 1.35
		opts.Saturation = 0.0
	case TexColorGradePresetVintage:
		opts.Temperature = 0.20
		opts.Tint = 0.06
		opts.Lift = [3]float64{0.06, 0.04, 0.01}
		opts.Gamma = [3]float64{1.04, 1.01, 0.95}
		opts.Gain = [3]float64{0.96, 0.94, 0.88}
		opts.Contrast = 0.90
		opts.Saturation = 0.78
	case TexColorGradePresetCyberpunk:
		opts.Temperature = -0.15
		opts.Tint = 0.35
		opts.Lift = [3]float64{-0.03, 0.02, 0.06}
		opts.Gamma = [3]float64{1.04, 0.94, 1.08}
		opts.Gain = [3]float64{1.12, 0.96, 1.14}
		opts.Contrast = 1.22
		opts.Saturation = 1.25
		opts.Vibrance = 0.25
	}
	return opts
}

func tcgdResolveOptions(opts TexColorGradeOptions) (tcgdResolved, error) {
	preset, err := tcgdNormalizePreset(opts.Preset)
	if err != nil {
		return tcgdResolved{}, err
	}

	if err := tcgdValidateNumeric(opts); err != nil {
		return tcgdResolved{}, err
	}

	merged := opts
	if !opts.PresetApplied && preset != TexColorGradePresetNone {
		def := DefaultTexColorGradeOptions()
		p := tcgdPresetDefaults(preset)
		if merged.Exposure == def.Exposure {
			merged.Exposure = p.Exposure
		}
		if merged.Temperature == def.Temperature {
			merged.Temperature = p.Temperature
		}
		if merged.Tint == def.Tint {
			merged.Tint = p.Tint
		}
		if merged.Lift == def.Lift {
			merged.Lift = p.Lift
		}
		if merged.Gamma == def.Gamma {
			merged.Gamma = p.Gamma
		}
		if merged.Gain == def.Gain {
			merged.Gain = p.Gain
		}
		if merged.Contrast == def.Contrast {
			merged.Contrast = p.Contrast
		}
		if merged.Saturation == def.Saturation {
			merged.Saturation = p.Saturation
		}
		if merged.Vibrance == def.Vibrance {
			merged.Vibrance = p.Vibrance
		}
	}

	if err := tcgdValidateNumeric(merged); err != nil {
		return tcgdResolved{}, err
	}

	tintMul := [3]float64{1, 1, 1}
	if raw := strings.TrimSpace(merged.TintColor); raw != "" {
		c, err := tclrParseHexRGB("tint-color", raw)
		if err != nil {
			return tcgdResolved{}, err
		}
		for i, v := range c {
			tintMul[i] = 1 - merged.TintStrength + merged.TintStrength*v
		}
	}

	return tcgdResolved{
		preset:      preset,
		exposure:    merged.Exposure,
		temperature: merged.Temperature,
		tint:        merged.Tint,
		lift:        merged.Lift,
		gamma:       merged.Gamma,
		gain:        merged.Gain,
		contrast:    merged.Contrast,
		saturation:  merged.Saturation,
		vibrance:    merged.Vibrance,
		brightness:  merged.Brightness,
		hsvSat:      merged.HSVSaturation,
		value:       merged.Value,
		tintMul:     tintMul,
	}, nil
}

func tcgdValidateNumeric(opts TexColorGradeOptions) error {
	if err := tcgdCheckRange("exposure", opts.Exposure, -5, 5); err != nil {
		return err
	}
	if err := tcgdCheckRange("temperature", opts.Temperature, -1, 1); err != nil {
		return err
	}
	if err := tcgdCheckRange("tint", opts.Tint, -1, 1); err != nil {
		return err
	}
	for i, v := range opts.Lift {
		if err := tcgdCheckRange(fmt.Sprintf("lift[%d]", i), v, -1, 1); err != nil {
			return err
		}
	}
	for i, v := range opts.Gamma {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return fmt.Errorf("media: gamma[%d] must be > 0, got %v", i, v)
		}
	}
	for i, v := range opts.Gain {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return fmt.Errorf("media: gain[%d] must be >= 0, got %v", i, v)
		}
	}
	if err := tcgdCheckRange("contrast", opts.Contrast, 0, 4); err != nil {
		return err
	}
	if err := tcgdCheckRange("saturation", opts.Saturation, 0, 4); err != nil {
		return err
	}
	if err := tcgdCheckRange("vibrance", opts.Vibrance, -1, 1); err != nil {
		return err
	}
	if err := tcgdCheckRange("brightness", opts.Brightness, -1, 1); err != nil {
		return err
	}
	if err := tcgdCheckRange("hsv-saturation", opts.HSVSaturation, 0, 4); err != nil {
		return err
	}
	if err := tcgdCheckRange("value", opts.Value, 0, 4); err != nil {
		return err
	}
	return tcgdCheckRange("tint-strength", opts.TintStrength, 0, 1)
}

func tcgdCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcgdApply(r, g, b float64, cfg tcgdResolved) (float64, float64, float64) {
	// 1. Exposure in photographic stops (linear RGB * 2^Exposure).
	if cfg.exposure != 0 {
		scale := math.Exp2(cfg.exposure)
		r = tcgdLinearToSRGB(Clamp01(tcgdSRGBToLinear(r) * scale))
		g = tcgdLinearToSRGB(Clamp01(tcgdSRGBToLinear(g) * scale))
		b = tcgdLinearToSRGB(Clamp01(tcgdSRGBToLinear(b) * scale))
	}

	// 2. White balance: temperature (+ warm amber / - cool blue) and tint (+ magenta / - green).
	if cfg.temperature != 0 || cfg.tint != 0 {
		rMul := 1.0 + 0.30*cfg.temperature + 0.15*cfg.tint
		gMul := 1.0 + 0.05*cfg.temperature - 0.25*cfg.tint
		bMul := 1.0 - 0.30*cfg.temperature + 0.15*cfg.tint
		r = Clamp01(r * rMul)
		g = Clamp01(g * gMul)
		b = Clamp01(b * bMul)
	}

	// 3. ASC-CDL / Blender Color Balance: Lift (shadow offset), Gamma (midtone power), Gain (highlight multiplier).
	if cfg.lift != [3]float64{0, 0, 0} || cfg.gamma != [3]float64{1, 1, 1} || cfg.gain != [3]float64{1, 1, 1} {
		r = tcgdApplyCDLChannel(r, cfg.lift[0], cfg.gamma[0], cfg.gain[0])
		g = tcgdApplyCDLChannel(g, cfg.lift[1], cfg.gamma[1], cfg.gain[1])
		b = tcgdApplyCDLChannel(b, cfg.lift[2], cfg.gamma[2], cfg.gain[2])
	}

	// 4. Contrast pivoted around 0.5, and brightness.
	if cfg.contrast != 1.0 || cfg.brightness != 0 {
		r = Clamp01((r-0.5)*cfg.contrast + 0.5 + cfg.brightness)
		g = Clamp01((g-0.5)*cfg.contrast + 0.5 + cfg.brightness)
		b = Clamp01((b-0.5)*cfg.contrast + 0.5 + cfg.brightness)
	}

	// 5. Saturation.
	if cfg.saturation != 1.0 {
		luma := tcgdLuma(r, g, b)
		r = Clamp01(luma + (r-luma)*cfg.saturation)
		g = Clamp01(luma + (g-luma)*cfg.saturation)
		b = Clamp01(luma + (b-luma)*cfg.saturation)
	}

	// 6. Vibrance (boosts muted colors more than already-saturated colors).
	if cfg.vibrance != 0 {
		luma := tcgdLuma(r, g, b)
		sat := tcgdSat(r, g, b)
		eff := 1.0 + cfg.vibrance*(1.0-sat)
		if eff < 0 {
			eff = 0
		}
		r = Clamp01(luma + (r-luma)*eff)
		g = Clamp01(luma + (g-luma)*eff)
		b = Clamp01(luma + (b-luma)*eff)
	}

	// 7. HSV saturation and value.
	if cfg.hsvSat != 1 || cfg.value != 1 {
		h, s, v := tclrRGBToHSV(r, g, b)
		r, g, b = tclrHSVToRGB(h, Clamp01(s*cfg.hsvSat), Clamp01(v*cfg.value))
	}

	// 8. Multiply tint.
	r, g, b = r*cfg.tintMul[0], g*cfg.tintMul[1], b*cfg.tintMul[2]

	return Clamp01(r), Clamp01(g), Clamp01(b)
}

func tcgdApplyCDLChannel(c, lift, gamma, gain float64) float64 {
	v := Clamp01(c*gain + lift)
	if gamma != 1.0 {
		v = Clamp01(math.Pow(v, 1.0/gamma))
	}
	return v
}

func tcgdSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tcgdLinearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tcgdLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tcgdSat(r, g, b float64) float64 {
	maxC := math.Max(r, math.Max(g, b))
	if maxC == 0 {
		return 0
	}
	minC := math.Min(r, math.Min(g, b))
	return (maxC - minC) / maxC
}
