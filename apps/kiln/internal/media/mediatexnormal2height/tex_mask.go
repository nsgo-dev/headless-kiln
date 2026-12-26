package mediatexnormal2height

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

// TexMaskMode names a texture mask generation mode.
type TexMaskMode string

const (
	TexMaskErode  TexMaskMode = "erode"
	TexMaskDilate TexMaskMode = "dilate"
)

const tmskInf = 1e20

// ListTexMaskModes returns all supported texture mask modes in deterministic order.
func ListTexMaskModes() []TexMaskMode {
	return []TexMaskMode{
		TexMaskErode,
		TexMaskDilate,
	}
}

// ParseTexMaskMode parses a texture mask mode name.
func ParseTexMaskMode(s string) (TexMaskMode, error) {
	mode := TexMaskMode(strings.ToLower(strings.TrimSpace(s)))
	switch mode {
	case TexMaskErode, TexMaskDilate:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want erode or dilate)", s)
	}
}

// ParseTexMaskSource parses an input channel source name for mask generation.
func ParseTexMaskSource(s string) (string, error) {
	src := strings.ToLower(strings.TrimSpace(s))
	if src == "" {
		return "luma", nil
	}
	switch src {
	case "luma", "alpha", "r", "g", "b":
		return src, nil
	default:
		return "", fmt.Errorf("unknown source %q (want luma, alpha, r, g or b)", s)
	}
}

// TexMaskOptions configures GenerateTextureMask and GenerateTextureMaskFile.
// Mode is required. Use DefaultTexMaskOptions when overriding Threshold to 0; the
// other zero values mean luma, Threshold=0.5 and Radius=2.
type TexMaskOptions struct {
	Mode         TexMaskMode
	Source       string
	Threshold    float64
	ThresholdSet bool
	Radius       int
	RadiusSet    bool
	Invert       bool
}

// DefaultTexMaskOptions returns texture mask options with all defaults explicitly set and no Mode.
func DefaultTexMaskOptions() TexMaskOptions {
	return TexMaskOptions{
		Source:       "luma",
		Threshold:    0.5,
		ThresholdSet: true,
		Radius:       2,
		RadiusSet:    true,
		Invert:       false,
	}
}

