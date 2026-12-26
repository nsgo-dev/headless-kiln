package mediatexpixelscale

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported pixel-art integer upscaling algorithms for TexPixelScale.
const (
	TexPixelScaleAlgoNearest = "nearest"
	TexPixelScaleAlgoScale2x = "scale2x"
	TexPixelScaleAlgoScale3x = "scale3x"
	TexPixelScaleAlgoEagle2x = "eagle2x"
)

// TexPixelScaleOptions configures TexPixelScale and TexPixelScaleFile.
type TexPixelScaleOptions struct {
	Algo  string
	Scale int
	Wrap  bool
}

// DefaultTexPixelScaleOptions returns pixel-art upscaling options with all defaults explicitly set.
func DefaultTexPixelScaleOptions() TexPixelScaleOptions {
	return TexPixelScaleOptions{
		Algo:  TexPixelScaleAlgoScale2x,
		Scale: 0,
		Wrap:  false,
	}
}

// TexPixelScaleReport summarizes a completed pixel-art integer upscaling pass.
type TexPixelScaleReport struct {
	Input              string `json:"input,omitempty"`
	Output             string `json:"output,omitempty"`
	SrcWidth           int    `json:"srcWidth"`
	SrcHeight          int    `json:"srcHeight"`
	OutWidth           int    `json:"outWidth"`
	OutHeight          int    `json:"outHeight"`
	Algo               string `json:"algo"`
	Scale              int    `json:"scale"`
	Passes             int    `json:"passes"`
	Wrap               bool   `json:"wrap"`
	UniqueColorsBefore int    `json:"uniqueColorsBefore"`
	UniqueColorsAfter  int    `json:"uniqueColorsAfter"`
}

type tpxsRGBA [4]uint8

type tpxsResolved struct {
	algo   string
	scale  int
	passes int
	wrap   bool
}

// ParseTexPixelScaleAlgo validates and normalizes an -algo value.
func ParseTexPixelScaleAlgo(raw string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(raw))
	if a == "" {
		return TexPixelScaleAlgoScale2x, nil
	}
	switch a {
	case TexPixelScaleAlgoNearest, TexPixelScaleAlgoScale2x, TexPixelScaleAlgoScale3x, TexPixelScaleAlgoEagle2x:
		return a, nil
	default:
		return "", fmt.Errorf("media: algo must be %q, %q, %q, or %q, got %q",
			TexPixelScaleAlgoNearest, TexPixelScaleAlgoScale2x, TexPixelScaleAlgoScale3x, TexPixelScaleAlgoEagle2x, raw)
	}
}

// ValidateTexPixelScaleOptions validates opts and returns the normalized algorithm and scale factor.
func ValidateTexPixelScaleOptions(opts TexPixelScaleOptions) (algo string, scale int, err error) {
	cfg, err := tpxsResolveOptions(opts)
	if err != nil {
		return "", 0, err
	}
	return cfg.algo, cfg.scale, nil
}

func tpxsResolveOptions(opts TexPixelScaleOptions) (tpxsResolved, error) {
	algo, err := ParseTexPixelScaleAlgo(opts.Algo)
	if err != nil {
		return tpxsResolved{}, err
	}

	scale := opts.Scale
	var passes int

	switch algo {
	case TexPixelScaleAlgoNearest:
		if scale == 0 {
			scale = 2
		}
		if scale < 1 || scale > 16 {
			return tpxsResolved{}, fmt.Errorf("media: scale for %s must be in [1, 16], got %d", algo, scale)
		}
		passes = 1
	case TexPixelScaleAlgoScale2x, TexPixelScaleAlgoEagle2x:
		if scale == 0 {
			scale = 2
		}
		switch scale {
		case 2:
			passes = 1
		case 4:
			passes = 2
		case 8:
			passes = 3
		default:
			return tpxsResolved{}, fmt.Errorf("media: scale for %s must be 2, 4, or 8, got %d", algo, scale)
		}
	case TexPixelScaleAlgoScale3x:
		if scale == 0 {
			scale = 3
		}
		switch scale {
		case 3:
			passes = 1
		case 9:
			passes = 2
		default:
			return tpxsResolved{}, fmt.Errorf("media: scale for %s must be 3 or 9, got %d", algo, scale)
		}
	}

	return tpxsResolved{
		algo:   algo,
		scale:  scale,
		passes: passes,
		wrap:   opts.Wrap,
	}, nil
}

