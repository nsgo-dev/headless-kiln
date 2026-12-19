package mediatexpack

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Supported trim-by modes and canvas alignment modes for CropTex and CropTexFile.
const (
	TexCropTrimByAlpha  = "alpha"
	TexCropTrimByCorner = "corner"

	TexCropAlignCenter       = "center"
	TexCropAlignTopLeft      = "top-left"
	TexCropAlignBottomCenter = "bottom-center"
)

const (
	tcrpDefaultThreshold = 0.01
	tcrpDefaultBG        = "transparent"
)

// TexCropOptions configures CropTex and CropTexFile.
// A zero-value TexCropOptions{} enables auto-trim by alpha (threshold 0.01)
// unless an explicit crop rectangle (Width/Height/X/Y/HasRect) is specified.
// Use DefaultTexCropOptions when overriding Auto to false without a crop rect.
type TexCropOptions struct {
	Auto         bool
	AutoSet      bool
	TrimBy       string
	Threshold    float64
	ThresholdSet bool
	X            int
	Y            int
	Width        int
	Height       int
	HasRect      bool
	Pad          int
	POT          bool
	Square       bool
	Align        string
	BG           string
}

// DefaultTexCropOptions returns sprite crop and canvas padding options with
// defaults explicitly populated.
func DefaultTexCropOptions() TexCropOptions {
	return TexCropOptions{
		Auto:         true,
		AutoSet:      true,
		TrimBy:       TexCropTrimByAlpha,
		Threshold:    tcrpDefaultThreshold,
		ThresholdSet: true,
		Align:        TexCropAlignCenter,
		BG:           tcrpDefaultBG,
	}
}

// TexCropReport summarizes a completed sprite auto-trim, crop, and canvas padding pass.
type TexCropReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	InputWidth    int     `json:"inputWidth"`
	InputHeight   int     `json:"inputHeight"`
	CropX         int     `json:"cropX"`
	CropY         int     `json:"cropY"`
	CropWidth     int     `json:"cropWidth"`
	CropHeight    int     `json:"cropHeight"`
	OutputWidth   int     `json:"outputWidth"`
	OutputHeight  int     `json:"outputHeight"`
	OffsetX       int     `json:"offsetX"`
	OffsetY       int     `json:"offsetY"`
	TrimmedPixels int     `json:"trimmedPixels"`
	AreaRatio     float64 `json:"areaRatio"`
	Auto          bool    `json:"auto"`
	TrimBy        string  `json:"trimBy,omitempty"`
	Threshold     float64 `json:"threshold,omitempty"`
	Pad           int     `json:"pad"`
	POT           bool    `json:"pot"`
	Square        bool    `json:"square"`
	Align         string  `json:"align"`
	BG            string  `json:"bg"`
}

type tcrpResolved struct {
	auto      bool
	hasRect   bool
	trimBy    string
	threshold float64
	x         int
	y         int
	width     int
	height    int
	pad       int
	pot       bool
	square    bool
	align     string
	bgColor   color.NRGBA
	bgCanon   string
}

