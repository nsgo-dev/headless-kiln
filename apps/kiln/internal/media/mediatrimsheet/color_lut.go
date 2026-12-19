package mediatrimsheet

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// ColorLUTPreset identifies a built-in color-grading look.
type ColorLUTPreset string

const (
	LUTPresetNeutral      ColorLUTPreset = "neutral"
	LUTPresetFilmic       ColorLUTPreset = "filmic"
	LUTPresetCyberpunk    ColorLUTPreset = "cyberpunk"
	LUTPresetHorror       ColorLUTPreset = "horror"
	LUTPresetNoir         ColorLUTPreset = "noir"
	LUTPresetWarmSunset   ColorLUTPreset = "warm-sunset"
	LUTPresetColdArctic   ColorLUTPreset = "cold-arctic"
	LUTPresetVibrantAnime ColorLUTPreset = "vibrant-anime"
	LUTPresetSepiaRetro   ColorLUTPreset = "sepia-retro"
	LUTPresetNightVision  ColorLUTPreset = "night-vision"
)

// ColorLUTFormat identifies an output format for 3D color-grading LUTs.
type ColorLUTFormat string

const (
	LUTFormatStrip ColorLUTFormat = "strip"
	LUTFormatCube  ColorLUTFormat = "cube"
	LUTFormatHald  ColorLUTFormat = "hald"
	LUTFormatAll   ColorLUTFormat = "all"
)

// Limits and defaults for 3D color-grading LUT generation.
const (
	DefaultColorLUTPreset = LUTPresetNeutral
	DefaultColorLUTFormat = LUTFormatStrip
	DefaultColorLUTSize   = 32
	MinColorLUTSize       = 2
	MaxColorLUTSize       = 65
	DefaultHaldLevel      = 8
	MinHaldLevel          = 2
	MaxHaldLevel          = 16
)

// ColorLUTPresetInfo describes one calibrated color-grading preset.
type ColorLUTPresetInfo struct {
	Name        ColorLUTPreset `json:"name"`
	Description string         `json:"description"`
}

var colorLUTPresetCatalog = []ColorLUTPresetInfo{
	{Name: LUTPresetNeutral, Description: "Identity baseline with no color shift"},
	{Name: LUTPresetFilmic, Description: "Cinematic S-curve contrast, subtle teal shadows and warm skin highlights"},
	{Name: LUTPresetCyberpunk, Description: "Deep indigo shadows, electric cyan midtones and neon magenta highlights"},
	{Name: LUTPresetHorror, Description: "Desaturated olive-cold shadows, crushed blacks and pale highlights"},
	{Name: LUTPresetNoir, Description: "High-contrast monochrome black-and-white with slight silver-blue shadow tint"},
	{Name: LUTPresetWarmSunset, Description: "Golden-hour amber highlights and violet-warm shadows"},
	{Name: LUTPresetColdArctic, Description: "Crisp ice-blue shadows and high-key cool white highlights"},
	{Name: LUTPresetVibrantAnime, Description: "Punchy saturation boost, clean bright midtones and warm-lit highlights"},
	{Name: LUTPresetSepiaRetro, Description: "Warm archival sepia tone with lifted film blacks"},
	{Name: LUTPresetNightVision, Description: "Phosphor green luminance-mapped tactical NVG curve"},
}

// ColorLUTPresets returns all built-in color-grading presets in stable display order.
func ColorLUTPresets() []ColorLUTPresetInfo {
	out := make([]ColorLUTPresetInfo, len(colorLUTPresetCatalog))
	copy(out, colorLUTPresetCatalog)
	return out
}

// ColorLUTPresetNames returns all built-in preset names in stable order.
func ColorLUTPresetNames() []string {
	names := make([]string, len(colorLUTPresetCatalog))
	for i, p := range colorLUTPresetCatalog {
		names[i] = string(p.Name)
	}
	return names
}

// ParseColorLUTPreset parses and validates a color-grading preset name.
func ParseColorLUTPreset(raw string) (ColorLUTPreset, error) {
	key := ColorLUTPreset(strings.ToLower(strings.TrimSpace(raw)))
	if key == "" {
		return DefaultColorLUTPreset, nil
	}
	for _, p := range colorLUTPresetCatalog {
		if p.Name == key {
			return p.Name, nil
		}
	}
	return "", fmt.Errorf("unknown preset %q (want one of: %s)", raw, strings.Join(ColorLUTPresetNames(), ", "))
}

