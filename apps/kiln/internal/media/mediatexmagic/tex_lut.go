package mediatexmagic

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

// TexLUTPreset names a built-in 3D color grading LUT preset.
type TexLUTPreset string

const (
	TexLUTPresetIdentity      TexLUTPreset = "identity"
	TexLUTPresetTealOrange    TexLUTPreset = "teal-orange"
	TexLUTPresetNoirBW        TexLUTPreset = "noir-bw"
	TexLUTPresetVintageWarm   TexLUTPreset = "vintage-warm"
	TexLUTPresetCyberMagenta  TexLUTPreset = "cyber-magenta"
	TexLUTPresetBleachBypass  TexLUTPreset = "bleach-bypass"
	TexLUTPresetForestEmerald TexLUTPreset = "forest-emerald"
	TexLUTPresetHorrorDesat   TexLUTPreset = "horror-desat"
)

// ListTexLUTPresets returns all supported 3D LUT presets in deterministic order.
func ListTexLUTPresets() []TexLUTPreset {
	return []TexLUTPreset{
		TexLUTPresetIdentity,
		TexLUTPresetTealOrange,
		TexLUTPresetNoirBW,
		TexLUTPresetVintageWarm,
		TexLUTPresetCyberMagenta,
		TexLUTPresetBleachBypass,
		TexLUTPresetForestEmerald,
		TexLUTPresetHorrorDesat,
	}
}

// ParseTexLUTPreset parses a 3D LUT preset name.
func ParseTexLUTPreset(s string) (TexLUTPreset, error) {
	p := TexLUTPreset(strings.ToLower(strings.TrimSpace(s)))
	switch p {
	case TexLUTPresetIdentity,
		TexLUTPresetTealOrange,
		TexLUTPresetNoirBW,
		TexLUTPresetVintageWarm,
		TexLUTPresetCyberMagenta,
		TexLUTPresetBleachBypass,
		TexLUTPresetForestEmerald,
		TexLUTPresetHorrorDesat:
		return p, nil
	default:
		return "", fmt.Errorf("unknown LUT preset %q (want identity, teal-orange, noir-bw, vintage-warm, cyber-magenta, bleach-bypass, forest-emerald or horror-desat)", s)
	}
}

// Image layouts of a 3D LUT: the N*N x N strip game engines read and the square Hald CLUT photo tools read, whose side is N to the power 1.5.
const (
	TexLUTLayoutStrip = "strip"
	TexLUTLayoutHald  = "hald"
)

// TexLUTGenOptions configures GenerateStripLUT and GenerateLUTFile.
type TexLUTGenOptions struct {
	Preset TexLUTPreset
	// Layout is strip, the default, or hald.
	Layout string
	// Size is the number of colours along each axis of the cube: 4 to 64 for a strip, 16 when 0, and a square number from 4 to 256 for a Hald CLUT, 64 when 0.
	Size int
}

// DefaultTexLUTGenOptions returns LUT generation options with defaults explicitly set.
func DefaultTexLUTGenOptions() TexLUTGenOptions {
	return TexLUTGenOptions{
		Preset: TexLUTPresetIdentity,
		Size:   16,
	}
}

// TexLUTApplyOptions configures ApplyLUTFile.
// Use DefaultTexLUTApplyOptions when overriding Strength to 0 or PreserveAlpha to false;
// a bare zero-value struct defaults to Strength 1.0 and PreserveAlpha true.
type TexLUTApplyOptions struct {
	Preset           TexLUTPreset
	LUTPath          string
	Strength         float64
	StrengthSet      bool
	PreserveAlpha    bool
	PreserveAlphaSet bool
}