// TexPixelScale upscales img by an integer factor using a palette-preserving
// pixel-art scaler (nearest, scale2x/EPX, scale3x, or eagle2x).
func TexPixelScale(img image.Image, opts TexPixelScaleOptions) (*image.NRGBA, TexPixelScaleReport, error) {
	if img == nil {
		return nil, TexPixelScaleReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tpxsResolveOptions(opts)
	if err != nil {
		return nil, TexPixelScaleReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexPixelScaleReport{}, fmt.Errorf("media: input image is empty")
	}

	colorsBefore := tpxsCountUniqueColors(in)

	var out *image.NRGBA
	switch cfg.algo {
	case TexPixelScaleAlgoNearest:
		out = tpxsNearest(in, cfg.scale)
	case TexPixelScaleAlgoScale2x:
		cur := in
		for range cfg.passes {
			cur = tpxsScale2xPass(cur, cfg.wrap)
		}
		out = cur
	case TexPixelScaleAlgoScale3x:
		cur := in
		for range cfg.passes {
			cur = tpxsScale3xPass(cur, cfg.wrap)
		}
		out = cur
	case TexPixelScaleAlgoEagle2x:
		cur := in
		for range cfg.passes {
			cur = tpxsEagle2xPass(cur, cfg.wrap)
		}
		out = cur
	}

	colorsAfter := tpxsCountUniqueColors(out)

	report := TexPixelScaleReport{
		SrcWidth:           srcW,
		SrcHeight:          srcH,
		OutWidth:           out.Bounds().Dx(),
		OutHeight:          out.Bounds().Dy(),
		Algo:               cfg.algo,
		Scale:              cfg.scale,
		Passes:             cfg.passes,
		Wrap:               cfg.wrap,
		UniqueColorsBefore: colorsBefore,
		UniqueColorsAfter:  colorsAfter,
	}
	return out, report, nil
}

// TexPixelScaleFile reads an image from inPath, applies TexPixelScale, and writes
// the resulting 8-bit NRGBA PNG to outPath.
func TexPixelScaleFile(inPath, outPath string, opts TexPixelScaleOptions) (TexPixelScaleReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexPixelScaleReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexPixelScaleReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tpxsResolveOptions(opts); err != nil {
		return TexPixelScaleReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexPixelScaleReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexPixelScaleReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexPixelScaleReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexPixelScale(src, opts)
	if err != nil {
		return TexPixelScaleReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexPixelScaleReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexPixelScaleReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tpxsCountUniqueColors(img *image.NRGBA) int {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	seen := make(map[tpxsRGBA]struct{}, 64)
	for y := range h {
		row := y * img.Stride
		for x := range w {
			o := row + x*4
			c := tpxsRGBA{img.Pix[o+0], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
			seen[c] = struct{}{}
		}
	}
	return len(seen)
}

func tpxsSample(src *image.NRGBA, x, y, w, h int, wrap bool) tpxsRGBA {
	if wrap {
		x %= w
		if x < 0 {
			x += w
		}
		y %= h
		if y < 0 {
			y += h
		}
	} else {
		if x < 0 {
			x = 0
		} else if x >= w {
			x = w - 1
		}
		if y < 0 {
			y = 0
		} else if y >= h {
			y = h - 1
		}
	}
	o := y*src.Stride + x*4
	return tpxsRGBA{src.Pix[o+0], src.Pix[o+1], src.Pix[o+2], src.Pix[o+3]}
}

func tpxsSet(dst *image.NRGBA, x, y int, c tpxsRGBA) {
	o := y*dst.Stride + x*4
	dst.Pix[o+0] = c[0]
	dst.Pix[o+1] = c[1]
	dst.Pix[o+2] = c[2]
	dst.Pix[o+3] = c[3]
}

func tpxsNearest(src *image.NRGBA, scale int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*scale, h*scale))
	for y := range h {
		sRow := y * src.Stride
		dyBase := y * scale
		for x := range w {
			sOff := sRow + x*4
			c := tpxsRGBA{src.Pix[sOff+0], src.Pix[sOff+1], src.Pix[sOff+2], src.Pix[sOff+3]}
			dxBase := x * scale
			for oy := range scale {
				dRow := (dyBase + oy) * out.Stride
				for ox := range scale {
					dOff := dRow + (dxBase+ox)*4
					out.Pix[dOff+0] = c[0]
					out.Pix[dOff+1] = c[1]
					out.Pix[dOff+2] = c[2]
					out.Pix[dOff+3] = c[3]
				}
			}
		}
	}
	return out
}

// tpxsScale2xPass performs one AdvMAME2x / EPX 2x pass.
func tpxsScale2xPass(src *image.NRGBA, wrap bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*2, h*2))
	for y := range h {
		dy := y * 2
		for x := range w {
			dx := x * 2
			e := tpxsSample(src, x, y, w, h, wrap)
			b := tpxsSample(src, x, y-1, w, h, wrap)
			d := tpxsSample(src, x-1, y, w, h, wrap)
			f := tpxsSample(src, x+1, y, w, h, wrap)
			hb := tpxsSample(src, x, y+1, w, h, wrap)

			e0, e1, e2, e3 := e, e, e, e
			if b != hb && d != f {
				if d == b {
					e0 = d
				}
				if b == f {
					e1 = f
				}
				if d == hb {
					e2 = d
				}
				if hb == f {
					e3 = f
				}
			}

			tpxsSet(out, dx, dy, e0)
			tpxsSet(out, dx+1, dy, e1)
			tpxsSet(out, dx, dy+1, e2)
			tpxsSet(out, dx+1, dy+1, e3)
		}
	}
	return out
}

// tpxsScale3xPass performs one AdvMAME3x 3x pass.
func tpxsScale3xPass(src *image.NRGBA, wrap bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*3, h*3))
	for y := range h {
		dy := y * 3
		for x := range w {
			dx := x * 3
			a := tpxsSample(src, x-1, y-1, w, h, wrap)
			b := tpxsSample(src, x, y-1, w, h, wrap)
			c := tpxsSample(src, x+1, y-1, w, h, wrap)
			d := tpxsSample(src, x-1, y, w, h, wrap)
			e := tpxsSample(src, x, y, w, h, wrap)
			f := tpxsSample(src, x+1, y, w, h, wrap)
			g := tpxsSample(src, x-1, y+1, w, h, wrap)
			hb := tpxsSample(src, x, y+1, w, h, wrap)
			i := tpxsSample(src, x+1, y+1, w, h, wrap)

			e0, e1, e2 := e, e, e
			e3, e4, e5 := e, e, e
			e6, e7, e8 := e, e, e

			if b != hb && d != f {
				if d == b {
					e0 = d
				}
				if (d == b && e != c) || (b == f && e != a) {
					e1 = b
				}
				if b == f {
					e2 = f
				}
				if (d == b && e != g) || (d == hb && e != a) {
					e3 = d
				}
				if (b == f && e != i) || (hb == f && e != c) {
					e5 = f
				}
				if d == hb {
					e6 = d
				}
				if (d == hb && e != i) || (hb == f && e != g) {
					e7 = hb
				}
				if hb == f {
					e8 = f
				}
			}

			tpxsSet(out, dx, dy, e0)
			tpxsSet(out, dx+1, dy, e1)
			tpxsSet(out, dx+2, dy, e2)
			tpxsSet(out, dx, dy+1, e3)
			tpxsSet(out, dx+1, dy+1, e4)
			tpxsSet(out, dx+2, dy+1, e5)
			tpxsSet(out, dx, dy+2, e6)
			tpxsSet(out, dx+1, dy+2, e7)
			tpxsSet(out, dx+2, dy+2, e8)
		}
	}
	return out
}

