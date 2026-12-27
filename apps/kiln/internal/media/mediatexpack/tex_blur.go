package mediatexpack

import (
	"errors"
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

// TexBlurMode names a texture blur or sharpening filter mode.
type TexBlurMode string

const (
	TexBlurGaussian    TexBlurMode = "gaussian"
	TexBlurBox         TexBlurMode = "box"
	TexBlurBilateral   TexBlurMode = "bilateral"
	TexBlurDirectional TexBlurMode = "directional"
	TexBlurUnsharp     TexBlurMode = "unsharp"
	// TexBlurZoom averages samples along the line to (CenterX, CenterY), a radial zoom blur.
	TexBlurZoom TexBlurMode = "zoom"
	// TexBlurSpin averages samples along the arc of AngleDeg around (CenterX, CenterY), a rotational blur.
	TexBlurSpin TexBlurMode = "spin"
	// TexBlurHighPass writes the detail layer 0.5 + Amount*(image - Gaussian blur) instead of adding it to the image.
	TexBlurHighPass TexBlurMode = "highpass"
	// TexBlurLaplacian sharpens with the 3x3 Laplacian: the image plus Amount times its difference from the mean of its 8 neighbours.
	TexBlurLaplacian TexBlurMode = "laplacian"
	// TexBlurNormal is TexBlurHighPass for a tangent-space normal map: Amount times the tilt left once the Gaussian blur of the normals is taken away, as a normal map of the fine bumps alone.
	TexBlurNormal TexBlurMode = "normal"
)

// ListTexBlurModes returns all supported texture blur modes in deterministic order.
func ListTexBlurModes() []TexBlurMode {
	return []TexBlurMode{
		TexBlurGaussian,
		TexBlurBox,
		TexBlurBilateral,
		TexBlurDirectional,
		TexBlurUnsharp,
		TexBlurZoom,
		TexBlurSpin,
		TexBlurHighPass,
		TexBlurLaplacian,
		TexBlurNormal,
	}
}

// TexBlurIsSharpen reports whether mode sharpens or extracts detail (unsharp, highpass, laplacian, normal) rather than blurring.
func TexBlurIsSharpen(mode TexBlurMode) bool {
	return mode == TexBlurUnsharp || mode == TexBlurHighPass || mode == TexBlurLaplacian || mode == TexBlurNormal
}

// ParseTexBlurMode parses a texture blur mode name.
func ParseTexBlurMode(s string) (TexBlurMode, error) {
	mode := TexBlurMode(strings.ToLower(strings.TrimSpace(s)))
	switch mode {
	case TexBlurGaussian,
		TexBlurBox,
		TexBlurBilateral,
		TexBlurDirectional,
		TexBlurUnsharp,
		TexBlurZoom,
		TexBlurSpin,
		TexBlurHighPass,
		TexBlurLaplacian,
		TexBlurNormal:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want gaussian, box, bilateral, directional, zoom, spin, unsharp, highpass, laplacian or normal)", s)
	}
}

// Limits of TexBlurOptions shared with the kiln texblur flags.
const (
	TexBlurMaxAmount     = 100.0
	TexBlurMaxIterations = 8
	TexBlurMaxSamples    = 128
)

