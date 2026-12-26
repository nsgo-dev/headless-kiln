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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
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

// TexCropOptions configures CropTex and CropTexFile. TrimBy is one of the TexCropTrimBy modes or the #RRGGBB or #RGB color of the background to trim. Even rounds the canvas up to even sizes after Square and before POT.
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
	Even         bool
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

// TexCropReport summarizes a completed sprite auto-trim, crop, and canvas padding pass, with what the input's alpha channel holds.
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
	Even          bool    `json:"even"`
	Align         string  `json:"align"`
	BG            string  `json:"bg"`
	// HasContent is whether the trim rule keeps any pixel; without one the crop and output sizes are 0 and nothing is written.
	HasContent bool `json:"hasContent"`
	// OccupiedPct is the share of the input's pixels the trim rule keeps.
	OccupiedPct float64 `json:"occupiedPct"`
	// PixelSavingsPct is how many fewer pixels the output has than the input, negative when padding makes it larger.
	PixelSavingsPct float64 `json:"pixelSavingsPct"`
	// PivotX and PivotY are where the input's centre lies in the output, as fractions of its size from the top left, so a trimmed sprite can be drawn where the untrimmed one was.
	PivotX            float64 `json:"pivotX"`
	PivotY            float64 `json:"pivotY"`
	OpaquePixels      int     `json:"opaquePixels"`
	SemiTransPixels   int     `json:"semiTransPixels"`
	TransparentPixels int     `json:"transparentPixels"`
	// RecommendedAlphaMode is the glTF alpha mode the input's alpha channel needs: OPAQUE, MASK or BLEND.
	RecommendedAlphaMode string `json:"recommendedAlphaMode"`
}

type tcrpResolved struct {
	auto      bool
	hasRect   bool
	trimBy    string
	trimColor color.NRGBA
	threshold float64
	x         int
	y         int
	width     int
	height    int
	pad       int
	pot       bool
	square    bool
	even      bool
	align     string
	bgColor   color.NRGBA
	bgCanon   string
}

// CropTex auto-trims or explicitly crops src, then optionally pads the result
// with safety margins, square framing, and power-of-two canvas alignment.
func CropTex(src image.Image, opts TexCropOptions) (*image.NRGBA, TexCropReport, error) {
	out, report, err := tcrpCrop(src, opts)
	if err == nil && out == nil {
		return nil, TexCropReport{}, fmt.Errorf("media: auto-trim (%s, threshold=%g) found no content pixels", report.TrimBy, report.Threshold)
	}
	return out, report, err
}