// ColorLUTFormats returns all supported LUT output format names.
func ColorLUTFormats() []string {
	return []string{
		string(LUTFormatStrip),
		string(LUTFormatCube),
		string(LUTFormatHald),
		string(LUTFormatAll),
	}
}

// ParseColorLUTFormat parses and validates a LUT output format name.
func ParseColorLUTFormat(raw string) (ColorLUTFormat, error) {
	switch ColorLUTFormat(strings.ToLower(strings.TrimSpace(raw))) {
	case "", LUTFormatStrip:
		return LUTFormatStrip, nil
	case LUTFormatCube:
		return LUTFormatCube, nil
	case LUTFormatHald:
		return LUTFormatHald, nil
	case LUTFormatAll:
		return LUTFormatAll, nil
	default:
		return "", fmt.Errorf("unknown format %q (want one of: %s)", raw, strings.Join(ColorLUTFormats(), ", "))
	}
}

// ColorGradeOptions configures a 3D color-grading transform: a base preset followed by composable ASC CDL / Blender Color Balance controls.
type ColorGradeOptions struct {
	Preset      ColorLUTPreset
	Size        int        // 3D lattice dimension N per axis (for strip/cube/ApplyImage)
	Title       string     // optional .cube TITLE header
	Exposure    float64    // EV stops (0 = neutral, multiplier 2^EV in linear light)
	Contrast    float64    // contrast multiplier around 0.5 pivot (1 = neutral)
	Saturation  float64    // Rec.709 saturation multiplier (1 = neutral, 0 = monochrome)
	Temperature float64    // -1 (cool) .. +1 (warm), 0 = neutral
	Tint        float64    // -1 (green) .. +1 (magenta), 0 = neutral
	Lift        [3]float64 // shadow lift RGB offset (default 0,0,0)
	Gamma       [3]float64 // midtone gamma RGB (> 0, default 1,1,1)
	Gain        [3]float64 // highlight gain RGB multiplier (>= 0, default 1,1,1)
}

// DefaultColorGradeOptions returns neutral grading options with standard defaults.
func DefaultColorGradeOptions() ColorGradeOptions {
	return ColorGradeOptions{
		Preset:     DefaultColorLUTPreset,
		Size:       DefaultColorLUTSize,
		Contrast:   1.0,
		Saturation: 1.0,
		Lift:       [3]float64{0, 0, 0},
		Gamma:      [3]float64{1, 1, 1},
		Gain:       [3]float64{1, 1, 1},
	}
}

func (o ColorGradeOptions) Normalized() (ColorGradeOptions, error) {
	p, err := ParseColorLUTPreset(string(o.Preset))
	if err != nil {
		return o, err
	}
	o.Preset = p
	if o.Size == 0 {
		o.Size = DefaultColorLUTSize
	}
	if o.Size < MinColorLUTSize || o.Size > MaxColorLUTSize {
		return o, fmt.Errorf("lut size must be between %d and %d, got %d", MinColorLUTSize, MaxColorLUTSize, o.Size)
	}
	if err := checkFinite("exposure", o.Exposure); err != nil {
		return o, err
	}
	if o.Exposure < -10 || o.Exposure > 10 {
		return o, fmt.Errorf("exposure must be between -10 and 10 EV, got %v", o.Exposure)
	}
	if err := checkFinite("contrast", o.Contrast); err != nil {
		return o, err
	}
	if o.Contrast < 0 {
		return o, fmt.Errorf("contrast must be >= 0, got %v", o.Contrast)
	}
	if err := checkFinite("saturation", o.Saturation); err != nil {
		return o, err
	}
	if o.Saturation < 0 {
		return o, fmt.Errorf("saturation must be >= 0, got %v", o.Saturation)
	}
	if err := checkFinite("temperature", o.Temperature); err != nil {
		return o, err
	}
	if o.Temperature < -1 || o.Temperature > 1 {
		return o, fmt.Errorf("temperature must be between -1 and 1, got %v", o.Temperature)
	}
	if err := checkFinite("tint", o.Tint); err != nil {
		return o, err
	}
	if o.Tint < -1 || o.Tint > 1 {
		return o, fmt.Errorf("tint must be between -1 and 1, got %v", o.Tint)
	}
	for i, ch := range []string{"r", "g", "b"} {
		if err := checkFinite("lift."+ch, o.Lift[i]); err != nil {
			return o, err
		}
		if o.Lift[i] < -1 || o.Lift[i] > 1 {
			return o, fmt.Errorf("lift.%s must be between -1 and 1, got %v", ch, o.Lift[i])
		}
		if err := checkFinite("gamma."+ch, o.Gamma[i]); err != nil {
			return o, err
		}
		if o.Gamma[i] <= 0 {
			return o, fmt.Errorf("gamma.%s must be > 0, got %v", ch, o.Gamma[i])
		}
		if err := checkFinite("gain."+ch, o.Gain[i]); err != nil {
			return o, err
		}
		if o.Gain[i] < 0 {
			return o, fmt.Errorf("gain.%s must be >= 0, got %v", ch, o.Gain[i])
		}
	}
	if strings.TrimSpace(o.Title) == "" {
		o.Title = "Kiln " + string(o.Preset)
	}
	return o, nil
}

func checkFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s must be finite, got %v", name, v)
	}
	return nil
}

// ColorLUT3D is a regular N x N x N 3D color lookup table in sRGB [0, 1]^3.
// Data is stored in standard .cube order: red fastest, then green, then blue slowest,
// at index (b*Size + g)*Size + r.
type ColorLUT3D struct {
	Size  int
	Title string
	Data  [][3]float64
}

// GenerateColorLUT evaluates the preset and grading controls over an N x N x N lattice.
func GenerateColorLUT(opts ColorGradeOptions) (*ColorLUT3D, error) {
	o, err := opts.Normalized()
	if err != nil {
		return nil, err
	}
	n := o.Size
	data := make([][3]float64, n*n*n)
	denom := float64(n - 1)
	idx := 0
	for b := 0; b < n; b++ {
		fb := float64(b) / denom
		for g := 0; g < n; g++ {
			fg := float64(g) / denom
			for r := 0; r < n; r++ {
				fr := float64(r) / denom
				or, og, ob := evalColorGrade(o, fr, fg, fb)
				data[idx] = [3]float64{or, og, ob}
				idx++
			}
		}
	}
	return &ColorLUT3D{
		Size:  n,
		Title: o.Title,
		Data:  data,
	}, nil
}

// Sample evaluates the 3D LUT at (r, g, b) in [0, 1] using trilinear interpolation.
func (l *ColorLUT3D) Sample(r, g, b float64) (float64, float64, float64) {
	if l == nil || l.Size < 2 || len(l.Data) != l.Size*l.Size*l.Size {
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
	}
	n := l.Size
	maxIdx := float64(n - 1)

	sr := mediatexpack.Clamp01(r) * maxIdx
	sg := mediatexpack.Clamp01(g) * maxIdx
	sb := mediatexpack.Clamp01(b) * maxIdx

	r0 := int(math.Floor(sr))
	g0 := int(math.Floor(sg))
	b0 := int(math.Floor(sb))
	r1 := r0 + 1
	g1 := g0 + 1
	b1 := b0 + 1
	if r1 >= n {
		r1 = n - 1
	}
	if g1 >= n {
		g1 = n - 1
	}
	if b1 >= n {
		b1 = n - 1
	}

	fr := sr - float64(r0)
	fg := sg - float64(g0)
	fb := sb - float64(b0)

	c000 := l.Data[(b0*n+g0)*n+r0]
	c100 := l.Data[(b0*n+g0)*n+r1]
	c010 := l.Data[(b0*n+g1)*n+r0]
	c110 := l.Data[(b0*n+g1)*n+r1]
	c001 := l.Data[(b1*n+g0)*n+r0]
	c101 := l.Data[(b1*n+g0)*n+r1]
	c011 := l.Data[(b1*n+g1)*n+r0]
	c111 := l.Data[(b1*n+g1)*n+r1]

	var out [3]float64
	for ch := 0; ch < 3; ch++ {
		c00 := c000[ch] + (c100[ch]-c000[ch])*fr
		c10 := c010[ch] + (c110[ch]-c010[ch])*fr
		c01 := c001[ch] + (c101[ch]-c001[ch])*fr
		c11 := c011[ch] + (c111[ch]-c011[ch])*fr

		c0 := c00 + (c10-c00)*fg
		c1 := c01 + (c11-c01)*fg
		out[ch] = mediatexpack.Clamp01(c0 + (c1-c0)*fb)
	}
	return out[0], out[1], out[2]
}