// TexBlurOptions configures BlurTextureImage and BlurTextureFile.
// Use DefaultTexBlurOptions when overriding fields to zero (such as Amount: 0 or
// PreserveAlpha: false); a bare zero-value TexBlurOptions{} applies Gaussian blur
// with radius 2.0 and alpha preserved.
type TexBlurOptions struct {
	Mode             TexBlurMode
	Radius           float64
	RadiusSet        bool
	SigmaColor       float64
	SigmaColorSet    bool
	AngleDeg         float64
	Amount           float64
	AmountSet        bool
	Threshold        float64
	Tile             bool
	PreserveAlpha    bool
	PreserveAlphaSet bool
	// SigmaSpace is the spatial sigma of the bilateral mode in pixels, with Radius the half-width of its window; 0 uses Radius as the sigma and twice it as the window.
	SigmaSpace float64
	// Iterations repeats a blur mode (not a sharpening one) this many times; 0 runs it once.
	Iterations int
	// Samples is the tap count of the directional, zoom and spin modes (2..128); 0 uses 2*ceil(Radius)+1 for directional and 16 for zoom and spin.
	Samples int
	// Strength is the zoom mode's blur length as a fraction of the distance to the centre, in (0, 1]; 0 without StrengthSet uses 0.15.
	Strength    float64
	StrengthSet bool
	// CenterX and CenterY are the normalized origin of the zoom and spin modes; without CenterSet both are 0.5.
	CenterX   float64
	CenterY   float64
	CenterSet bool
	// Premultiply filters a blur mode in premultiplied alpha, so transparent pixels do not bleed their colour into opaque ones.
	Premultiply bool
	// LumaOnly sharpens luminance alone and keeps each pixel's chroma, in the unsharp, highpass and laplacian modes.
	LumaOnly bool
	// Grayscale writes the filtered colour as its luminance in every mode but normal.
	Grayscale bool
}

// DefaultTexBlurOptions returns blur options with all defaults explicitly set.
func DefaultTexBlurOptions() TexBlurOptions {
	return TexBlurOptions{
		Mode:             TexBlurGaussian,
		Radius:           2.0,
		RadiusSet:        true,
		SigmaColor:       0.15,
		SigmaColorSet:    true,
		AngleDeg:         0.0,
		Amount:           1.0,
		AmountSet:        true,
		Threshold:        0.0,
		Tile:             false,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
	}
}