// CropTex auto-trims or explicitly crops src, then optionally pads the result
// with safety margins, square framing, and power-of-two canvas alignment.
func CropTex(src image.Image, opts TexCropOptions) (*image.NRGBA, TexCropReport, error) {
	if src == nil {
		return nil, TexCropReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	inW, inH := in.Bounds().Dx(), in.Bounds().Dy()
	if inW <= 0 || inH <= 0 {
		return nil, TexCropReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcrpResolveOptions(opts)
	if err != nil {
		return nil, TexCropReport{}, err
	}

	var cropX, cropY, cropW, cropH int
	switch {
	case cfg.hasRect:
		if cfg.x+cfg.width > inW || cfg.y+cfg.height > inH {
			return nil, TexCropReport{}, fmt.Errorf(
				"media: crop rect [%d,%d)+%dx%d exceeds input image bounds %dx%d",
				cfg.x, cfg.y, cfg.width, cfg.height, inW, inH,
			)
		}
		cropX, cropY, cropW, cropH = cfg.x, cfg.y, cfg.width, cfg.height
	case cfg.auto:
		var ok bool
		cropX, cropY, cropW, cropH, ok = tcrpAutoBounds(in, inW, inH, cfg.trimBy, cfg.threshold)
		if !ok {
			return nil, TexCropReport{}, fmt.Errorf("media: auto-trim (%s, threshold=%g) found no content pixels", cfg.trimBy, cfg.threshold)
		}
	default:
		cropX, cropY, cropW, cropH = 0, 0, inW, inH
	}

	paddedW := cropW + 2*cfg.pad
	paddedH := cropH + 2*cfg.pad
	outW, outH := paddedW, paddedH
	if cfg.square {
		side := outW
		if outH > side {
			side = outH
		}
		outW, outH = side, side
	}
	if cfg.pot {
		outW = tcrpNextPow2(outW)
		outH = tcrpNextPow2(outH)
	}

	extraX := outW - paddedW
	extraY := outH - paddedH
	var dstX, dstY int
	switch cfg.align {
	case TexCropAlignTopLeft:
		dstX = cfg.pad
		dstY = cfg.pad
	case TexCropAlignBottomCenter:
		dstX = cfg.pad + extraX/2
		dstY = outH - cfg.pad - cropH
	default: // center
		dstX = cfg.pad + extraX/2
		dstY = cfg.pad + extraY/2
	}

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	tcrpFillNRGBA(out, cfg.bgColor)

	rowBytes := cropW * 4
	for y := range cropH {
		sOff := (cropY+y)*in.Stride + cropX*4
		dOff := (dstY+y)*out.Stride + dstX*4
		copy(out.Pix[dOff:dOff+rowBytes], in.Pix[sOff:sOff+rowBytes])
	}

	inArea := inW * inH
	cropArea := cropW * cropH
	report := TexCropReport{
		InputWidth:    inW,
		InputHeight:   inH,
		CropX:         cropX,
		CropY:         cropY,
		CropWidth:     cropW,
		CropHeight:    cropH,
		OutputWidth:   outW,
		OutputHeight:  outH,
		OffsetX:       dstX,
		OffsetY:       dstY,
		TrimmedPixels: inArea - cropArea,
		AreaRatio:     tcrpRound6(float64(cropArea) / float64(inArea)),
		Auto:          cfg.auto,
		Pad:           cfg.pad,
		POT:           cfg.pot,
		Square:        cfg.square,
		Align:         cfg.align,
		BG:            cfg.bgCanon,
	}
	if cfg.auto {
		report.TrimBy = cfg.trimBy
		report.Threshold = cfg.threshold
	}
	return out, report, nil
}

// CropTexFile reads an input image from inPath, applies CropTex, and atomically
// writes the 8-bit RGBA PNG result to outPath.
func CropTexFile(inPath, outPath string, opts TexCropOptions) (TexCropReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCropReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexCropReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcrpResolveOptions(opts); err != nil {
		return TexCropReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexCropReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexCropReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexCropReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := CropTex(src, opts)
	if err != nil {
		return TexCropReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexCropReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexCropReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

// ParseTexCropTrimBy validates and normalizes a -trim-by mode.
func ParseTexCropTrimBy(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexCropTrimByAlpha, nil
	}
	switch m {
	case TexCropTrimByAlpha, TexCropTrimByCorner:
		return m, nil
	default:
		return "", fmt.Errorf("media: trim-by must be %q or %q, got %q", TexCropTrimByAlpha, TexCropTrimByCorner, raw)
	}
}

// ParseTexCropAlign validates and normalizes an -align mode.
func ParseTexCropAlign(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexCropAlignCenter, nil
	}
	switch m {
	case TexCropAlignCenter, TexCropAlignTopLeft, TexCropAlignBottomCenter:
		return m, nil
	default:
		return "", fmt.Errorf("media: align must be %q, %q, or %q, got %q",
			TexCropAlignCenter, TexCropAlignTopLeft, TexCropAlignBottomCenter, raw)
	}
}

// ParseTexCropBG parses a background fill specification ("transparent",
// "#RRGGBB", or "#RRGGBBAA") into an NRGBA color and canonical string.
func ParseTexCropBG(raw string) (color.NRGBA, string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == tcrpDefaultBG {
		return color.NRGBA{R: 0, G: 0, B: 0, A: 0}, tcrpDefaultBG, nil
	}
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, "", fmt.Errorf("media: bg must be \"transparent\", #RRGGBB, or #RRGGBBAA, got %q", raw)
	}
	hex := s[1:]
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, "", fmt.Errorf("media: bg must be \"transparent\", #RRGGBB, or #RRGGBBAA, got %q", raw)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return color.NRGBA{}, "", fmt.Errorf("media: invalid bg hex color %q", raw)
	}
	if len(hex) == 6 {
		c := color.NRGBA{
			R: uint8((v >> 16) & 0xff),
			G: uint8((v >> 8) & 0xff),
			B: uint8(v & 0xff),
			A: 255,
		}
		return c, "#" + hex, nil
	}
	c := color.NRGBA{
		R: uint8((v >> 24) & 0xff),
		G: uint8((v >> 16) & 0xff),
		B: uint8((v >> 8) & 0xff),
		A: uint8(v & 0xff),
	}
	return c, "#" + hex, nil
}

func tcrpResolveOptions(opts TexCropOptions) (tcrpResolved, error) {
	hasRect := opts.HasRect || opts.X != 0 || opts.Y != 0 || opts.Width != 0 || opts.Height != 0

	var auto bool
	if hasRect {
		if opts.AutoSet && opts.Auto {
			return tcrpResolved{}, fmt.Errorf("media: cannot combine auto-trim with explicit crop rectangle")
		}
		if opts.X < 0 || opts.Y < 0 {
			return tcrpResolved{}, fmt.Errorf("media: crop origin must be >= 0, got (%d, %d)", opts.X, opts.Y)
		}
		if opts.Width <= 0 || opts.Height <= 0 {
			return tcrpResolved{}, fmt.Errorf("media: explicit crop requires width > 0 and height > 0, got %dx%d", opts.Width, opts.Height)
		}
		auto = false
	} else {
		if opts.AutoSet {
			auto = opts.Auto
		} else {
			auto = true
		}
	}

	trimBy, err := ParseTexCropTrimBy(opts.TrimBy)
	if err != nil {
		return tcrpResolved{}, err
	}

	threshold := opts.Threshold
	if !opts.ThresholdSet && threshold == 0 {
		threshold = tcrpDefaultThreshold
	}
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1.0 {
		return tcrpResolved{}, fmt.Errorf("media: threshold must be in [0, 1], got %v", threshold)
	}

	if opts.Pad < 0 {
		return tcrpResolved{}, fmt.Errorf("media: pad must be >= 0, got %d", opts.Pad)
	}

	align, err := ParseTexCropAlign(opts.Align)
	if err != nil {
		return tcrpResolved{}, err
	}

	bgColor, bgCanon, err := ParseTexCropBG(opts.BG)
	if err != nil {
		return tcrpResolved{}, err
	}

	return tcrpResolved{
		auto:      auto,
		hasRect:   hasRect,
		trimBy:    trimBy,
		threshold: threshold,
		x:         opts.X,
		y:         opts.Y,
		width:     opts.Width,
		height:    opts.Height,
		pad:       opts.Pad,
		pot:       opts.POT,
		square:    opts.Square,
		align:     align,
		bgColor:   bgColor,
		bgCanon:   bgCanon,
	}, nil
}

func tcrpAutoBounds(in *image.NRGBA, w, h int, trimBy string, threshold float64) (x, y, cw, ch int, ok bool) {
	minX, minY := w, h
	maxX, maxY := -1, -1

	if trimBy == TexCropTrimByCorner {
		refR := float64(in.Pix[0]) / 255.0
		refG := float64(in.Pix[1]) / 255.0
		refB := float64(in.Pix[2]) / 255.0
		threshSq := 3.0 * threshold * threshold
		for py := range h {
			row := py * in.Stride
			for px := range w {
				off := row + px*4
				dr := float64(in.Pix[off+0])/255.0 - refR
				dg := float64(in.Pix[off+1])/255.0 - refG
				db := float64(in.Pix[off+2])/255.0 - refB
				if dr*dr+dg*dg+db*db > threshSq {
					if px < minX {
						minX = px
					}
					if px > maxX {
						maxX = px
					}
					if py < minY {
						minY = py
					}
					if py > maxY {
						maxY = py
					}
				}
			}
		}
	} else {
		for py := range h {
			row := py * in.Stride
			for px := range w {
				a := float64(in.Pix[row+px*4+3]) / 255.0
				if a > threshold {
					if px < minX {
						minX = px
					}
					if px > maxX {
						maxX = px
					}
					if py < minY {
						minY = py
					}
					if py > maxY {
						maxY = py
					}
				}
			}
		}
	}

	if maxX < minX || maxY < minY {
		return 0, 0, 0, 0, false
	}
	return minX, minY, maxX - minX + 1, maxY - minY + 1, true
}

func tcrpNextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func tcrpFillNRGBA(img *image.NRGBA, c color.NRGBA) {
	if c.R == 0 && c.G == 0 && c.B == 0 && c.A == 0 {
		return
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	for y := range h {
		row := y * img.Stride
		for x := range w {
			off := row + x*4
			img.Pix[off+0] = c.R
			img.Pix[off+1] = c.G
			img.Pix[off+2] = c.B
			img.Pix[off+3] = c.A
		}
	}
}

func tcrpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
