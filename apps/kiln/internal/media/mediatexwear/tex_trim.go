package mediatexwear

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported trim modes for TexTrim and TexTrimFile.
const (
	TexTrimModeAlpha = "alpha"
	TexTrimModeColor = "color"
)

const (
	ttrmMaxAlphaThreshold = 255
	ttrmMaxTolerance      = 255
	ttrmMaxPadding        = 4096
)

// TexTrimOptions configures TexTrim and TexTrimFile.
type TexTrimOptions struct {
	// Mode selects margin detection: "alpha" (default) or "color".
	Mode string
	// AlphaThreshold is the lowest alpha a pixel needs to be kept in "alpha" mode (1..255), 0 meaning 1; pixels below it are trimmed.
	AlphaThreshold int
	// BgColor is an optional hex color (#RRGGBB, RRGGBB, #RGB, or RGB) for "color" mode.
	// When empty, the top-left pixel (0,0) is sampled as the background color.
	BgColor string
	// Tolerance is the per-channel RGB tolerance (0..255) for "color" mode.
	Tolerance int
	// Padding adds a uniform transparent border (>= 0) around the trimmed bounding box.
	Padding int
	// Square expands the trimmed canvas symmetrically to max(W, H) x max(W, H), centered.
	Square bool
	// Even rounds output width and height up to even numbers.
	Even bool
	// PowerOfTwo rounds output width and height up to the next power of two, centered.
	PowerOfTwo bool
}

// DefaultTexTrimOptions returns sprite trim options with defaults populated.
func DefaultTexTrimOptions() TexTrimOptions {
	return TexTrimOptions{
		Mode:           TexTrimModeAlpha,
		AlphaThreshold: 1,
		Tolerance:      0,
		Padding:        0,
	}
}

// TexTrimReport summarizes a completed sprite/icon trim and canvas pad pass.
type TexTrimReport struct {
	Input              string  `json:"input,omitempty"`
	Output             string  `json:"output,omitempty"`
	Mode               string  `json:"mode"`
	OrigWidth          int     `json:"origWidth"`
	OrigHeight         int     `json:"origHeight"`
	OutWidth           int     `json:"outWidth"`
	OutHeight          int     `json:"outHeight"`
	TrimX              int     `json:"trimX"`
	TrimY              int     `json:"trimY"`
	TrimWidth          int     `json:"trimWidth"`
	TrimHeight         int     `json:"trimHeight"`
	Empty              bool    `json:"empty"`
	PivotX             float64 `json:"pivotX"`
	PivotY             float64 `json:"pivotY"`
	SavedPixelFraction float64 `json:"savedPixelFraction"`
}

type ttrmResolved struct {
	mode           string
	alphaThreshold uint8
	hasBgColor     bool
	bgR, bgG, bgB  uint8
	tolerance      int
	padding        int
	square         bool
	even           bool
	powerOfTwo     bool
}