// EncodeCube serializes the 3D LUT in standard Adobe/DaVinci/Blender .cube format.
func (l *ColorLUT3D) EncodeCube() []byte {
	var buf bytes.Buffer
	title := strings.ReplaceAll(l.Title, `"`, `'`)
	title = strings.ReplaceAll(title, "\n", " ")
	title = strings.ReplaceAll(title, "\r", " ")
	fmt.Fprintf(&buf, "TITLE %q\n", title)
	buf.WriteString("DOMAIN_MIN 0.000000 0.000000 0.000000\n")
	buf.WriteString("DOMAIN_MAX 1.000000 1.000000 1.000000\n")
	fmt.Fprintf(&buf, "LUT_3D_SIZE %d\n", l.Size)
	for _, c := range l.Data {
		fmt.Fprintf(&buf, "%.6f %.6f %.6f\n", c[0], c[1], c[2])
	}
	return buf.Bytes()
}

// StripImage renders the 3D LUT as a standard horizontal 2D strip PNG of size (N*N) x N
// compatible with Unity, Unreal Engine and Godot post-processing LUT slots.
// Blue selects the horizontal tile b in [0, N-1], red selects x = b*N + r, and green selects y = g.
func (l *ColorLUT3D) StripImage() *image.NRGBA {
	n := l.Size
	img := image.NewNRGBA(image.Rect(0, 0, n*n, n))
	for b := 0; b < n; b++ {
		for g := 0; g < n; g++ {
			for r := 0; r < n; r++ {
				c := l.Data[(b*n+g)*n+r]
				x := b*n + r
				y := g
				img.SetNRGBA(x, y, color.NRGBA{
					R: mediatexpack.QuantizeU8(c[0]),
					G: mediatexpack.QuantizeU8(c[1]),
					B: mediatexpack.QuantizeU8(c[2]),
					A: 255,
				})
			}
		}
	}
	return img
}

// GenerateHaldImage renders a square Hald-CLUT PNG of size (level^3) x (level^3),
// evaluating the full color-grading transform directly at all (level^2)^3 lattice points
// (for example, level 4 produces 64x64 with 16^3 entries; level 8 produces 512x512 with 64^3 entries).
func GenerateHaldImage(opts ColorGradeOptions, level int) (*image.NRGBA, error) {
	if level == 0 {
		level = DefaultHaldLevel
	}
	if level < MinHaldLevel || level > MaxHaldLevel {
		return nil, fmt.Errorf("hald level must be between %d and %d, got %d", MinHaldLevel, MaxHaldLevel, level)
	}
	o, err := opts.Normalized()
	if err != nil {
		return nil, err
	}
	n := level * level
	side := level * level * level
	denom := float64(n - 1)
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for b := 0; b < n; b++ {
		fb := float64(b) / denom
		for g := 0; g < n; g++ {
			fg := float64(g) / denom
			row := (g / level) + b*level
			xOff := (g % level) * n
			for r := 0; r < n; r++ {
				fr := float64(r) / denom
				or, og, ob := evalColorGrade(o, fr, fg, fb)
				img.SetNRGBA(xOff+r, row, color.NRGBA{
					R: mediatexpack.QuantizeU8(or),
					G: mediatexpack.QuantizeU8(og),
					B: mediatexpack.QuantizeU8(ob),
					A: 255,
				})
			}
		}
	}
	return img, nil
}

// ApplyImage grades every pixel of src through the 3D LUT using trilinear interpolation,
// preserving each pixel's original alpha channel.
func (l *ColorLUT3D) ApplyImage(src image.Image) *image.NRGBA {
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			or, og, ob := l.Sample(float64(c.R)/255.0, float64(c.G)/255.0, float64(c.B)/255.0)
			dst.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(or),
				G: mediatexpack.QuantizeU8(og),
				B: mediatexpack.QuantizeU8(ob),
				A: c.A,
			})
		}
	}
	return dst
}