// TexBlurReport summarizes a completed texture blur or sharpening pass.
type TexBlurReport struct {
	Input          string  `json:"input,omitempty"`
	Output         string  `json:"output,omitempty"`
	Mode           string  `json:"mode"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Radius         float64 `json:"radius"`
	Tile           bool    `json:"tile"`
	MeanLumaBefore float64 `json:"meanLumaBefore"`
	MeanLumaAfter  float64 `json:"meanLumaAfter"`
	// The fields below appear only when their option applies and differs from the default.
	SigmaSpace    float64   `json:"sigmaSpace,omitempty"`
	Iterations    int       `json:"iterations,omitempty"`
	Samples       int       `json:"samples,omitempty"`
	Strength      float64   `json:"strength,omitempty"`
	Center        []float64 `json:"center,omitempty"`
	Premultiplied bool      `json:"premultiplied,omitempty"`
	LumaOnly      bool      `json:"lumaOnly,omitempty"`
	Grayscale     bool      `json:"grayscale,omitempty"`
}

type tblrResolved struct {
	mode          TexBlurMode
	radius        float64
	sigmaColor    float64
	angleDeg      float64
	amount        float64
	threshold     float64
	tile          bool
	preserveAlpha bool
	sigmaSpace    float64
	iterations    int
	samples       int
	strength      float64
	centerX       float64
	centerY       float64
	premultiply   bool
	lumaOnly      bool
	grayscale     bool
}

// BlurTextureImage applies deterministic CPU texture blurring or unsharp mask
// sharpening to src and returns a new non-premultiplied RGBA image with before/after
// luminance statistics.
func BlurTextureImage(src image.Image, opts TexBlurOptions) (*image.NRGBA, TexBlurReport, error) {
	if src == nil {
		return nil, TexBlurReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBlurReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tblrResolveOptions(opts)
	if err != nil {
		return nil, TexBlurReport{}, err
	}

	buf := make([]float64, w*h*4)
	var sumLumaBefore float64
	for y := range h {
		so := y * in.Stride
		rowOff := y * w * 4
		for x := range w {
			po := so + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			a := float64(in.Pix[po+3]) / 255.0
			idx := rowOff + x*4
			buf[idx+0] = r
			buf[idx+1] = g
			buf[idx+2] = b
			buf[idx+3] = a
			sumLumaBefore += tblrLuma(r, g, b)
		}
	}

	if cfg.mode == TexBlurNormal {
		for i := 0; i < len(buf); i += 4 {
			n := tblrUnitNormal([3]float64{buf[i]*2 - 1, buf[i+1]*2 - 1, buf[i+2]*2 - 1})
			buf[i], buf[i+1], buf[i+2] = n[0], n[1], n[2]
		}
	}

	var filtered []float64
	if TexBlurIsSharpen(cfg.mode) {
		filtered = tblrSharpen(buf, w, h, cfg)
	} else {
		filtered = buf
		if cfg.premultiply {
			filtered = tblrPremultiply(buf)
		}
		for range cfg.iterations {
			filtered = tblrBlurPass(filtered, w, h, cfg)
		}
		if cfg.premultiply {
			tblrUnpremultiply(filtered)
		}
	}
	if cfg.grayscale {
		for i := 0; i < len(filtered); i += 4 {
			v := tblrLuma(Clamp01(filtered[i]), Clamp01(filtered[i+1]), Clamp01(filtered[i+2]))
			filtered[i], filtered[i+1], filtered[i+2] = v, v, v
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumLumaAfter float64
	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		rowOff := y * w * 4
		for x := range w {
			idx := rowOff + x*4
			qr := QuantizeU8(filtered[idx+0])
			qg := QuantizeU8(filtered[idx+1])
			qb := QuantizeU8(filtered[idx+2])
			qo := do + x*4
			out.Pix[qo+0] = qr
			out.Pix[qo+1] = qg
			out.Pix[qo+2] = qb
			if cfg.preserveAlpha {
				out.Pix[qo+3] = in.Pix[so+x*4+3]
			} else {
				out.Pix[qo+3] = QuantizeU8(filtered[idx+3])
			}
			sumLumaAfter += tblrLuma(float64(qr)/255.0, float64(qg)/255.0, float64(qb)/255.0)
		}
	}

	n := float64(w * h)
	report := TexBlurReport{
		Mode:           string(cfg.mode),
		Width:          w,
		Height:         h,
		Radius:         cfg.radius,
		Tile:           cfg.tile,
		MeanLumaBefore: sumLumaBefore / n,
		MeanLumaAfter:  sumLumaAfter / n,
		SigmaSpace:     cfg.sigmaSpace,
		Premultiplied:  cfg.premultiply,
		LumaOnly:       cfg.lumaOnly,
		Grayscale:      cfg.grayscale,
	}
	if cfg.iterations > 1 {
		report.Iterations = cfg.iterations
	}
	if cfg.mode == TexBlurZoom || cfg.mode == TexBlurSpin {
		report.Samples = cfg.samples
		report.Center = []float64{cfg.centerX, cfg.centerY}
	} else if cfg.mode == TexBlurDirectional {
		report.Samples = cfg.samples
	}
	if cfg.mode == TexBlurZoom {
		report.Strength = cfg.strength
	}
	return out, report, nil
}

// BlurTextureFile reads a PNG or JPEG texture from inPath, applies BlurTextureImage,
// and atomically writes the result as PNG or JPEG (based on outPath extension) to outPath.
func BlurTextureFile(inPath, outPath string, opts TexBlurOptions) (TexBlurReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBlurReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBlurReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tblrResolveOptions(opts); err != nil {
		return TexBlurReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexBlurReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBlurReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBlurReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	blurred, report, err := BlurTextureImage(src, opts)
	if err != nil {
		return TexBlurReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBlurReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, blurred, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, blurred)
	}
	if err != nil {
		return TexBlurReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// CheckTexBlurOptions reports the first option BlurTextureImage would reject, without the "media: " prefix, so a command can report it as a usage error.
func CheckTexBlurOptions(opts TexBlurOptions) error {
	if _, err := tblrResolveOptions(opts); err != nil {
		return errors.New(strings.TrimPrefix(err.Error(), "media: "))
	}
	return nil
}

func tblrResolveOptions(opts TexBlurOptions) (tblrResolved, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = TexBlurGaussian
	} else {
		var err error
		mode, err = ParseTexBlurMode(string(mode))
		if err != nil {
			return tblrResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 2.0
	}
	if err := tblrCheckRange("radius", radius, 0.5, 64.0); err != nil {
		return tblrResolved{}, err
	}

	sigmaColor := opts.SigmaColor
	if !opts.SigmaColorSet && sigmaColor == 0 {
		sigmaColor = 0.15
	}
	if err := tblrCheckRange("sigma-color", sigmaColor, 0.01, 1.0); err != nil {
		return tblrResolved{}, err
	}

	if math.IsNaN(opts.AngleDeg) || math.IsInf(opts.AngleDeg, 0) {
		return tblrResolved{}, fmt.Errorf("media: angle must be finite, got %v", opts.AngleDeg)
	}

	amount := opts.Amount
	if !opts.AmountSet && amount == 0 {
		amount = 1.0
	}
	if err := tblrCheckRange("amount", amount, 0.0, TexBlurMaxAmount); err != nil {
		return tblrResolved{}, err
	}

	if err := tblrCheckRange("threshold", opts.Threshold, 0.0, 1.0); err != nil {
		return tblrResolved{}, err
	}

	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}

	blur := !TexBlurIsSharpen(mode)
	iterations := opts.Iterations
	if iterations == 0 {
		iterations = 1
	}
	if iterations < 1 || iterations > TexBlurMaxIterations {
		return tblrResolved{}, fmt.Errorf("media: iterations must be between 1 and %d, got %d", TexBlurMaxIterations, iterations)
	}
	if iterations > 1 && !blur {
		return tblrResolved{}, fmt.Errorf("media: iterations repeat a blur mode, not %s", mode)
	}

	if opts.SigmaSpace != 0 {
		if err := tblrCheckRange("sigma-space", opts.SigmaSpace, 0.1, 64.0); err != nil {
			return tblrResolved{}, err
		}
		if mode != TexBlurBilateral {
			return tblrResolved{}, fmt.Errorf("media: sigma-space applies to the bilateral mode, not %s", mode)
		}
	}

	samples := opts.Samples
	if samples != 0 {
		if samples < 2 || samples > TexBlurMaxSamples {
			return tblrResolved{}, fmt.Errorf("media: samples must be between 2 and %d, got %d", TexBlurMaxSamples, samples)
		}
		if mode != TexBlurDirectional && mode != TexBlurZoom && mode != TexBlurSpin {
			return tblrResolved{}, fmt.Errorf("media: samples applies to the directional, zoom and spin modes, not %s", mode)
		}
	} else if mode == TexBlurZoom || mode == TexBlurSpin {
		samples = 16
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 0.15
	}
	if mode == TexBlurZoom && (math.IsNaN(strength) || strength <= 0 || strength > 1) {
		return tblrResolved{}, fmt.Errorf("media: strength must be in (0, 1] for the zoom mode, got %v", strength)
	}

	centerX, centerY := 0.5, 0.5
	if opts.CenterSet {
		centerX, centerY = opts.CenterX, opts.CenterY
	}
	if math.IsNaN(centerX) || math.IsInf(centerX, 0) || math.IsNaN(centerY) || math.IsInf(centerY, 0) {
		return tblrResolved{}, fmt.Errorf("media: center must be finite, got %v,%v", centerX, centerY)
	}

	angle := opts.AngleDeg
	if mode == TexBlurSpin && angle == 0 {
		angle = 15
	}

	if opts.Premultiply && !blur {
		return tblrResolved{}, fmt.Errorf("media: premultiply applies to the blur modes, not %s", mode)
	}
	if opts.LumaOnly && (blur || mode == TexBlurNormal) {
		return tblrResolved{}, fmt.Errorf("media: luma-only applies to the unsharp, highpass and laplacian modes, not %s", mode)
	}
	if opts.Grayscale && mode == TexBlurNormal {
		return tblrResolved{}, errors.New("media: grayscale would destroy the directions the normal mode writes")
	}

	return tblrResolved{
		mode:          mode,
		radius:        radius,
		sigmaColor:    sigmaColor,
		angleDeg:      angle,
		amount:        amount,
		threshold:     opts.Threshold,
		tile:          opts.Tile,
		preserveAlpha: preserveAlpha,
		sigmaSpace:    opts.SigmaSpace,
		iterations:    iterations,
		samples:       samples,
		strength:      strength,
		centerX:       centerX,
		centerY:       centerY,
		premultiply:   opts.Premultiply,
		lumaOnly:      opts.LumaOnly,
		grayscale:     opts.Grayscale,
	}, nil
}

func tblrCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tblrLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// tblrSnapZero drops the rounding error a flat area leaves after its blur is taken away, which would turn its neutral 128 into 127.
func tblrSnapZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

// tblrUnitNormal returns the tangent-space normal v at unit length, its z kept above the surface.
func tblrUnitNormal(v [3]float64) [3]float64 {
	v[2] = max(v[2], 1e-4)
	inv := 1 / math.Sqrt(v[0]*v[0]+v[1]*v[1]+v[2]*v[2])
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func tblrIndex(i, n int, tile bool) int {
	if tile {
		m := i % n
		if m < 0 {
			m += n
		}
		return m
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tblrGaussianKernel(sigma float64) []float64 {
	half := int(math.Ceil(3.0 * sigma))
	if half < 1 {
		half = 1
	}
	kernel := make([]float64, 2*half+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	var sum float64
	for i := -half; i <= half; i++ {
		w := math.Exp(-float64(i*i) * inv2s2)
		kernel[i+half] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range kernel {
		kernel[i] *= invSum
	}
	return kernel
}

func tblrConvolveSeparable(src []float64, w, h int, kernel []float64, tile bool) []float64 {
	half := len(kernel) / 2
	tmp := make([]float64, w*h*4)
	dst := make([]float64, w*h*4)

	// Horizontal pass.
	for y := range h {
		rowOff := y * w * 4
		for x := range w {
			var sr, sg, sb, sa float64
			for k := -half; k <= half; k++ {
				wt := kernel[k+half]
				sx := tblrIndex(x+k, w, tile)
				off := rowOff + sx*4
				sr += src[off+0] * wt
				sg += src[off+1] * wt
				sb += src[off+2] * wt
				sa += src[off+3] * wt
			}
			outOff := rowOff + x*4
			tmp[outOff+0] = sr
			tmp[outOff+1] = sg
			tmp[outOff+2] = sb
			tmp[outOff+3] = sa
		}
	}

	// Vertical pass.
	for y := range h {
		rowOff := y * w * 4
		for x := range w {
			var sr, sg, sb, sa float64
			for k := -half; k <= half; k++ {
				wt := kernel[k+half]
				sy := tblrIndex(y+k, h, tile)
				off := (sy*w + x) * 4
				sr += tmp[off+0] * wt
				sg += tmp[off+1] * wt
				sb += tmp[off+2] * wt
				sa += tmp[off+3] * wt
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr
			dst[outOff+1] = sg
			dst[outOff+2] = sb
			dst[outOff+3] = sa
		}
	}
	return dst
}

func tblrGaussian(src []float64, w, h int, radius float64, tile bool) []float64 {
	kernel := tblrGaussianKernel(radius)
	return tblrConvolveSeparable(src, w, h, kernel, tile)
}

func tblrBox(src []float64, w, h int, radius float64, tile bool) []float64 {
	half := int(math.Round(radius))
	if half < 1 {
		half = 1
	}
	size := 2*half + 1
	wt := 1.0 / float64(size)
	kernel := make([]float64, size)
	for i := range kernel {
		kernel[i] = wt
	}
	return tblrConvolveSeparable(src, w, h, kernel, tile)
}

// tblrBilateral filters with a spatial Gaussian of sigmaSpace over a disc of radius pixels, or, when sigmaSpace is 0, of sigma radius over a disc of twice it.
func tblrBilateral(src []float64, w, h int, radius, sigmaSpace, sigmaColor float64, tile bool) []float64 {
	sigma := sigmaSpace
	half := int(math.Ceil(radius))
	if sigmaSpace == 0 {
		sigma = radius
		half = int(math.Ceil(2.0 * radius))
	}
	if half < 1 {
		half = 1
	}
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	inv2c2 := 1.0 / (2.0 * sigmaColor * sigmaColor)
	r2Max := half * half

	type tblrTap struct {
		dx, dy int
		ws     float64
	}
	taps := make([]tblrTap, 0, (2*half+1)*(2*half+1))
	for dy := -half; dy <= half; dy++ {
		for dx := -half; dx <= half; dx++ {
			d2 := dx*dx + dy*dy
			if d2 > r2Max {
				continue
			}
			taps = append(taps, tblrTap{
				dx: dx,
				dy: dy,
				ws: math.Exp(-float64(d2) * inv2s2),
			})
		}
	}

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		for x := range w {
			cOff := rowOff + x*4
			cr, cg, cb := src[cOff+0], src[cOff+1], src[cOff+2]

			var sr, sg, sb, sa, wSum float64
			for _, tap := range taps {
				nx := tblrIndex(x+tap.dx, w, tile)
				ny := tblrIndex(y+tap.dy, h, tile)
				nOff := (ny*w + nx) * 4
				nr, ng, nb, na := src[nOff+0], src[nOff+1], src[nOff+2], src[nOff+3]

				dr := nr - cr
				dg := ng - cg
				db := nb - cb
				dc2 := (dr*dr + dg*dg + db*db) / 3.0
				wt := tap.ws * math.Exp(-dc2*inv2c2)

				sr += nr * wt
				sg += ng * wt
				sb += nb * wt
				sa += na * wt
				wSum += wt
			}
			invW := 1.0 / wSum
			dst[cOff+0] = sr * invW
			dst[cOff+1] = sg * invW
			dst[cOff+2] = sb * invW
			dst[cOff+3] = sa * invW
		}
	}
	return dst
}

func tblrSampleBilinear(src []float64, w, h int, fx, fy float64, tile bool) (r, g, b, a float64) {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tblrIndex(x0, w, tile)
	ix1 := tblrIndex(x0+1, w, tile)
	iy0 := tblrIndex(y0, h, tile)
	iy1 := tblrIndex(y0+1, h, tile)

	o00 := (iy0*w + ix0) * 4
	o10 := (iy0*w + ix1) * 4
	o01 := (iy1*w + ix0) * 4
	o11 := (iy1*w + ix1) * 4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r = src[o00+0]*w00 + src[o10+0]*w10 + src[o01+0]*w01 + src[o11+0]*w11
	g = src[o00+1]*w00 + src[o10+1]*w10 + src[o01+1]*w01 + src[o11+1]*w11
	b = src[o00+2]*w00 + src[o10+2]*w10 + src[o01+2]*w01 + src[o11+2]*w11
	a = src[o00+3]*w00 + src[o10+3]*w10 + src[o01+3]*w01 + src[o11+3]*w11
	return r, g, b, a
}

// tblrDirectional averages taps along angleDeg from -radius to +radius: samples evenly spaced taps, or one per pixel step when samples is 0.
func tblrDirectional(src []float64, w, h int, radius, angleDeg float64, samples int, tile bool) []float64 {
	rad := angleDeg * math.Pi / 180.0
	dx := math.Cos(rad)
	dy := math.Sin(rad)

	var offsets []float64
	if samples > 0 {
		offsets = make([]float64, samples)
		for s := range samples {
			offsets[s] = (2*float64(s)/float64(samples-1) - 1) * radius
		}
	} else {
		steps := max(int(math.Ceil(radius)), 1)
		stepScale := radius / float64(steps)
		for s := -steps; s <= steps; s++ {
			offsets = append(offsets, float64(s)*stepScale)
		}
	}
	invCount := 1.0 / float64(len(offsets))

	dst := make([]float64, w*h*4)
	for y := range h {
		rowOff := y * w * 4
		fy := float64(y)
		for x := range w {
			fx := float64(x)
			var sr, sg, sb, sa float64
			for _, t := range offsets {
				r, g, b, a := tblrSampleBilinear(src, w, h, fx+t*dx, fy+t*dy, tile)
				sr += r
				sg += g
				sb += b
				sa += a
			}
			outOff := rowOff + x*4
			dst[outOff+0] = sr * invCount
			dst[outOff+1] = sg * invCount
			dst[outOff+2] = sb * invCount
			dst[outOff+3] = sa * invCount
		}
	}
	return dst
}

// tblrBlurPass runs one pass of a blur mode.
func tblrBlurPass(src []float64, w, h int, cfg tblrResolved) []float64 {
	switch cfg.mode {
	case TexBlurBox:
		return tblrBox(src, w, h, cfg.radius, cfg.tile)
	case TexBlurBilateral:
		return tblrBilateral(src, w, h, cfg.radius, cfg.sigmaSpace, cfg.sigmaColor, cfg.tile)
	case TexBlurDirectional:
		return tblrDirectional(src, w, h, cfg.radius, cfg.angleDeg, cfg.samples, cfg.tile)
	case TexBlurZoom:
		return tblrZoom(src, w, h, cfg)
	case TexBlurSpin:
		return tblrSpin(src, w, h, cfg)
	default:
		return tblrGaussian(src, w, h, cfg.radius, cfg.tile)
	}
}

// tblrZoom averages cfg.samples taps on the line from each pixel towards the centre, covering cfg.strength of the distance.
func tblrZoom(src []float64, w, h int, cfg tblrResolved) []float64 {
	cx := cfg.centerX * float64(w-1)
	cy := cfg.centerY * float64(h-1)
	scales := make([]float64, cfg.samples)
	for s := range cfg.samples {
		scales[s] = 1.0 - cfg.strength*(float64(s)/float64(cfg.samples-1))
	}
	return tblrRadialTaps(src, w, h, cfg.tile, func(x, y float64, emit func(sx, sy float64)) {
		vx, vy := x-cx, y-cy
		for _, sc := range scales {
			emit(cx+vx*sc, cy+vy*sc)
		}
	}, cfg.samples)
}

// tblrSpin averages cfg.samples taps on the arc of cfg.angleDeg degrees around the centre, centred on each pixel.
func tblrSpin(src []float64, w, h int, cfg tblrResolved) []float64 {
	cx := cfg.centerX * float64(w-1)
	cy := cfg.centerY * float64(h-1)
	arc := cfg.angleDeg * math.Pi / 180.0
	cosT := make([]float64, cfg.samples)
	sinT := make([]float64, cfg.samples)
	for s := range cfg.samples {
		theta := (float64(s)/float64(cfg.samples-1) - 0.5) * arc
		cosT[s], sinT[s] = math.Cos(theta), math.Sin(theta)
	}
	return tblrRadialTaps(src, w, h, cfg.tile, func(x, y float64, emit func(sx, sy float64)) {
		vx, vy := x-cx, y-cy
		for s := range cosT {
			emit(cx+vx*cosT[s]-vy*sinT[s], cy+vx*sinT[s]+vy*cosT[s])
		}
	}, cfg.samples)
}

// tblrRadialTaps averages, for each pixel, the bilinear samples that taps emits.
func tblrRadialTaps(src []float64, w, h int, tile bool, taps func(x, y float64, emit func(sx, sy float64)), count int) []float64 {
	inv := 1.0 / float64(count)
	dst := make([]float64, w*h*4)
	for y := range h {
		for x := range w {
			var sr, sg, sb, sa float64
			taps(float64(x), float64(y), func(sx, sy float64) {
				r, g, b, a := tblrSampleBilinear(src, w, h, sx, sy, tile)
				sr += r
				sg += g
				sb += b
				sa += a
			})
			o := (y*w + x) * 4
			dst[o+0] = sr * inv
			dst[o+1] = sg * inv
			dst[o+2] = sb * inv
			dst[o+3] = sa * inv
		}
	}
	return dst
}

// tblrPremultiply returns a copy of src with colour multiplied by alpha.
func tblrPremultiply(src []float64) []float64 {
	dst := make([]float64, len(src))
	for i := 0; i < len(src); i += 4 {
		a := src[i+3]
		dst[i+0] = src[i+0] * a
		dst[i+1] = src[i+1] * a
		dst[i+2] = src[i+2] * a
		dst[i+3] = a
	}
	return dst
}

// tblrUnpremultiply divides colour by alpha in place, leaving fully transparent pixels black.
func tblrUnpremultiply(buf []float64) {
	for i := 0; i < len(buf); i += 4 {
		a := Clamp01(buf[i+3])
		if a > 1e-6 {
			buf[i+0] = Clamp01(buf[i+0] / a)
			buf[i+1] = Clamp01(buf[i+1] / a)
			buf[i+2] = Clamp01(buf[i+2] / a)
		} else {
			buf[i+0], buf[i+1], buf[i+2] = 0, 0, 0
		}
		buf[i+3] = a
	}
}

// tblrNeighborAvg8 returns the mean of each pixel's 8 neighbours.
func tblrNeighborAvg8(src []float64, w, h int, tile bool) []float64 {
	dst := make([]float64, w*h*4)
	for y := range h {
		for x := range w {
			o := (y*w + x) * 4
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if dx == 0 && dy == 0 {
						continue
					}
					n := (tblrIndex(y+dy, h, tile)*w + tblrIndex(x+dx, w, tile)) * 4
					for c := range 4 {
						dst[o+c] += src[n+c] * 0.125
					}
				}
			}
		}
	}
	return dst
}

// tblrSharpen runs the unsharp, highpass and laplacian modes: the detail is the image minus a Gaussian blur of cfg.radius, or minus the mean of the 8 neighbours for laplacian, and it applies where the luma detail reaches cfg.threshold.
func tblrSharpen(src []float64, w, h int, cfg tblrResolved) []float64 {
	var ref []float64
	if cfg.mode == TexBlurLaplacian {
		ref = tblrNeighborAvg8(src, w, h, cfg.tile)
	} else {
		ref = tblrGaussian(src, w, h, cfg.radius, cfg.tile)
	}
	amount, threshold := cfg.amount, cfg.threshold
	highPass := cfg.mode == TexBlurHighPass
	dst := make([]float64, w*h*4)
	for i := 0; i < len(src); i += 4 {
		r, g, b, a := src[i+0], src[i+1], src[i+2], src[i+3]
		br, bg, bb, ba := ref[i+0], ref[i+1], ref[i+2], ref[i+3]
		y0, yb := tblrLuma(r, g, b), tblrLuma(br, bg, bb)
		apply := math.Abs(y0-yb) >= threshold
		switch {
		case highPass && cfg.lumaOnly:
			d := 0.0
			if apply {
				d = y0 - yb
			}
			v := Clamp01(0.5 + amount*d)
			dst[i+0], dst[i+1], dst[i+2] = v, v, v
		case highPass:
			var dr, dg, db float64
			if apply {
				dr, dg, db = tblrSnapZero(r-br), tblrSnapZero(g-bg), tblrSnapZero(b-bb)
			}
			if cfg.grayscale {
				dr = tblrLuma(dr, dg, db)
				dg, db = dr, dr
			}
			dst[i+0] = Clamp01(0.5 + amount*dr)
			dst[i+1] = Clamp01(0.5 + amount*dg)
			dst[i+2] = Clamp01(0.5 + amount*db)
		case cfg.mode == TexBlurNormal:
			n := tblrUnitNormal([3]float64{amount * tblrSnapZero(r-br), amount * tblrSnapZero(g-bg), amount*tblrSnapZero(b-bb) + 1})
			dst[i+0], dst[i+1], dst[i+2] = n[0]*0.5+0.5, n[1]*0.5+0.5, n[2]*0.5+0.5
		case !apply:
			dst[i+0], dst[i+1], dst[i+2] = r, g, b
		case cfg.lumaOnly:
			y1 := Clamp01(y0 + amount*(y0-yb))
			if y0 > 1e-6 {
				scale := y1 / y0
				dst[i+0] = Clamp01(r * scale)
				dst[i+1] = Clamp01(g * scale)
				dst[i+2] = Clamp01(b * scale)
			} else {
				dst[i+0], dst[i+1], dst[i+2] = y1, y1, y1
			}
		default:
			dst[i+0] = Clamp01(r + amount*(r-br))
			dst[i+1] = Clamp01(g + amount*(g-bg))
			dst[i+2] = Clamp01(b + amount*(b-bb))
		}
		if !cfg.preserveAlpha && !highPass && cfg.mode != TexBlurNormal && math.Abs(a-ba) >= threshold {
			dst[i+3] = Clamp01(a + amount*(a-ba))
		} else {
			dst[i+3] = a
		}
	}
	return dst
}