// TexTrim tightly crops transparent or solid-color margins around img, applies
// optional padding and canvas snapping (square, even, power-of-two), and returns
// the resulting NRGBA image along with trim and pivot-offset metadata.
func TexTrim(img image.Image, opts TexTrimOptions) (*image.NRGBA, TexTrimReport, error) {
	if img == nil {
		return nil, TexTrimReport{}, fmt.Errorf("media: input image is nil")
	}
	res, err := ttrmResolveOptions(opts)
	if err != nil {
		return nil, TexTrimReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	origW, origH := in.Bounds().Dx(), in.Bounds().Dy()
	if origW <= 0 || origH <= 0 {
		return nil, TexTrimReport{}, fmt.Errorf("media: input image is empty (%dx%d)", origW, origH)
	}

	bgR, bgG, bgB := res.bgR, res.bgG, res.bgB
	if res.mode == TexTrimModeColor && !res.hasBgColor {
		bgR = in.Pix[0]
		bgG = in.Pix[1]
		bgB = in.Pix[2]
	}

	minX, minY := origW, origH
	maxX, maxY := -1, -1

	for y := range origH {
		row := y * in.Stride
		for x := range origW {
			off := row + x*4
			if ttrmIsBackground(in.Pix[off], in.Pix[off+1], in.Pix[off+2], in.Pix[off+3], res.mode, res.alphaThreshold, bgR, bgG, bgB, res.tolerance) {
				continue
			}
			if x < minX {
				minX = x
			}
			if x > maxX {
				maxX = x
			}
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}

	origPixels := float64(origW * origH)
	if maxX < minX || maxY < minY {
		outW, outH := ttrmComputeCanvasSize(1, 1, res)
		out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
		report := TexTrimReport{
			Mode:               res.mode,
			OrigWidth:          origW,
			OrigHeight:         origH,
			OutWidth:           outW,
			OutHeight:          outH,
			Empty:              true,
			PivotX:             0.5,
			PivotY:             0.5,
			SavedPixelFraction: 1.0 - float64(outW*outH)/origPixels,
		}
		return out, report, nil
	}

	trimX := minX
	trimY := minY
	trimW := maxX - minX + 1
	trimH := maxY - minY + 1

	outW, outH := ttrmComputeCanvasSize(trimW, trimH, res)
	padLeft := (outW - trimW) / 2
	padTop := (outH - trimH) / 2

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	rowBytes := trimW * 4
	for y := range trimH {
		so := (trimY+y)*in.Stride + trimX*4
		do := (padTop+y)*out.Stride + padLeft*4
		copy(out.Pix[do:do+rowBytes], in.Pix[so:so+rowBytes])
	}

	pivotX := (0.5*float64(origW) - float64(trimX) + float64(padLeft)) / float64(outW)
	pivotY := (0.5*float64(origH) - float64(trimY) + float64(padTop)) / float64(outH)

	report := TexTrimReport{
		Mode:               res.mode,
		OrigWidth:          origW,
		OrigHeight:         origH,
		OutWidth:           outW,
		OutHeight:          outH,
		TrimX:              trimX,
		TrimY:              trimY,
		TrimWidth:          trimW,
		TrimHeight:         trimH,
		Empty:              false,
		PivotX:             pivotX,
		PivotY:             pivotY,
		SavedPixelFraction: 1.0 - float64(outW*outH)/origPixels,
	}
	return out, report, nil
}

// TexTrimFile decodes inPath, trims and pads it via TexTrim, and writes the
// resulting PNG to outPath.
func TexTrimFile(inPath, outPath string, opts TexTrimOptions) (TexTrimReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexTrimReport{}, fmt.Errorf("media: input path is empty")
	}
	trimmedOut := strings.TrimSpace(outPath)
	if trimmedOut == "" {
		return TexTrimReport{}, fmt.Errorf("media: output path is empty")
	}
	if ext := strings.ToLower(filepath.Ext(trimmedOut)); ext != ".png" {
		return TexTrimReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}
	if _, err := ttrmResolveOptions(opts); err != nil {
		return TexTrimReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexTrimReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexTrimReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexTrim(src, opts)
	if err != nil {
		return TexTrimReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(trimmedOut), 0o755); err != nil {
		return TexTrimReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(trimmedOut), err)
	}
	if err := mediaexr.WritePNG(trimmedOut, outImg); err != nil {
		return TexTrimReport{}, err
	}

	report.Input = inPath
	report.Output = trimmedOut
	return report, nil
}

func ttrmResolveOptions(opts TexTrimOptions) (ttrmResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexTrimModeAlpha
	}
	switch mode {
	case TexTrimModeAlpha, TexTrimModeColor:
	default:
		return ttrmResolved{}, fmt.Errorf("media: invalid trim mode %q (want %q or %q)", opts.Mode, TexTrimModeAlpha, TexTrimModeColor)
	}

	if opts.AlphaThreshold < 0 || opts.AlphaThreshold > ttrmMaxAlphaThreshold {
		return ttrmResolved{}, fmt.Errorf("media: alpha-threshold must be in [1, %d], got %d", ttrmMaxAlphaThreshold, opts.AlphaThreshold)
	}
	if opts.Tolerance < 0 || opts.Tolerance > ttrmMaxTolerance {
		return ttrmResolved{}, fmt.Errorf("media: tolerance must be in [0, %d], got %d", ttrmMaxTolerance, opts.Tolerance)
	}
	if opts.Padding < 0 || opts.Padding > ttrmMaxPadding {
		return ttrmResolved{}, fmt.Errorf("media: padding must be in [0, %d], got %d", ttrmMaxPadding, opts.Padding)
	}

	res := ttrmResolved{
		mode:           mode,
		alphaThreshold: uint8(max(opts.AlphaThreshold, 1)),
		tolerance:      opts.Tolerance,
		padding:        opts.Padding,
		square:         opts.Square,
		even:           opts.Even,
		powerOfTwo:     opts.PowerOfTwo,
	}

	if bg := strings.TrimSpace(opts.BgColor); bg != "" {
		c, err := ttrmParseHexColor(bg)
		if err != nil {
			return ttrmResolved{}, err
		}
		res.hasBgColor = true
		res.bgR, res.bgG, res.bgB = c.R, c.G, c.B
	}

	return res, nil
}

func ttrmParseHexColor(s string) (color.NRGBA, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		r, err1 := strconv.ParseUint(raw[0:1], 16, 8)
		g, err2 := strconv.ParseUint(raw[1:2], 16, 8)
		b, err3 := strconv.ParseUint(raw[2:3], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return color.NRGBA{}, fmt.Errorf("media: invalid hex color %q", s)
		}
		return color.NRGBA{R: uint8(r * 17), G: uint8(g * 17), B: uint8(b * 17), A: 255}, nil
	case 6:
		r, err1 := strconv.ParseUint(raw[0:2], 16, 8)
		g, err2 := strconv.ParseUint(raw[2:4], 16, 8)
		b, err3 := strconv.ParseUint(raw[4:6], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return color.NRGBA{}, fmt.Errorf("media: invalid hex color %q", s)
		}
		return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
	default:
		return color.NRGBA{}, fmt.Errorf("media: invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
}

func ttrmIsBackground(r, g, b, a uint8, mode string, alphaThreshold, bgR, bgG, bgB uint8, tolerance int) bool {
	if mode == TexTrimModeAlpha {
		return a < alphaThreshold
	}
	return ttrmAbsDiff(r, bgR) <= tolerance &&
		ttrmAbsDiff(g, bgG) <= tolerance &&
		ttrmAbsDiff(b, bgB) <= tolerance
}

func ttrmAbsDiff(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func ttrmComputeCanvasSize(trimW, trimH int, res ttrmResolved) (int, int) {
	outW := trimW + 2*res.padding
	outH := trimH + 2*res.padding
	if res.square {
		side := max(outW, outH)
		outW, outH = side, side
	}
	if res.even {
		if outW%2 != 0 {
			outW++
		}
		if outH%2 != 0 {
			outH++
		}
	}
	if res.powerOfTwo {
		outW = ttrmNextPow2(outW)
		outH = ttrmNextPow2(outH)
	}
	return outW, outH
}

func ttrmNextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}