func evalColorGrade(o ColorGradeOptions, r, g, b float64) (float64, float64, float64) {
	r, g, b = applyLUTPreset(o.Preset, r, g, b)

	// Exposure in EV stops, applied in linear light when non-zero.
	if o.Exposure != 0 {
		mult := math.Pow(2.0, o.Exposure)
		r = LinearToSRGB(SrgbToLinear(r) * mult)
		g = LinearToSRGB(SrgbToLinear(g) * mult)
		b = LinearToSRGB(SrgbToLinear(b) * mult)
	}

	// White balance: temperature (cool/warm) and tint (green/magenta).
	if o.Temperature != 0 || o.Tint != 0 {
		r *= 1.0 + 0.25*o.Temperature + 0.12*o.Tint
		g *= 1.0 - 0.22*o.Tint
		b *= 1.0 - 0.25*o.Temperature + 0.12*o.Tint
		r, g, b = mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
	}

	// Lift / Gamma / Gain (ASC CDL / Blender Color Balance).
	if o.Gain[0] != 1 || o.Gain[1] != 1 || o.Gain[2] != 1 {
		r *= o.Gain[0]
		g *= o.Gain[1]
		b *= o.Gain[2]
	}
	if o.Lift[0] != 0 || o.Lift[1] != 0 || o.Lift[2] != 0 {
		r = r + o.Lift[0]*(1.0-r)
		g = g + o.Lift[1]*(1.0-g)
		b = b + o.Lift[2]*(1.0-b)
	}
	r, g, b = mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
	if o.Gamma[0] != 1 {
		r = math.Pow(r, 1.0/o.Gamma[0])
	}
	if o.Gamma[1] != 1 {
		g = math.Pow(g, 1.0/o.Gamma[1])
	}
	if o.Gamma[2] != 1 {
		b = math.Pow(b, 1.0/o.Gamma[2])
	}

	// Contrast around 0.5 pivot.
	if o.Contrast != 1 {
		r = 0.5 + (r-0.5)*o.Contrast
		g = 0.5 + (g-0.5)*o.Contrast
		b = 0.5 + (b-0.5)*o.Contrast
		r, g, b = mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
	}

	// Saturation around Rec.709 luminance.
	if o.Saturation != 1 {
		y := rec709Luma(r, g, b)
		r = y + (r-y)*o.Saturation
		g = y + (g-y)*o.Saturation
		b = y + (b-y)*o.Saturation
	}

	return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
}

