package mediatexheight2normal

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// GradeOptions configures Blender-style color grading for PBR textures.
// Use DefaultGradeOptions to initialize defaults when overriding fields to zero
// (such as Saturation: 0 or PreserveAlpha: false); a bare zero-value GradeOptions{}
// acts as an identity pass-through with alpha preserved.
type GradeOptions struct {
	Hue              float64
	Saturation       float64
	SaturationSet    bool
	Value            float64
	ValueSet         bool
	Brightness       float64
	Contrast         float64
	ContrastSet      bool
	Gamma            float64
	Temp             float64
	Tint             string
	TintStrength     float64
	TintStrengthSet  bool
	LevelsInMin      float64
	LevelsInMax      float64
	LevelsInMaxSet   bool
	Invert           bool
	PreserveAlpha    bool
	PreserveAlphaSet bool
}

// DefaultGradeOptions returns identity grading options with all defaults explicitly set.
func DefaultGradeOptions() GradeOptions {
	return GradeOptions{
		Hue:              0,
		Saturation:       1,
		SaturationSet:    true,
		Value:            1,
		ValueSet:         true,
		Brightness:       0,
		Contrast:         1,
		ContrastSet:      true,
		Gamma:            1,
		Temp:             0,
		Tint:             "",
		TintStrength:     0.5,
		TintStrengthSet:  true,
		LevelsInMin:      0,
		LevelsInMax:      1,
		LevelsInMaxSet:   true,
		Invert:           false,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// GradeReport summarizes the input, output and before/after color statistics of a grade pass.
type GradeReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
	MeanSatBefore  float64 `json:"meanSatBefore"`
	MeanSatAfter   float64 `json:"meanSatAfter"`
}

type tgrdResolved struct {
	hue           float64
	saturation    float64
	value         float64
	brightness    float64
	contrast      float64
	gamma         float64
	temp          float64
	hasTint       bool
	tintR         float64
	tintG         float64
	tintB         float64
	tintStrength  float64
	levelsInMin   float64
	levelsInMax   float64
	invert        bool
	preserveAlpha bool
}

// GradeImage applies deterministic Blender-style color grading (levels, brightness/contrast,
// gamma, HSV, color temperature, hex multiply tint and invert) to src and returns a new
// non-premultiplied RGBA image along with before/after luminance and saturation statistics.
func GradeImage(src image.Image, opts GradeOptions) (*image.NRGBA, GradeReport, error) {
	if src == nil {
		return nil, GradeReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, GradeReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tgrdResolveOptions(opts)
	if err != nil {
		return nil, GradeReport{}, err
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

			sumLumaBefore += tgrdLuma(r0, g0, b0)
			sumSatBefore += tgrdSat(r0, g0, b0)

			r1, g1, b1 := tgrdApplyGrade(r0, g0, b0, cfg)

			qr := mediatexpack.QuantizeU8(r1)
			qg := mediatexpack.QuantizeU8(g1)
			qb := mediatexpack.QuantizeU8(b1)

			qo := do + x*4
			out.Pix[qo+0] = qr
			out.Pix[qo+1] = qg
			out.Pix[qo+2] = qb
			if cfg.preserveAlpha {
				out.Pix[qo+3] = a0
			} else {
				out.Pix[qo+3] = 255
			}

			rf := float64(qr) / 255.0
			gf := float64(qg) / 255.0
			bf := float64(qb) / 255.0
			sumLumaAfter += tgrdLuma(rf, gf, bf)
			sumSatAfter += tgrdSat(rf, gf, bf)
		}
	}

	n := float64(w * h)
	report := GradeReport{
		Width:          w,
		Height:         h,
		MeanLumaBefore: sumLumaBefore / n,
		MeanLumaAfter:  sumLumaAfter / n,
		MeanSatBefore:  sumSatBefore / n,
		MeanSatAfter:   sumSatAfter / n,
	}
	return out, report, nil
}

// GradeFile reads a PNG or JPEG texture from inPath, applies GradeImage, and atomically
// writes the graded result as PNG or JPEG (based on outPath extension) to outPath.
func GradeFile(inPath, outPath string, opts GradeOptions) (GradeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return GradeReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return GradeReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tgrdResolveOptions(opts); err != nil {
		return GradeReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return GradeReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return GradeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return GradeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	graded, report, err := GradeImage(src, opts)
	if err != nil {
		return GradeReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return GradeReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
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
		return GradeReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tgrdResolveOptions(opts GradeOptions) (tgrdResolved, error) {
	sat := opts.Saturation
	if !opts.SaturationSet && sat == 0 {
		sat = 1
	}
	val := opts.Value
	if !opts.ValueSet && val == 0 {
		val = 1
	}
	contrast := opts.Contrast
	if !opts.ContrastSet && contrast == 0 {
		contrast = 1
	}
	gamma := opts.Gamma
	if gamma == 0 {
		gamma = 1
	}
	inMin := opts.LevelsInMin
	inMax := opts.LevelsInMax
	if !opts.LevelsInMaxSet && inMin == 0 && inMax == 0 {
		inMax = 1
	}
	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	if err := tgrdCheckRange("hue", opts.Hue, -180, 180); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("saturation", sat, 0, 3); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("value", val, 0, 3); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("brightness", opts.Brightness, -1, 1); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("contrast", contrast, 0, 3); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("gamma", gamma, 0.1, 5); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("temp", opts.Temp, -1, 1); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("levels-in min", inMin, 0, 1); err != nil {
		return tgrdResolved{}, err
	}
	if err := tgrdCheckRange("levels-in max", inMax, 0, 1); err != nil {
		return tgrdResolved{}, err
	}
	if inMin >= inMax {
		return tgrdResolved{}, fmt.Errorf("media: levels-in min (%v) must be less than max (%v)", inMin, inMax)
	}

	cfg := tgrdResolved{
		hue:           opts.Hue,
		saturation:    sat,
		value:         val,
		brightness:    opts.Brightness,
		contrast:      contrast,
		gamma:         gamma,
		temp:          opts.Temp,
		levelsInMin:   inMin,
		levelsInMax:   inMax,
		invert:        opts.Invert,
		preserveAlpha: preserveAlpha,
	}

	tintStr := strings.TrimSpace(opts.Tint)
	if tintStr != "" {
		tr, tg, tb, err := tgrdParseHexColor(tintStr)
		if err != nil {
			return tgrdResolved{}, err
		}
		ts := opts.TintStrength
		if !opts.TintStrengthSet && ts == 0 {
			ts = 0.5
		}
		if err := tgrdCheckRange("tint-strength", ts, 0, 1); err != nil {
			return tgrdResolved{}, err
		}
		cfg.hasTint = true
		cfg.tintR = tr
		cfg.tintG = tg
		cfg.tintB = tb
		cfg.tintStrength = ts
	} else if opts.TintStrengthSet {
		if err := tgrdCheckRange("tint-strength", opts.TintStrength, 0, 1); err != nil {
			return tgrdResolved{}, err
		}
	}

	return cfg, nil
}

func tgrdCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tgrdParseHexColor(s string) (r, g, b float64, err error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return 0, 0, 0, fmt.Errorf("media: tint must be #RRGGBB, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("media: invalid tint %q: %w", s, err)
	}
	r = float64((v>>16)&0xff) / 255.0
	g = float64((v>>8)&0xff) / 255.0
	b = float64(v&0xff) / 255.0
	return r, g, b, nil
}

func tgrdApplyGrade(r, g, b float64, cfg tgrdResolved) (float64, float64, float64) {
	// 1. Input levels remap [inMin, inMax] -> [0, 1].
	if cfg.levelsInMin != 0 || cfg.levelsInMax != 1 {
		invSpan := 1.0 / (cfg.levelsInMax - cfg.levelsInMin)
		r = mediatexpack.Clamp01((r - cfg.levelsInMin) * invSpan)
		g = mediatexpack.Clamp01((g - cfg.levelsInMin) * invSpan)
		b = mediatexpack.Clamp01((b - cfg.levelsInMin) * invSpan)
	}

	// 2. Brightness and contrast (pivoted around 0.5).
	if cfg.contrast != 1 || cfg.brightness != 0 {
		r = mediatexpack.Clamp01((r-0.5)*cfg.contrast + 0.5 + cfg.brightness)
		g = mediatexpack.Clamp01((g-0.5)*cfg.contrast + 0.5 + cfg.brightness)
		b = mediatexpack.Clamp01((b-0.5)*cfg.contrast + 0.5 + cfg.brightness)
	}

	// 3. Blender-style Gamma node: out = pow(in, gamma).
	if cfg.gamma != 1 {
		r = mediatexpack.Clamp01(math.Pow(r, cfg.gamma))
		g = mediatexpack.Clamp01(math.Pow(g, cfg.gamma))
		b = mediatexpack.Clamp01(math.Pow(b, cfg.gamma))
	}

	// 4. Hue / Saturation / Value shift.
	if cfg.hue != 0 || cfg.saturation != 1 || cfg.value != 1 {
		h, s, v := tgrdRGBToHSV(r, g, b)
		h = math.Mod(h+cfg.hue, 360.0)
		if h < 0 {
			h += 360.0
		}
		s = mediatexpack.Clamp01(s * cfg.saturation)
		v = mediatexpack.Clamp01(v * cfg.value)
		r, g, b = tgrdHSVToRGB(h, s, v)
	}

	// 5. Color temperature shift (warm > 0 boosts red / cools blue; cool < 0 inverse).
	if cfg.temp != 0 {
		r = mediatexpack.Clamp01(r * (1.0 + 0.30*cfg.temp))
		g = mediatexpack.Clamp01(g * (1.0 + 0.05*cfg.temp))
		b = mediatexpack.Clamp01(b * (1.0 - 0.30*cfg.temp))
	}

	// 6. Optional hex multiply tint blended by tintStrength.
	if cfg.hasTint && cfg.tintStrength > 0 {
		w := cfg.tintStrength
		inv := 1.0 - w
		r = mediatexpack.Clamp01(r * (inv + w*cfg.tintR))
		g = mediatexpack.Clamp01(g * (inv + w*cfg.tintG))
		b = mediatexpack.Clamp01(b * (inv + w*cfg.tintB))
	}

	// 7. Invert RGB.
	if cfg.invert {
		r = 1.0 - r
		g = 1.0 - g
		b = 1.0 - b
	}

	return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
}

func tgrdRGBToHSV(r, g, b float64) (h, s, v float64) {
	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	delta := maxC - minC
	v = maxC
	if maxC > 0 {
		s = delta / maxC
	}
	if delta == 0 {
		return 0, s, v
	}
	switch maxC {
	case r:
		h = 60.0 * math.Mod((g-b)/delta, 6.0)
	case g:
		h = 60.0 * ((b-r)/delta + 2.0)
	default:
		h = 60.0 * ((r-g)/delta + 4.0)
	}
	if h < 0 {
		h += 360.0
	}
	return h, s, v
}

func tgrdHSVToRGB(h, s, v float64) (r, g, b float64) {
	if s == 0 {
		return v, v, v
	}
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	c := v * s
	sector := h / 60.0
	x := c * (1.0 - math.Abs(math.Mod(sector, 2.0)-1.0))
	m := v - c

	var r1, g1, b1 float64
	switch {
	case sector < 1:
		r1, g1, b1 = c, x, 0
	case sector < 2:
		r1, g1, b1 = x, c, 0
	case sector < 3:
		r1, g1, b1 = 0, c, x
	case sector < 4:
		r1, g1, b1 = 0, x, c
	case sector < 5:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	return r1 + m, g1 + m, b1 + m
}

func tgrdLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tgrdSat(r, g, b float64) float64 {
	maxC := math.Max(r, math.Max(g, b))
	if maxC == 0 {
		return 0
	}
	minC := math.Min(r, math.Min(g, b))
	return (maxC - minC) / maxC
}