// DefaultTexLUTApplyOptions returns LUT application options with defaults explicitly set.
func DefaultTexLUTApplyOptions() TexLUTApplyOptions {
	return TexLUTApplyOptions{
		Strength:         1.0,
		StrengthSet:      true,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// TexLUTReport summarizes a LUT generation or application pass.
type TexLUTReport struct {
	Mode     string  `json:"mode"`
	Layout   string  `json:"layout,omitempty"`
	Input    string  `json:"input,omitempty"`
	LUT      string  `json:"lut,omitempty"`
	Output   string  `json:"output,omitempty"`
	Preset   string  `json:"preset,omitempty"`
	LUTSize  int     `json:"lutSize"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Strength float64 `json:"strength"`
}

// GenerateStripLUT generates an Unreal/Unity/Godot-compatible horizontal strip 3D LUT
// of dimensions (N*N x N), where blue slice b occupies x = b*N + r and y = g.
func GenerateStripLUT(opts TexLUTGenOptions) (*image.NRGBA, TexLUTReport, error) {
	opts.Layout = TexLUTLayoutStrip
	preset, size, err := tlutResolveGenOptions(opts)
	if err != nil {
		return nil, TexLUTReport{}, err
	}
	img := tlutStrip(preset, size)
	return img, TexLUTReport{
		Mode:     "gen",
		Layout:   TexLUTLayoutStrip,
		Preset:   string(preset),
		LUTSize:  size,
		Width:    size * size,
		Height:   size,
		Strength: 1.0,
	}, nil
}

// tlutStrip renders preset as a strip of size slices.
func tlutStrip(preset TexLUTPreset, size int) *image.NRGBA {
	w := size * size
	h := size
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	inv := 1.0 / float64(size-1)

	for b := range size {
		bf := float64(b) * inv
		xBase := b * size
		for g := range size {
			gf := float64(g) * inv
			rowOff := g * img.Stride
			for r := range size {
				rf := float64(r) * inv
				or, og, ob := tlutEvalPreset(preset, rf, gf, bf)
				po := rowOff + (xBase+r)*4
				img.Pix[po+0] = mediatexpack.QuantizeU8(or)
				img.Pix[po+1] = mediatexpack.QuantizeU8(og)
				img.Pix[po+2] = mediatexpack.QuantizeU8(ob)
				img.Pix[po+3] = 255
			}
		}
	}
	return img
}

// tlutHaldLevel returns the level of a Hald CLUT whose cube has size colours along each axis, its square root, and whether size has one of at least 2.
func tlutHaldLevel(size int) (int, bool) {
	level := int(math.Round(math.Sqrt(float64(size))))
	return level, level >= 2 && level*level == size
}

// tlutStripToHald lays the rows of a strip of size slices out as a square Hald CLUT, whose pixels run through red, then green, then blue.
func tlutStripToHald(strip *image.NRGBA, size, level int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, level*size, level*size))
	tlutEachRow(size, level, func(sx, sy, hx, hy int) {
		copy(out.Pix[out.PixOffset(hx, hy):][:size*4], strip.Pix[strip.PixOffset(sx, sy):])
	})
	return out
}

// tlutHaldToStrip is the inverse of tlutStripToHald.
func tlutHaldToStrip(hald *image.NRGBA, size, level int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size*size, size))
	tlutEachRow(size, level, func(sx, sy, hx, hy int) {
		copy(out.Pix[out.PixOffset(sx, sy):][:size*4], hald.Pix[hald.PixOffset(hx, hy):])
	})
	return out
}

// tlutEachRow calls f with where each run of size reds starts in a strip and in a Hald CLUT.
func tlutEachRow(size, level int, f func(stripX, stripY, haldX, haldY int)) {
	for b := range size {
		for g := range size {
			f(b*size, g, g%level*size, b*level+g/level)
		}
	}
}

// tlutAsStrip returns lut, a strip or a Hald CLUT, as a strip.
func tlutAsStrip(lut *image.NRGBA) (strip *image.NRGBA, layout string, err error) {
	w, h := lut.Bounds().Dx(), lut.Bounds().Dy()
	if w == h && w >= 8 {
		if level := int(math.Round(math.Cbrt(float64(w)))); level*level*level == w {
			return tlutHaldToStrip(lut, level*level, level), TexLUTLayoutHald, nil
		}
	}
	if _, err := tlutValidateStripDimensions(lut); err != nil {
		return nil, "", err
	}
	return lut, TexLUTLayoutStrip, nil
}

// GenerateLUTFile generates a 3D LUT in either layout and atomically writes it as a PNG to outPath.
func GenerateLUTFile(outPath string, opts TexLUTGenOptions) (TexLUTReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexLUTReport{}, fmt.Errorf("media: output path is empty")
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexLUTReport{}, diag.Usagef("media: LUT output must be .png, got %q", ext)
	}

	preset, size, err := tlutResolveGenOptions(opts)
	if err != nil {
		return TexLUTReport{}, err
	}
	layout := TexLUTLayoutStrip
	img := tlutStrip(preset, size)
	if level, ok := tlutHaldLevel(size); ok && opts.Layout == TexLUTLayoutHald {
		layout, img = TexLUTLayoutHald, tlutStripToHald(img, size, level)
	}
	report := TexLUTReport{
		Mode:     "gen",
		Layout:   layout,
		Preset:   string(preset),
		LUTSize:  size,
		Width:    img.Bounds().Dx(),
		Height:   img.Bounds().Dy(),
		Strength: 1.0,
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexLUTReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexLUTReport{}, err
	}

	report.Output = outPath
	return report, nil
}

// ApplyStripLUT applies a horizontal strip 3D LUT (width == height*height) to src using
// deterministic trilinear interpolation blended by strength in [0, 1].
func ApplyStripLUT(src image.Image, lut image.Image, strength float64, preserveAlpha bool) (*image.NRGBA, error) {
	if src == nil {
		return nil, fmt.Errorf("media: input image is nil")
	}
	if lut == nil {
		return nil, fmt.Errorf("media: LUT image is nil")
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return nil, fmt.Errorf("media: strength must be between 0 and 1, got %v", strength)
	}

	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("media: input image is empty")
	}

	lutImg := mediatexpack.InternalToNRGBA(lut)
	n, err := tlutValidateStripDimensions(lutImg)
	if err != nil {
		return nil, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	scale := float64(n - 1)
	maxIdx := n - 1

	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		for x := range w {
			po := so + x*4
			qo := do + x*4

			r0 := in.Pix[po+0]
			g0 := in.Pix[po+1]
			b0 := in.Pix[po+2]
			a0 := in.Pix[po+3]

			if strength == 0 {
				out.Pix[qo+0] = r0
				out.Pix[qo+1] = g0
				out.Pix[qo+2] = b0
			} else {
				rf := float64(r0) / 255.0
				gf := float64(g0) / 255.0
				bf := float64(b0) / 255.0

				lr, lg, lb := tlutSampleTrilinear(lutImg, n, maxIdx, rf*scale, gf*scale, bf*scale)
				out.Pix[qo+0] = mediatexpack.QuantizeU8(rf + (lr-rf)*strength)
				out.Pix[qo+1] = mediatexpack.QuantizeU8(gf + (lg-gf)*strength)
				out.Pix[qo+2] = mediatexpack.QuantizeU8(bf + (lb-bf)*strength)
			}

			if preserveAlpha {
				out.Pix[qo+3] = a0
			} else {
				out.Pix[qo+3] = 255
			}
		}
	}

	return out, nil
}

// ApplyLUTFile reads a PNG or JPEG image from inPath, applies either a strip or Hald CLUT image (opts.LUTPath), told apart by its shape, or a built-in preset (opts.Preset), and atomically writes the result to outPath.
func ApplyLUTFile(inPath, outPath string, opts TexLUTApplyOptions) (TexLUTReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexLUTReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexLUTReport{}, fmt.Errorf("media: output path is empty")
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexLUTReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	lutPath := strings.TrimSpace(opts.LUTPath)
	presetRaw := strings.TrimSpace(string(opts.Preset))
	if lutPath != "" && presetRaw != "" {
		return TexLUTReport{}, fmt.Errorf("media: LUTPath and Preset are mutually exclusive")
	}
	if lutPath == "" && presetRaw == "" {
		return TexLUTReport{}, fmt.Errorf("media: either LUTPath or Preset is required")
	}

	var preset TexLUTPreset
	if presetRaw != "" {
		var err error
		preset, err = ParseTexLUTPreset(presetRaw)
		if err != nil {
			return TexLUTReport{}, fmt.Errorf("media: %w", err)
		}
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 1.0
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return TexLUTReport{}, fmt.Errorf("media: strength must be between 0 and 1, got %v", strength)
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	srcFile, err := os.Open(inPath)
	if err != nil {
		return TexLUTReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer srcFile.Close()

	srcImg, _, err := image.Decode(srcFile)
	if err != nil {
		return TexLUTReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	var lutImg image.Image
	var lutSize int
	var layout string
	if lutPath != "" {
		lf, err := os.Open(lutPath)
		if err != nil {
			return TexLUTReport{}, fmt.Errorf("media: open LUT %s: %w", lutPath, err)
		}
		defer lf.Close()

		decodedLUT, _, err := image.Decode(lf)
		if err != nil {
			return TexLUTReport{}, fmt.Errorf("media: decode LUT %s: %w", lutPath, err)
		}
		strip, l, err := tlutAsStrip(mediatexpack.InternalToNRGBA(decodedLUT))
		if err != nil {
			return TexLUTReport{}, err
		}
		lutImg, lutSize, layout = strip, strip.Bounds().Dy(), l
	} else {
		lutSize = 32
		if preset == TexLUTPresetIdentity {
			lutSize = 16
		}
		genLUT, _, err := GenerateStripLUT(TexLUTGenOptions{Preset: preset, Size: lutSize})
		if err != nil {
			return TexLUTReport{}, err
		}
		lutImg = genLUT
	}

	outImg, err := ApplyStripLUT(srcImg, lutImg, strength, preserveAlpha)
	if err != nil {
		return TexLUTReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexLUTReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, outImg)
	}
	if err != nil {
		return TexLUTReport{}, err
	}

	return TexLUTReport{
		Mode:     "apply",
		Layout:   layout,
		Input:    inPath,
		LUT:      lutPath,
		Output:   outPath,
		Preset:   string(preset),
		LUTSize:  lutSize,
		Width:    outImg.Bounds().Dx(),
		Height:   outImg.Bounds().Dy(),
		Strength: strength,
	}, nil
}

func tlutResolveGenOptions(opts TexLUTGenOptions) (TexLUTPreset, int, error) {
	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = TexLUTPresetIdentity
	} else {
		var err error
		preset, err = ParseTexLUTPreset(string(preset))
		if err != nil {
			return "", 0, fmt.Errorf("media: %w", err)
		}
	}

	size := opts.Size
	switch opts.Layout {
	case "", TexLUTLayoutStrip:
		if size == 0 {
			size = 16
		}
		if size < 4 || size > 64 {
			return "", 0, fmt.Errorf("media: strip LUT size must be between 4 and 64, got %d", size)
		}
	case TexLUTLayoutHald:
		if size == 0 {
			size = 64
		}
		if _, ok := tlutHaldLevel(size); !ok || size > 256 {
			return "", 0, fmt.Errorf("media: Hald CLUT size must be a square number from 4 to 256, such as 16, 25, 36 or 64, got %d", size)
		}
	default:
		return "", 0, fmt.Errorf("media: LUT layout must be strip or hald, got %q", opts.Layout)
	}

	return preset, size, nil
}

func tlutValidateStripDimensions(lut *image.NRGBA) (int, error) {
	w := lut.Bounds().Dx()
	h := lut.Bounds().Dy()
	if h < 2 || w != h*h {
		return 0, fmt.Errorf("media: invalid LUT dimensions %dx%d (want an N*N x N strip with N >= 2 or a square Hald CLUT whose side is a cube number, such as 64 or 512)", w, h)
	}
	return h, nil
}

func tlutSampleCell(lut *image.NRGBA, n, r, g, b int) (float64, float64, float64) {
	po := g*lut.Stride + (b*n+r)*4
	return float64(lut.Pix[po+0]) / 255.0,
		float64(lut.Pix[po+1]) / 255.0,
		float64(lut.Pix[po+2]) / 255.0
}

func tlutSampleTrilinear(lut *image.NRGBA, n, maxIdx int, rx, gx, bx float64) (float64, float64, float64) {
	rLo := int(math.Floor(rx))
	gLo := int(math.Floor(gx))
	bLo := int(math.Floor(bx))

	rHi := rLo + 1
	if rHi > maxIdx {
		rHi = maxIdx
	}
	gHi := gLo + 1
	if gHi > maxIdx {
		gHi = maxIdx
	}
	bHi := bLo + 1
	if bHi > maxIdx {
		bHi = maxIdx
	}

	fr := rx - float64(rLo)
	fg := gx - float64(gLo)
	fb := bx - float64(bLo)

	r000, g000, b000 := tlutSampleCell(lut, n, rLo, gLo, bLo)
	r100, g100, b100 := tlutSampleCell(lut, n, rHi, gLo, bLo)
	r010, g010, b010 := tlutSampleCell(lut, n, rLo, gHi, bLo)
	r110, g110, b110 := tlutSampleCell(lut, n, rHi, gHi, bLo)
	r001, g001, b001 := tlutSampleCell(lut, n, rLo, gLo, bHi)
	r101, g101, b101 := tlutSampleCell(lut, n, rHi, gLo, bHi)
	r011, g011, b011 := tlutSampleCell(lut, n, rLo, gHi, bHi)
	r111, g111, b111 := tlutSampleCell(lut, n, rHi, gHi, bHi)

	// Interpolate along R.
	r00, g00, b00 := tlutLerp3(r000, g000, b000, r100, g100, b100, fr)
	r10, g10, b10 := tlutLerp3(r010, g010, b010, r110, g110, b110, fr)
	r01, g01, b01 := tlutLerp3(r001, g001, b001, r101, g101, b101, fr)
	r11, g11, b11 := tlutLerp3(r011, g011, b011, r111, g111, b111, fr)

	// Interpolate along G.
	r0, g0, b0 := tlutLerp3(r00, g00, b00, r10, g10, b10, fg)
	r1, g1, b1 := tlutLerp3(r01, g01, b01, r11, g11, b11, fg)

	// Interpolate along B.
	return tlutLerp3(r0, g0, b0, r1, g1, b1, fb)
}

func tlutLerp3(r0, g0, b0, r1, g1, b1, t float64) (float64, float64, float64) {
	return r0 + (r1-r0)*t, g0 + (g1-g0)*t, b0 + (b1-b0)*t
}

func tlutLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tlutSCurve(x, amount float64) float64 {
	x = mediatexpack.Clamp01(x)
	s := x * x * (3.0 - 2.0*x)
	return mediatexpack.Clamp01(x + (s-x)*amount)
}

func tlutContrast(x, factor float64) float64 {
	return mediatexpack.Clamp01((x-0.5)*factor + 0.5)
}

func tlutAdjustSaturation(r, g, b, sat float64) (float64, float64, float64) {
	l := tlutLuma(r, g, b)
	return mediatexpack.Clamp01(l + (r-l)*sat), mediatexpack.Clamp01(l + (g-l)*sat), mediatexpack.Clamp01(l + (b-l)*sat)
}

func tlutEvalPreset(preset TexLUTPreset, r, g, b float64) (float64, float64, float64) {
	switch preset {
	case TexLUTPresetIdentity:
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)

	case TexLUTPresetTealOrange:
		// Split-tone cinematic look: cool teal shadows, warm orange highlights, mild S-curve.
		r = tlutSCurve(r, 0.22)
		g = tlutSCurve(g, 0.22)
		b = tlutSCurve(b, 0.22)
		l := tlutLuma(r, g, b)
		shadowW := (1.0 - l) * (1.0 - l)
		hiW := l * l
		r = mediatexpack.Clamp01(r - 0.16*shadowW + 0.18*hiW)
		g = mediatexpack.Clamp01(g + 0.05*shadowW + 0.05*hiW)
		b = mediatexpack.Clamp01(b + 0.18*shadowW - 0.18*hiW)
		return tlutAdjustSaturation(r, g, b, 1.12)

	case TexLUTPresetNoirBW:
		// High-contrast monochrome film noir.
		l := tlutLuma(r, g, b)
		v := tlutContrast(tlutSCurve(l, 0.40), 1.28)
		return v, v, v

	case TexLUTPresetVintageWarm:
		// Faded warm film stock with lifted blacks and golden highlights.
		r, g, b = tlutAdjustSaturation(r, g, b, 0.82)
		r = mediatexpack.Clamp01(0.06 + r*0.92 + 0.08*r)
		g = mediatexpack.Clamp01(0.05 + g*0.90 + 0.02*g)
		b = mediatexpack.Clamp01(0.04 + b*0.80 - 0.05*b)
		r = tlutSCurve(r, 0.15)
		g = tlutSCurve(g, 0.15)
		b = tlutSCurve(b, 0.15)
		return r, g, b

	case TexLUTPresetCyberMagenta:
		// Cyberpunk neon grade: deep electric blue shadows, vibrant magenta-pink highlights.
		r = tlutContrast(tlutSCurve(r, 0.25), 1.18)
		g = tlutContrast(tlutSCurve(g, 0.25), 1.15)
		b = tlutContrast(tlutSCurve(b, 0.25), 1.18)
		l := tlutLuma(r, g, b)
		mid := 4.0 * l * (1.0 - l)
		shadowW := (1.0 - l) * (1.0 - l)
		r = mediatexpack.Clamp01(r + 0.16*mid + 0.12*l - 0.08*shadowW)
		g = mediatexpack.Clamp01(g - 0.14*mid + 0.04*shadowW)
		b = mediatexpack.Clamp01(b + 0.16*shadowW + 0.14*mid)
		return tlutAdjustSaturation(r, g, b, 1.25)

	case TexLUTPresetBleachBypass:
		// Silver-retention cinema look: heavily desaturated, high contrast, cool steel sheen.
		r, g, b = tlutAdjustSaturation(r, g, b, 0.42)
		r = tlutContrast(tlutSCurve(r, 0.45), 1.32)
		g = tlutContrast(tlutSCurve(g, 0.45), 1.32)
		b = tlutContrast(tlutSCurve(b, 0.45), 1.32)
		l := tlutLuma(r, g, b)
		shadowW := 1.0 - l
		r = mediatexpack.Clamp01(r - 0.04*shadowW)
		g = mediatexpack.Clamp01(g + 0.01*shadowW)
		b = mediatexpack.Clamp01(b + 0.06*shadowW)
		return r, g, b

	case TexLUTPresetForestEmerald:
		// Lush woodland emerald grade: rich emerald greens, deep teal shadows, warm sunlit highlights.
		l := tlutLuma(r, g, b)
		shadowW := (1.0 - l) * (1.0 - l)
		hiW := l * l
		r = mediatexpack.Clamp01(r - 0.10*shadowW + 0.06*hiW)
		g = mediatexpack.Clamp01(g + 0.10*shadowW + 0.12*(1.0-shadowW)*0.8 + 0.04*hiW)
		b = mediatexpack.Clamp01(b + 0.06*shadowW - 0.12*hiW)
		r = tlutSCurve(r, 0.20)
		g = tlutSCurve(g, 0.20)
		b = tlutSCurve(b, 0.20)
		return tlutAdjustSaturation(r, g, b, 1.10)

	case TexLUTPresetHorrorDesat:
		// Gritty survival-horror grade: desaturated, darkened midtones, cold sickly green-blue cast.
		r, g, b = tlutAdjustSaturation(r, g, b, 0.35)
		r = math.Pow(mediatexpack.Clamp01(r), 1.25)
		g = math.Pow(mediatexpack.Clamp01(g), 1.18)
		b = math.Pow(mediatexpack.Clamp01(b), 1.15)
		r = tlutContrast(r, 1.15) * 0.90
		g = tlutContrast(g, 1.15) * 0.98
		b = tlutContrast(b, 1.15) * 0.96
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)

	default:
		return mediatexpack.Clamp01(r), mediatexpack.Clamp01(g), mediatexpack.Clamp01(b)
	}
}
