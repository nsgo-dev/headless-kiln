package mediacore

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

// Supported high-pass micro-detail extraction modes for TexDetail and TexDetailFile.
const (
	TexDetailModeOverlay = "overlay"
	TexDetailModeEnhance = "enhance"
	TexDetailModeLowpass = "lowpass"
	TexDetailModeNormal  = "normal"
)

const (
	tdtlDefaultRadius   = 4.0
	tdtlDefaultStrength = 1.0
)

// TexDetailOptions configures TexDetail and TexDetailFile.
// Use DefaultTexDetailOptions to start from the standard defaults
// (Mode="overlay", Radius=4.0, Strength=1.0, Grayscale=false, Wrap=true).
type TexDetailOptions struct {
	Mode      string
	Radius    float64
	Strength  float64
	Grayscale bool
	Wrap      bool
}

// DefaultTexDetailOptions returns high-pass micro-detail extraction options with all defaults set.
func DefaultTexDetailOptions() TexDetailOptions {
	return TexDetailOptions{
		Mode:      TexDetailModeOverlay,
		Radius:    tdtlDefaultRadius,
		Strength:  tdtlDefaultStrength,
		Grayscale: false,
		Wrap:      true,
	}
}

// TexDetailReport summarizes a completed high-pass micro-detail extraction pass.
type TexDetailReport struct {
	Input     string     `json:"input,omitempty"`
	Output    string     `json:"output,omitempty"`
	Width     int        `json:"width"`
	Height    int        `json:"height"`
	Mode      string     `json:"mode"`
	Radius    float64    `json:"radius"`
	Strength  float64    `json:"strength"`
	Grayscale bool       `json:"grayscale"`
	Wrap      bool       `json:"wrap"`
	MeanRGB   [3]float64 `json:"meanRGB"`
	DetailRMS float64    `json:"detailRMS"`
}

type tdtlResolved struct {
	mode      string
	radius    float64
	strength  float64
	grayscale bool
	wrap      bool
}

// ParseTexDetailMode validates and normalizes a -mode value.
func ParseTexDetailMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexDetailModeOverlay, nil
	}
	switch m {
	case TexDetailModeOverlay,
		TexDetailModeEnhance,
		TexDetailModeLowpass,
		TexDetailModeNormal:
		return m, nil
	default:
		return "", fmt.Errorf("unknown detail mode %q (want overlay, enhance, lowpass or normal)", raw)
	}
}