// tpxsEagle2xPass performs one Eagle 2x pass.
func tpxsEagle2xPass(src *image.NRGBA, wrap bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*2, h*2))
	for y := range h {
		dy := y * 2
		for x := range w {
			dx := x * 2
			a := tpxsSample(src, x-1, y-1, w, h, wrap)
			b := tpxsSample(src, x, y-1, w, h, wrap)
			c := tpxsSample(src, x+1, y-1, w, h, wrap)
			d := tpxsSample(src, x-1, y, w, h, wrap)
			e := tpxsSample(src, x, y, w, h, wrap)
			f := tpxsSample(src, x+1, y, w, h, wrap)
			g := tpxsSample(src, x-1, y+1, w, h, wrap)
			hb := tpxsSample(src, x, y+1, w, h, wrap)
			i := tpxsSample(src, x+1, y+1, w, h, wrap)

			e0, e1, e2, e3 := e, e, e, e
			if a == b && a == d {
				e0 = a
			}
			if c == b && c == f {
				e1 = c
			}
			if g == d && g == hb {
				e2 = g
			}
			if i == f && i == hb {
				e3 = i
			}

			tpxsSet(out, dx, dy, e0)
			tpxsSet(out, dx+1, dy, e1)
			tpxsSet(out, dx, dy+1, e2)
			tpxsSet(out, dx+1, dy+1, e3)
		}
	}
	return out
}