// tcrpCrop is CropTex, except that an image auto-trim finds nothing in gives a nil image and a report without content.
func tcrpCrop(src image.Image, opts TexCropOptions) (*image.NRGBA, TexCropReport, error) {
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

	scan := tcrpScanContent(in, inW, inH, cfg)
	report := TexCropReport{
		InputWidth:           inW,
		InputHeight:          inH,
		Auto:                 cfg.auto,
		Pad:                  cfg.pad,
		POT:                  cfg.pot,
		Square:               cfg.square,
		Even:                 cfg.even,
		Align:                cfg.align,
		BG:                   cfg.bgCanon,
		HasContent:           scan.pixels > 0,
		OccupiedPct:          tcrpRound6(100 * float64(scan.pixels) / float64(inW*inH)),
		OpaquePixels:         scan.opaque,
		SemiTransPixels:      scan.semi,
		TransparentPixels:    scan.transparent,
		RecommendedAlphaMode: tcrpAlphaMode(scan),
	}
	if cfg.auto {
		report.TrimBy = cfg.trimBy
		report.Threshold = cfg.threshold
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
		if scan.pixels == 0 {
			report.TrimmedPixels = inW * inH
			report.PixelSavingsPct = 100
			return nil, report, nil
		}
		b := scan.bounds
		cropX, cropY, cropW, cropH = b.Min.X, b.Min.Y, b.Dx(), b.Dy()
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
	if cfg.even {
		outW += outW % 2
		outH += outH % 2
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
	report.CropX, report.CropY = cropX, cropY
	report.CropWidth, report.CropHeight = cropW, cropH
	report.OutputWidth, report.OutputHeight = outW, outH
	report.OffsetX, report.OffsetY = dstX, dstY
	report.TrimmedPixels = inArea - cropArea
	report.AreaRatio = tcrpRound6(float64(cropArea) / float64(inArea))
	report.PixelSavingsPct = tcrpRound6(100 * (1 - float64(outW*outH)/float64(inArea)))
	report.PivotX = tcrpRound6((0.5*float64(inW) - float64(cropX) + float64(dstX)) / float64(outW))
	report.PivotY = tcrpRound6((0.5*float64(inH) - float64(cropY) + float64(dstY)) / float64(outH))
	return out, report, nil
}

// CropTexFile reads an input image from inPath, applies CropTex, and atomically
// writes the 8-bit RGBA PNG result to outPath. With an empty outPath it only reports, also on an image auto-trim finds nothing in.
func CropTexFile(inPath, outPath string, opts TexCropOptions) (TexCropReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCropReport{}, fmt.Errorf("media: input path is empty")
	}
	if _, err := tcrpResolveOptions(opts); err != nil {
		return TexCropReport{}, err
	}
	outPath = strings.TrimSpace(outPath)
	if ext := strings.ToLower(filepath.Ext(outPath)); outPath != "" && ext != ".png" {
		return TexCropReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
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

	if outPath == "" {
		_, report, err := tcrpCrop(src, opts)
		report.Input = inPath
		return report, err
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

// ParseTexCropTrimBy validates and normalizes a -trim-by mode: alpha, corner, or the #RRGGBB or #RGB color of the background, which it returns as #rrggbb.
func ParseTexCropTrimBy(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexCropTrimByAlpha, nil
	}
	switch m {
	case TexCropTrimByAlpha, TexCropTrimByCorner:
		return m, nil
	}
	if len(m) == 4 && m[0] == '#' {
		m = string([]byte{'#', m[1], m[1], m[2], m[2], m[3], m[3]})
	}
	if len(m) == 7 && m[0] == '#' {
		if _, err := strconv.ParseUint(m[1:], 16, 32); err == nil {
			return m, nil
		}
	}
	return "", fmt.Errorf("media: trim-by must be %q, %q, #RRGGBB or #RGB, got %q", TexCropTrimByAlpha, TexCropTrimByCorner, raw)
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

	var trimColor color.NRGBA
	if strings.HasPrefix(trimBy, "#") {
		if trimColor, _, err = ParseTexCropBG(trimBy); err != nil {
			return tcrpResolved{}, err
		}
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
		trimColor: trimColor,
		threshold: threshold,
		x:         opts.X,
		y:         opts.Y,
		width:     opts.Width,
		height:    opts.Height,
		pad:       opts.Pad,
		pot:       opts.POT,
		square:    opts.Square,
		even:      opts.Even,
		align:     align,
		bgColor:   bgColor,
		bgCanon:   bgCanon,
	}, nil
}

// tcrpContent is what tcrpScanContent finds in an image: the bounds and the number of the pixels the trim rule keeps, and how many pixels of the whole image are opaque, partly transparent and fully transparent.
type tcrpContent struct {
	bounds                    image.Rectangle
	pixels                    int
	opaque, semi, transparent int
}

func tcrpScanContent(in *image.NRGBA, w, h int, cfg tcrpResolved) tcrpContent {
	byAlpha := cfg.trimBy == TexCropTrimByAlpha
	ref := cfg.trimColor
	if cfg.trimBy == TexCropTrimByCorner {
		ref = color.NRGBA{R: in.Pix[0], G: in.Pix[1], B: in.Pix[2]}
	}
	refR, refG, refB := float64(ref.R)/255.0, float64(ref.G)/255.0, float64(ref.B)/255.0
	threshSq := 3.0 * cfg.threshold * cfg.threshold

	var c tcrpContent
	minX, minY, maxX, maxY := w, h, -1, -1
	for py := range h {
		row := py * in.Stride
		for px := range w {
			p := in.Pix[row+px*4 : row+px*4+4]
			switch p[3] {
			case 255:
				c.opaque++
			case 0:
				c.transparent++
			default:
				c.semi++
			}
			if byAlpha {
				if float64(p[3])/255.0 <= cfg.threshold {
					continue
				}
			} else {
				dr := float64(p[0])/255.0 - refR
				dg := float64(p[1])/255.0 - refG
				db := float64(p[2])/255.0 - refB
				if dr*dr+dg*dg+db*db <= threshSq {
					continue
				}
			}
			c.pixels++
			minX, maxX = min(minX, px), max(maxX, px)
			minY, maxY = min(minY, py), max(maxY, py)
		}
	}
	if c.pixels > 0 {
		c.bounds = image.Rect(minX, minY, maxX+1, maxY+1)
	}
	return c
}

func tcrpAlphaMode(c tcrpContent) string {
	switch {
	case c.semi > 0:
		return "BLEND"
	case c.transparent > 0:
		return "MASK"
	default:
		return "OPAQUE"
	}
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