// TexDetail extracts high-frequency micro-detail (or low-frequency macro-base) from img
// using a separable Gaussian low-pass filter, returning an 8-bit NRGBA image and summary statistics.
func TexDetail(img image.Image, opts TexDetailOptions) (*image.NRGBA, TexDetailReport, error) {
	if img == nil {
		return nil, TexDetailReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexDetailReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tdtlResolveOptions(opts)
	if err != nil {
		return nil, TexDetailReport{}, err
	}

	n := w * h
	src := make([][3]float64, n)
	if cfg.mode == TexDetailModeNormal {
		for y := range h {
			row := y * in.Stride
			for x := range w {
				off := row + x*4
				src[y*w+x] = tdtlDecodeNormal(in.Pix[off+0], in.Pix[off+1], in.Pix[off+2])
			}
		}
	} else {
		const inv255 = 1.0 / 255.0
		for y := range h {
			row := y * in.Stride
			for x := range w {
				off := row + x*4
				src[y*w+x] = [3]float64{
					float64(in.Pix[off+0]) * inv255,
					float64(in.Pix[off+1]) * inv255,
					float64(in.Pix[off+2]) * inv255,
				}
			}
		}
	}

	kernel := tdtlGaussianKernel(cfg.radius)
	low := tdtlGaussianBlur(src, w, h, kernel, cfg.wrap)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumR, sumG, sumB float64
	var sumSqDetail float64

	for y := range h {
		inRow := y * in.Stride
		outRow := y * out.Stride
		for x := range w {
			idx := y*w + x
			inOff := inRow + x*4
			outOff := outRow + x*4

			s := src[idx]
			l := low[idx]
			dr := tdtlSnapZero((s[0] - l[0]) * cfg.strength)
			dg := tdtlSnapZero((s[1] - l[1]) * cfg.strength)
			db := tdtlSnapZero((s[2] - l[2]) * cfg.strength)

			var rOut, gOut, bOut float64
			switch cfg.mode {
			case TexDetailModeOverlay:
				if cfg.grayscale {
					dl := tdtlLuma(dr, dg, db)
					dr, dg, db = dl, dl, dl
				}
				rOut = mediatexpack.Clamp01(0.5 + dr)
				gOut = mediatexpack.Clamp01(0.5 + dg)
				bOut = mediatexpack.Clamp01(0.5 + db)
			case TexDetailModeEnhance:
				rOut = mediatexpack.Clamp01(s[0] + dr)
				gOut = mediatexpack.Clamp01(s[1] + dg)
				bOut = mediatexpack.Clamp01(s[2] + db)
				if cfg.grayscale {
					lum := tdtlLuma(rOut, gOut, bOut)
					rOut, gOut, bOut = lum, lum, lum
				}
			case TexDetailModeLowpass:
				rOut = mediatexpack.Clamp01(l[0])
				gOut = mediatexpack.Clamp01(l[1])
				bOut = mediatexpack.Clamp01(l[2])
				if cfg.grayscale {
					lum := tdtlLuma(rOut, gOut, bOut)
					rOut, gOut, bOut = lum, lum, lum
				}
			case TexDetailModeNormal:
				nd := tdtlNormalizeVec3([3]float64{dr, dg, db + 1.0})
				rOut = mediatexpack.Clamp01(nd[0]*0.5 + 0.5)
				gOut = mediatexpack.Clamp01(nd[1]*0.5 + 0.5)
				bOut = mediatexpack.Clamp01(nd[2]*0.5 + 0.5)
			}

			sumSqDetail += dr*dr + dg*dg + db*db

			ru := tdtlToU8(rOut)
			gu := tdtlToU8(gOut)
			bu := tdtlToU8(bOut)
			out.Pix[outOff+0] = ru
			out.Pix[outOff+1] = gu
			out.Pix[outOff+2] = bu
			out.Pix[outOff+3] = in.Pix[inOff+3]

			sumR += float64(ru) / 255.0
			sumG += float64(gu) / 255.0
			sumB += float64(bu) / 255.0
		}
	}

	invN := 1.0 / float64(n)
	report := TexDetailReport{
		Width:     w,
		Height:    h,
		Mode:      cfg.mode,
		Radius:    cfg.radius,
		Strength:  cfg.strength,
		Grayscale: cfg.grayscale,
		Wrap:      cfg.wrap,
		MeanRGB: [3]float64{
			tdtlRound6(sumR * invN),
			tdtlRound6(sumG * invN),
			tdtlRound6(sumB * invN),
		},
		DetailRMS: tdtlRound6(math.Sqrt(sumSqDetail / (3.0 * float64(n)))),
	}
	return out, report, nil
}

// TexDetailFile loads inPath, runs TexDetail, and atomically writes the resulting PNG to outPath.
func TexDetailFile(inPath, outPath string, opts TexDetailOptions) (TexDetailReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexDetailReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexDetailReport{}, fmt.Errorf("media: output path is empty")
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexDetailReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}
	if _, err := tdtlResolveOptions(opts); err != nil {
		return TexDetailReport{}, err
	}

	img, err := tdtlDecodeFile(inPath)
	if err != nil {
		return TexDetailReport{}, err
	}

	out, report, err := TexDetail(img, opts)
	if err != nil {
		return TexDetailReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexDetailReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, out); err != nil {
		return TexDetailReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tdtlResolveOptions(opts TexDetailOptions) (tdtlResolved, error) {
	mode, err := ParseTexDetailMode(opts.Mode)
	if err != nil {
		return tdtlResolved{}, fmt.Errorf("media: %w", err)
	}
	if math.IsNaN(opts.Radius) || math.IsInf(opts.Radius, 0) || opts.Radius <= 0 {
		return tdtlResolved{}, fmt.Errorf("media: radius must be > 0, got %v", opts.Radius)
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength <= 0 {
		return tdtlResolved{}, fmt.Errorf("media: strength must be > 0, got %v", opts.Strength)
	}
	return tdtlResolved{
		mode:      mode,
		radius:    opts.Radius,
		strength:  opts.Strength,
		grayscale: opts.Grayscale,
		wrap:      opts.Wrap,
	}, nil
}

func tdtlDecodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("media: decode %s: %w", path, err)
	}
	return img, nil
}

func tdtlGaussianKernel(radius float64) []float64 {
	half := int(math.Ceil(3.0 * radius))
	if half < 1 {
		half = 1
	}
	size := 2*half + 1
	k := make([]float64, size)
	invTwoSigmaSq := 1.0 / (2.0 * radius * radius)
	var sum float64
	for i := -half; i <= half; i++ {
		w := math.Exp(-float64(i*i) * invTwoSigmaSq)
		k[i+half] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range k {
		k[i] *= invSum
	}
	return k
}

func tdtlGaussianBlur(src [][3]float64, w, h int, kernel []float64, wrap bool) [][3]float64 {
	half := len(kernel) / 2
	tmp := make([][3]float64, w*h)

	// Horizontal pass.
	for y := range h {
		row := y * w
		for x := range w {
			var r, g, b float64
			for i, weight := range kernel {
				sx := x + i - half
				if wrap {
					sx = tdtlWrapIndex(sx, w)
				} else {
					sx = tdtlClampInt(sx, 0, w-1)
				}
				p := src[row+sx]
				r += p[0] * weight
				g += p[1] * weight
				b += p[2] * weight
			}
			tmp[row+x] = [3]float64{r, g, b}
		}
	}

	// Vertical pass.
	dst := make([][3]float64, w*h)
	for y := range h {
		row := y * w
		for x := range w {
			var r, g, b float64
			for i, weight := range kernel {
				sy := y + i - half
				if wrap {
					sy = tdtlWrapIndex(sy, h)
				} else {
					sy = tdtlClampInt(sy, 0, h-1)
				}
				p := tmp[sy*w+x]
				r += p[0] * weight
				g += p[1] * weight
				b += p[2] * weight
			}
			dst[row+x] = [3]float64{r, g, b}
		}
	}
	return dst
}

func tdtlDecodeNormal(r, g, b uint8) [3]float64 {
	const inv255 = 1.0 / 255.0
	v := [3]float64{
		float64(r)*inv255*2.0 - 1.0,
		float64(g)*inv255*2.0 - 1.0,
		float64(b)*inv255*2.0 - 1.0,
	}
	return tdtlNormalizeVec3(v)
}

func tdtlNormalizeVec3(v [3]float64) [3]float64 {
	if v[2] < 1e-4 {
		v[2] = 1e-4
	}
	l2 := v[0]*v[0] + v[1]*v[1] + v[2]*v[2]
	if l2 < 1e-12 {
		return [3]float64{0, 0, 1}
	}
	inv := 1.0 / math.Sqrt(l2)
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func tdtlLuma(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func tdtlWrapIndex(i, size int) int {
	m := i % size
	if m < 0 {
		m += size
	}
	return m
}

func tdtlClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tdtlToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func tdtlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tdtlSnapZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}