// TexMaskReport summarizes a completed texture mask generation pass.
type TexMaskReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Mode          string  `json:"mode"`
	Source        string  `json:"source"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	ForegroundPct float64 `json:"foregroundPct"`
	MeanValue     float64 `json:"meanValue"`
}

type tmskResolved struct {
	mode      TexMaskMode
	source    string
	threshold float64
	radius    int
	invert    bool
}

// GenerateTextureMask generates a deterministic grayscale NRGBA mask, the pixels at or
// over the threshold shrunk or grown by a disk, from src and returns the mask image together with coverage statistics.
func GenerateTextureMask(src image.Image, opts TexMaskOptions) (*image.NRGBA, TexMaskReport, error) {
	if src == nil {
		return nil, TexMaskReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexMaskReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tmskResolveOptions(opts)
	if err != nil {
		return nil, TexMaskReport{}, err
	}

	ch := tmskExtractChannel(in, w, h, cfg.source)

	mask := tmskMorph(ch, w, h, cfg.threshold, cfg.radius, cfg.mode == TexMaskErode)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumVal float64
	var fgCount int
	for y := range h {
		do := y * out.Stride
		rowOff := y * w
		for x := range w {
			v := mask[rowOff+x]
			if cfg.invert {
				v = 1.0 - v
			}
			u := mediatexpack.QuantizeU8(v)
			qo := do + x*4
			out.Pix[qo+0] = u
			out.Pix[qo+1] = u
			out.Pix[qo+2] = u
			out.Pix[qo+3] = 255
			sumVal += float64(u) / 255.0
			if u >= 128 {
				fgCount++
			}
		}
	}

	n := float64(w * h)
	report := TexMaskReport{
		Mode:          string(cfg.mode),
		Source:        cfg.source,
		Width:         w,
		Height:        h,
		ForegroundPct: 100.0 * float64(fgCount) / n,
		MeanValue:     sumVal / n,
	}
	return out, report, nil
}

// GenerateTextureMaskFile reads a PNG or JPEG image from inPath, applies
// GenerateTextureMask, and atomically writes the resulting mask image to outPath.
func GenerateTextureMaskFile(inPath, outPath string, opts TexMaskOptions) (TexMaskReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexMaskReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexMaskReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tmskResolveOptions(opts); err != nil {
		return TexMaskReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexMaskReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexMaskReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexMaskReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := GenerateTextureMask(src, opts)
	if err != nil {
		return TexMaskReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexMaskReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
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
		return TexMaskReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tmskResolveOptions(opts TexMaskOptions) (tmskResolved, error) {
	mode, err := ParseTexMaskMode(string(opts.Mode))
	if err != nil {
		return tmskResolved{}, fmt.Errorf("media: %w", err)
	}

	source, err := ParseTexMaskSource(opts.Source)
	if err != nil {
		return tmskResolved{}, fmt.Errorf("media: %w", err)
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = 0.5
	}
	if err := tmskCheckRange("threshold", threshold, 0.0, 1.0); err != nil {
		return tmskResolved{}, err
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 2
	}
	if radius < 1 || radius > 32 {
		return tmskResolved{}, fmt.Errorf("media: radius must be between 1 and 32, got %d", radius)
	}

	return tmskResolved{
		mode:      mode,
		source:    source,
		threshold: threshold,
		radius:    radius,
		invert:    opts.Invert,
	}, nil
}

func tmskCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tmskExtractChannel(in *image.NRGBA, w, h int, source string) []float64 {
	ch := make([]float64, w*h)
	for y := range h {
		so := y * in.Stride
		rowOff := y * w
		for x := range w {
			po := so + x*4
			switch source {
			case "alpha":
				ch[rowOff+x] = float64(in.Pix[po+3]) / 255.0
			case "r":
				ch[rowOff+x] = float64(in.Pix[po+0]) / 255.0
			case "g":
				ch[rowOff+x] = float64(in.Pix[po+1]) / 255.0
			case "b":
				ch[rowOff+x] = float64(in.Pix[po+2]) / 255.0
			default:
				r := float64(in.Pix[po+0]) / 255.0
				g := float64(in.Pix[po+1]) / 255.0
				b := float64(in.Pix[po+2]) / 255.0
				ch[rowOff+x] = 0.2126*r + 0.7152*g + 0.0722*b
			}
		}
	}
	return ch
}

// tmskEDT1D computes the exact 1D squared Euclidean distance transform in O(n)
// using the Felzenszwalb-Huttenlocher parabolic lower envelope algorithm.
func tmskEDT1D(f, d []float64, v []int, z []float64) {
	n := len(f)
	k := -1
	for q := range n {
		fq := f[q]
		if fq >= tmskInf {
			continue
		}
		if k < 0 {
			k = 0
			v[0] = q
			z[0] = math.Inf(-1)
			z[1] = math.Inf(1)
			continue
		}
		qf := float64(q)
		var s float64
		for {
			vk := v[k]
			vkf := float64(vk)
			s = ((fq + qf*qf) - (f[vk] + vkf*vkf)) / (2.0 * (qf - vkf))
			if s <= z[k] {
				k--
				if k < 0 {
					break
				}
			} else {
				break
			}
		}
		k++
		v[k] = q
		if k == 0 {
			z[0] = math.Inf(-1)
		} else {
			z[k] = s
		}
		z[k+1] = math.Inf(1)
	}
	if k < 0 {
		for q := range n {
			d[q] = tmskInf
		}
		return
	}
	k = 0
	for q := range n {
		qf := float64(q)
		for z[k+1] < qf {
			k++
		}
		dq := qf - float64(v[k])
		d[q] = dq*dq + f[v[k]]
	}
}

// tmskEDT2D computes the exact 2D squared Euclidean distance transform via two
// separable 1D Felzenszwalb-Huttenlocher passes (rows then columns).
func tmskEDT2D(grid []float64, w, h int) []float64 {
	maxDim := w
	if h > maxDim {
		maxDim = h
	}
	v := make([]int, maxDim)
	z := make([]float64, maxDim+1)
	fBuf := make([]float64, maxDim)
	dBuf := make([]float64, maxDim)

	tmp := make([]float64, w*h)
	for y := range h {
		off := y * w
		tmskEDT1D(grid[off:off+w], tmp[off:off+w], v, z)
	}

	out := make([]float64, w*h)
	for x := range w {
		for y := range h {
			fBuf[y] = tmp[y*w+x]
		}
		tmskEDT1D(fBuf[:h], dBuf[:h], v, z)
		for y := range h {
			out[y*w+x] = dBuf[y]
		}
	}
	return out
}

func tmskMorph(ch []float64, w, h int, threshold float64, radius int, erode bool) []float64 {
	n := w * h
	grid := make([]float64, n)
	if erode {
		for i, v := range ch {
			if v >= threshold {
				grid[i] = tmskInf
			} else {
				grid[i] = 0
			}
		}
	} else {
		for i, v := range ch {
			if v >= threshold {
				grid[i] = 0
			} else {
				grid[i] = tmskInf
			}
		}
	}

	dist2 := tmskEDT2D(grid, w, h)
	r2 := float64(radius * radius)
	out := make([]float64, n)
	if erode {
		for i, d2 := range dist2 {
			if d2 > r2 {
				out[i] = 1.0
			}
		}
	} else {
		for i, d2 := range dist2 {
			if d2 <= r2 {
				out[i] = 1.0
			}
		}
	}
	return out
}