func applyLUTPreset(preset ColorLUTPreset, r, g, b float64) (float64, float64, float64) {
	switch preset {
	case LUTPresetNeutral:
		return r, g, b

	case LUTPresetFilmic:
		// Cinematic S-curve contrast with subtle teal shadows and warm golden-skin highlights.
		r = sCurve(r, 0.24)
		g = sCurve(g, 0.22)
		b = sCurve(b, 0.20)
		l := rec709Luma(r, g, b)
		sh := (1.0 - l) * (1.0 - l)
		hi := l * l
		r += -0.035*sh + 0.055*hi
		g += 0.015*sh + 0.020*hi
		b += 0.045*sh - 0.045*hi
		return applySat(mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b), 1.06)

	case LUTPresetCyberpunk:
		// Deep indigo shadows, electric cyan midtones, neon magenta highlights.
		r = sCurve(r, 0.34)
		g = sCurve(g, 0.28)
		b = sCurve(b, 0.30)
		l := rec709Luma(r, g, b)
		sh := (1.0 - l) * (1.0 - l)
		mid := 4.0 * l * (1.0 - l)
		hi := l * l
		r += 0.04*sh - 0.06*mid + 0.14*hi
		g += -0.04*sh + 0.10*mid - 0.05*hi
		b += 0.12*sh + 0.11*mid + 0.10*hi
		return applySat(mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b), 1.28)

	case LUTPresetHorror:
		// Desaturated sickly olive/cold shadows, crushed blacks, pale desaturated highlights.
		r = crushBlacks(r, 0.08)
		g = crushBlacks(g, 0.07)
		b = crushBlacks(b, 0.09)
		r, g, b = applySat(r, g, b, 0.42)
		l := rec709Luma(r, g, b)
		sh := (1.0 - l) * (1.0 - l)
		hi := l * l
		r += -0.025*sh + 0.015*hi
		g += 0.035*sh + 0.020*hi
		b += 0.010*sh - 0.010*hi
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)

	case LUTPresetNoir:
		// High-contrast monochrome with slight silver-blue shadow tint.
		y := rec709Luma(r, g, b)
		y = sCurve(y, 0.52)
		sh := (1.0 - y) * (1.0 - y)
		return mediatexpack.Clamp01(y - 0.015*sh), mediatexpack.Clamp01(y - 0.004*sh), mediatexpack.Clamp01(y + 0.028*sh)

	case LUTPresetWarmSunset:
		// Golden-hour amber highlights and violet-warm shadows.
		r = sCurve(r, 0.18)
		g = sCurve(g, 0.16)
		b = sCurve(b, 0.18)
		l := rec709Luma(r, g, b)
		sh := (1.0 - l) * (1.0 - l)
		hi := l * l
		r += 0.060*sh + 0.110*hi
		g += -0.015*sh + 0.045*hi
		b += 0.055*sh - 0.105*hi
		return applySat(mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b), 1.12)

	case LUTPresetColdArctic:
		// Crisp ice-blue shadows and high-key cool white highlights.
		r = math.Pow(mediatexpack.Clamp01(r), 0.94)
		g = math.Pow(mediatexpack.Clamp01(g), 0.92)
		b = math.Pow(mediatexpack.Clamp01(b), 0.89)
		l := rec709Luma(r, g, b)
		sh := (1.0 - l) * (1.0 - l)
		hi := l * l
		r += -0.065*sh + 0.025*hi
		g += 0.015*sh + 0.045*hi
		b += 0.095*sh + 0.060*hi
		return applySat(mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b), 0.92)

	case LUTPresetVibrantAnime:
		// Punchy saturation boost, clean bright midtones, warm-lit highlights.
		r = math.Pow(mediatexpack.Clamp01(r), 0.90)
		g = math.Pow(mediatexpack.Clamp01(g), 0.91)
		b = math.Pow(mediatexpack.Clamp01(b), 0.92)
		r, g, b = applySat(r, g, b, 1.35)
		l := rec709Luma(r, g, b)
		sh := (1.0 - l) * (1.0 - l)
		hi := l * l
		r += 0.010*sh + 0.045*hi
		g += -0.005*sh + 0.025*hi
		b += 0.035*sh - 0.020*hi
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)

	case LUTPresetSepiaRetro:
		// Warm archival sepia matrix blend with lifted film blacks.
		sr := 0.393*r + 0.769*g + 0.189*b
		sg := 0.349*r + 0.686*g + 0.168*b
		sb := 0.272*r + 0.534*g + 0.131*b
		// Blend 82% sepia with 18% original color, then lift blacks to 0.045 and compress shoulder.
		r = 0.045 + 0.91*(0.18*r+0.82*mediatexpack.Clamp01(sr))
		g = 0.038 + 0.90*(0.18*g+0.82*mediatexpack.Clamp01(sg))
		b = 0.030 + 0.87*(0.18*b+0.82*mediatexpack.Clamp01(sb))
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)

	case LUTPresetNightVision:
		// Luminance-mapped phosphor green tactical NVG response with high shadow gain.
		y := rec709Luma(r, g, b)
		nvg := math.Pow(mediatexpack.Clamp01(y), 0.72)
		bloom := nvg * nvg * nvg
		nr := 0.08*nvg + 0.42*bloom
		ng := 0.04 + 0.94*nvg
		nb := 0.06*nvg + 0.36*bloom
		return mediatexpack.Clamp01(nr), mediatexpack.Clamp01(ng), mediatexpack.Clamp01(nb)
	}
	return r, g, b
}

func rec709Luma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func applySat(r, g, b, sat float64) (float64, float64, float64) {
	y := rec709Luma(r, g, b)
	return mediatexpack.Clamp01(y + (r-y)*sat), mediatexpack.Clamp01(y + (g-y)*sat), mediatexpack.Clamp01(y + (b-y)*sat)
}

func sCurve(v, strength float64) float64 {
	v = mediatexpack.Clamp01(v)
	smooth := v * v * (3.0 - 2.0*v)
	return mediatexpack.Clamp01(v*(1.0-strength) + smooth*strength)
}

func crushBlacks(v, toe float64) float64 {
	v = mediatexpack.Clamp01(v)
	if v <= toe {
		return 0
	}
	return mediatexpack.Clamp01((v - toe) / (1.0 - toe))
}

func SrgbToLinear(c float64) float64 {
	c = mediatexpack.Clamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func LinearToSRGB(c float64) float64 {
	c = mediatexpack.Clamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}
