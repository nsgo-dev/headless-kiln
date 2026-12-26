package mediatexpack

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
)

// Supported fill modes and stretch filters for Tex9Slice and Tex9SliceFile.
const (
	Tex9SliceFillStretch = "stretch"
	Tex9SliceFillTile    = "tile"

	Tex9SliceFilterBilinear = "bilinear"
	Tex9SliceFilterNearest  = "nearest"
)

const (
	t9slDefaultCornerScale = 1
	t9slMaxCornerScale     = 8
)

// Tex9SliceOptions configures 9-slice UI panel resizing and tiling.
type Tex9SliceOptions struct {
	Width          int
	Height         int
	Border         int
	Left           int
	LeftSet        bool
	Right          int
	RightSet       bool
	Top            int
	TopSet         bool
	Bottom         int
	BottomSet      bool
	FillMode       string
	Filter         string
	CornerScale    int
	CornerScaleSet bool
}

// DefaultTex9SliceOptions returns 9-slice options with standard defaults.
func DefaultTex9SliceOptions() Tex9SliceOptions {
	return Tex9SliceOptions{
		FillMode:    Tex9SliceFillStretch,
		Filter:      Tex9SliceFilterBilinear,
		CornerScale: t9slDefaultCornerScale,
	}
}

// Tex9SliceReport summarizes a completed 9-slice panel resize or tile pass.
type Tex9SliceReport struct {
	Input       string `json:"input,omitempty"`
	Output      string `json:"output,omitempty"`
	SrcWidth    int    `json:"srcWidth"`
	SrcHeight   int    `json:"srcHeight"`
	OutWidth    int    `json:"outWidth"`
	OutHeight   int    `json:"outHeight"`
	Left        int    `json:"left"`
	Right       int    `json:"right"`
	Top         int    `json:"top"`
	Bottom      int    `json:"bottom"`
	FillMode    string `json:"fillMode"`
	Filter      string `json:"filter"`
	CornerScale int    `json:"cornerScale"`
}

type t9slResolved struct {
	width       int
	height      int
	left        int
	right       int
	top         int
	bottom      int
	fillMode    string
	filter      string
	cornerScale int
}

// ParseTex9SliceFillMode validates and normalizes a fill mode name.
func ParseTex9SliceFillMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return Tex9SliceFillStretch, nil
	}
	switch m {
	case Tex9SliceFillStretch, Tex9SliceFillTile:
		return m, nil
	default:
		return "", fmt.Errorf("media: fill-mode must be %q or %q, got %q", Tex9SliceFillStretch, Tex9SliceFillTile, raw)
	}
}

// ParseTex9SliceFilter validates and normalizes a stretch filter name.
func ParseTex9SliceFilter(raw string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(raw))
	if f == "" {
		return Tex9SliceFilterBilinear, nil
	}
	switch f {
	case Tex9SliceFilterBilinear, Tex9SliceFilterNearest:
		return f, nil
	default:
		return "", fmt.Errorf("media: filter must be %q or %q, got %q", Tex9SliceFilterBilinear, Tex9SliceFilterNearest, raw)
	}
}

func t9slResolveOptions(opts Tex9SliceOptions) (t9slResolved, error) {
	if opts.Width <= 0 {
		return t9slResolved{}, fmt.Errorf("media: width must be > 0, got %d", opts.Width)
	}
	if opts.Height <= 0 {
		return t9slResolved{}, fmt.Errorf("media: height must be > 0, got %d", opts.Height)
	}
	if opts.Border < 0 {
		return t9slResolved{}, fmt.Errorf("media: border must be >= 0, got %d", opts.Border)
	}
	if opts.Left < 0 || opts.Right < 0 || opts.Top < 0 || opts.Bottom < 0 {
		return t9slResolved{}, fmt.Errorf("media: slice borders must be >= 0 (got left=%d right=%d top=%d bottom=%d)",
			opts.Left, opts.Right, opts.Top, opts.Bottom)
	}

	left := opts.Left
	if !opts.LeftSet && left == 0 && opts.Border > 0 {
		left = opts.Border
	}
	right := opts.Right
	if !opts.RightSet && right == 0 && opts.Border > 0 {
		right = opts.Border
	}
	top := opts.Top
	if !opts.TopSet && top == 0 && opts.Border > 0 {
		top = opts.Border
	}
	bottom := opts.Bottom
	if !opts.BottomSet && bottom == 0 && opts.Border > 0 {
		bottom = opts.Border
	}

	fillMode, err := ParseTex9SliceFillMode(opts.FillMode)
	if err != nil {
		return t9slResolved{}, err
	}
	filter, err := ParseTex9SliceFilter(opts.Filter)
	if err != nil {
		return t9slResolved{}, err
	}

	cornerScale := opts.CornerScale
	if !opts.CornerScaleSet && cornerScale == 0 {
		cornerScale = t9slDefaultCornerScale
	}
	if cornerScale < 1 || cornerScale > t9slMaxCornerScale {
		return t9slResolved{}, fmt.Errorf("media: corner-scale must be between 1 and %d, got %d", t9slMaxCornerScale, cornerScale)
	}

	return t9slResolved{
		width:       opts.Width,
		height:      opts.Height,
		left:        left,
		right:       right,
		top:         top,
		bottom:      bottom,
		fillMode:    fillMode,
		filter:      filter,
		cornerScale: cornerScale,
	}, nil
}

// Tex9Slice renders a 9-slice UI panel, dialog box, or button texture to
// opts.Width x opts.Height while keeping all 4 corners pixel-crisp (optionally
// integer-magnified by CornerScale) and stretching or tiling the 4 edges and
// center fill.
func Tex9Slice(img image.Image, opts Tex9SliceOptions) (*image.NRGBA, Tex9SliceReport, error) {
	if img == nil {
		return nil, Tex9SliceReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := t9slResolveOptions(opts)
	if err != nil {
		return nil, Tex9SliceReport{}, err
	}

	in := InternalToNRGBA(img)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, Tex9SliceReport{}, fmt.Errorf("media: input image is empty")
	}

	if cfg.left+cfg.right >= srcW {
		return nil, Tex9SliceReport{}, fmt.Errorf("media: left (%d) + right (%d) must be < source width (%d)", cfg.left, cfg.right, srcW)
	}
	if cfg.top+cfg.bottom >= srcH {
		return nil, Tex9SliceReport{}, fmt.Errorf("media: top (%d) + bottom (%d) must be < source height (%d)", cfg.top, cfg.bottom, srcH)
	}

	s := cfg.cornerScale
	outL := cfg.left * s
	outR := cfg.right * s
	outT := cfg.top * s
	outB := cfg.bottom * s

	if outL+outR > cfg.width {
		return nil, Tex9SliceReport{}, fmt.Errorf("media: scaled left (%d) + right (%d) exceeds target width (%d)", outL, outR, cfg.width)
	}
	if outT+outB > cfg.height {
		return nil, Tex9SliceReport{}, fmt.Errorf("media: scaled top (%d) + bottom (%d) exceeds target height (%d)", outT, outB, cfg.height)
	}

	out := image.NewNRGBA(image.Rect(0, 0, cfg.width, cfg.height))

	srcMidX := cfg.left
	srcMidY := cfg.top
	srcMidW := srcW - cfg.left - cfg.right
	srcMidH := srcH - cfg.top - cfg.bottom
	srcRightX := srcW - cfg.right
	srcBottomY := srcH - cfg.bottom

	outRightX := cfg.width - outR
	outBottomY := cfg.height - outB
	outMidW := cfg.width - outL - outR
	outMidH := cfg.height - outT - outB

	// 1. Four corners: crisp 1:1 copy or integer corner-scale magnification.
	t9slBlitCorner(out, in, 0, 0, 0, 0, cfg.left, cfg.top, s)
	t9slBlitCorner(out, in, outRightX, 0, srcRightX, 0, cfg.right, cfg.top, s)
	t9slBlitCorner(out, in, 0, outBottomY, 0, srcBottomY, cfg.left, cfg.bottom, s)
	t9slBlitCorner(out, in, outRightX, outBottomY, srcRightX, srcBottomY, cfg.right, cfg.bottom, s)

	// 2. Top and bottom edges: crisp vertical thickness, stretched/tiled horizontally.
	if outMidW > 0 {
		if cfg.top > 0 {
			t9slFillHorizEdge(out, in, outL, 0, outMidW, outT, srcMidX, 0, srcMidW, s, cfg.fillMode, cfg.filter)
		}
		if cfg.bottom > 0 {
			t9slFillHorizEdge(out, in, outL, outBottomY, outMidW, outB, srcMidX, srcBottomY, srcMidW, s, cfg.fillMode, cfg.filter)
		}
	}

	// 3. Left and right edges: crisp horizontal thickness, stretched/tiled vertically.
	if outMidH > 0 {
		if cfg.left > 0 {
			t9slFillVertEdge(out, in, 0, outT, outL, outMidH, 0, srcMidY, srcMidH, s, cfg.fillMode, cfg.filter)
		}
		if cfg.right > 0 {
			t9slFillVertEdge(out, in, outRightX, outT, outR, outMidH, srcRightX, srcMidY, srcMidH, s, cfg.fillMode, cfg.filter)
		}
	}

	// 4. Center region: stretched or tiled in both axes.
	if outMidW > 0 && outMidH > 0 {
		t9slFillCenter(out, in, outL, outT, outMidW, outMidH, srcMidX, srcMidY, srcMidW, srcMidH, s, cfg.fillMode, cfg.filter)
	}

	report := Tex9SliceReport{
		SrcWidth:    srcW,
		SrcHeight:   srcH,
		OutWidth:    cfg.width,
		OutHeight:   cfg.height,
		Left:        cfg.left,
		Right:       cfg.right,
		Top:         cfg.top,
		Bottom:      cfg.bottom,
		FillMode:    cfg.fillMode,
		Filter:      cfg.filter,
		CornerScale: cfg.cornerScale,
	}
	return out, report, nil
}

// Tex9SliceFile reads an input image from inPath, applies Tex9Slice, and
// atomically writes the 8-bit RGBA PNG result to outPath.
func Tex9SliceFile(inPath, outPath string, opts Tex9SliceOptions) (Tex9SliceReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return Tex9SliceReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return Tex9SliceReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := t9slResolveOptions(opts); err != nil {
		return Tex9SliceReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return Tex9SliceReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return Tex9SliceReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return Tex9SliceReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := Tex9Slice(src, opts)
	if err != nil {
		return Tex9SliceReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return Tex9SliceReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return Tex9SliceReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func t9slBlitCorner(dst, src *image.NRGBA, dstX, dstY, srcX, srcY, srcW, srcH, scale int) {
	if srcW <= 0 || srcH <= 0 {
		return
	}
	dstW := srcW * scale
	dstH := srcH * scale
	for dy := range dstH {
		sy := srcY + dy/scale
		sRow := sy * src.Stride
		dRow := (dstY + dy) * dst.Stride
		for dx := range dstW {
			sx := srcX + dx/scale
			sOff := sRow + sx*4
			dOff := dRow + (dstX+dx)*4
			dst.Pix[dOff+0] = src.Pix[sOff+0]
			dst.Pix[dOff+1] = src.Pix[sOff+1]
			dst.Pix[dOff+2] = src.Pix[sOff+2]
			dst.Pix[dOff+3] = src.Pix[sOff+3]
		}
	}
}

func t9slFillHorizEdge(dst, src *image.NRGBA, dstX, dstY, dstW, dstH, srcX, srcY, srcW, scale int, fillMode, filter string) {
	for dy := range dstH {
		sy := srcY + dy/scale
		sRow := sy * src.Stride
		dRow := (dstY + dy) * dst.Stride
		for dx := range dstW {
			dOff := dRow + (dstX+dx)*4
			if fillMode == Tex9SliceFillTile {
				sx := srcX + (dx/scale)%srcW
				sOff := sRow + sx*4
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
				continue
			}
			if filter == Tex9SliceFilterNearest {
				sx := srcX + t9slNearestIndex(dx, dstW, srcW)
				sOff := sRow + sx*4
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
				continue
			}
			x0, x1, tx := t9slBilinearCoord(dx, dstW, srcW)
			r, g, b, a := t9slLerp2(src, sRow+(srcX+x0)*4, sRow+(srcX+x1)*4, tx)
			dst.Pix[dOff+0] = r
			dst.Pix[dOff+1] = g
			dst.Pix[dOff+2] = b
			dst.Pix[dOff+3] = a
		}
	}
}

func t9slFillVertEdge(dst, src *image.NRGBA, dstX, dstY, dstW, dstH, srcX, srcY, srcH, scale int, fillMode, filter string) {
	for dy := range dstH {
		dRow := (dstY + dy) * dst.Stride
		if fillMode == Tex9SliceFillTile {
			sy := srcY + (dy/scale)%srcH
			sRow := sy * src.Stride
			for dx := range dstW {
				sx := srcX + dx/scale
				sOff := sRow + sx*4
				dOff := dRow + (dstX+dx)*4
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
			}
			continue
		}
		if filter == Tex9SliceFilterNearest {
			sy := srcY + t9slNearestIndex(dy, dstH, srcH)
			sRow := sy * src.Stride
			for dx := range dstW {
				sx := srcX + dx/scale
				sOff := sRow + sx*4
				dOff := dRow + (dstX+dx)*4
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
			}
			continue
		}
		y0, y1, ty := t9slBilinearCoord(dy, dstH, srcH)
		row0 := (srcY + y0) * src.Stride
		row1 := (srcY + y1) * src.Stride
		for dx := range dstW {
			sx := srcX + dx/scale
			r, g, b, a := t9slLerp2(src, row0+sx*4, row1+sx*4, ty)
			dOff := dRow + (dstX+dx)*4
			dst.Pix[dOff+0] = r
			dst.Pix[dOff+1] = g
			dst.Pix[dOff+2] = b
			dst.Pix[dOff+3] = a
		}
	}
}

func t9slFillCenter(dst, src *image.NRGBA, dstX, dstY, dstW, dstH, srcX, srcY, srcW, srcH, scale int, fillMode, filter string) {
	if fillMode == Tex9SliceFillTile {
		for dy := range dstH {
			sy := srcY + (dy/scale)%srcH
			sRow := sy * src.Stride
			dRow := (dstY + dy) * dst.Stride
			for dx := range dstW {
				sx := srcX + (dx/scale)%srcW
				sOff := sRow + sx*4
				dOff := dRow + (dstX+dx)*4
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
			}
		}
		return
	}

	if filter == Tex9SliceFilterNearest {
		sxTab := make([]int, dstW)
		for dx := range dstW {
			sxTab[dx] = srcX + t9slNearestIndex(dx, dstW, srcW)
		}
		for dy := range dstH {
			sy := srcY + t9slNearestIndex(dy, dstH, srcH)
			sRow := sy * src.Stride
			dRow := (dstY + dy) * dst.Stride
			for dx := range dstW {
				sOff := sRow + sxTab[dx]*4
				dOff := dRow + (dstX+dx)*4
				dst.Pix[dOff+0] = src.Pix[sOff+0]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = src.Pix[sOff+3]
			}
		}
		return
	}

	type t9slTap struct {
		i0, i1 int
		t      float64
	}
	xTaps := make([]t9slTap, dstW)
	for dx := range dstW {
		x0, x1, tx := t9slBilinearCoord(dx, dstW, srcW)
		xTaps[dx] = t9slTap{i0: (srcX + x0) * 4, i1: (srcX + x1) * 4, t: tx}
	}

	for dy := range dstH {
		y0, y1, ty := t9slBilinearCoord(dy, dstH, srcH)
		row0 := (srcY + y0) * src.Stride
		row1 := (srcY + y1) * src.Stride
		dRow := (dstY + dy) * dst.Stride
		for dx := range dstW {
			xt := xTaps[dx]
			r, g, b, a := t9slLerp4(src, row0+xt.i0, row0+xt.i1, row1+xt.i0, row1+xt.i1, xt.t, ty)
			dOff := dRow + (dstX+dx)*4
			dst.Pix[dOff+0] = r
			dst.Pix[dOff+1] = g
			dst.Pix[dOff+2] = b
			dst.Pix[dOff+3] = a
		}
	}
}

func t9slNearestIndex(dstIdx, dstLen, srcLen int) int {
	if srcLen <= 1 {
		return 0
	}
	idx := (dstIdx * srcLen) / dstLen
	if idx >= srcLen {
		idx = srcLen - 1
	}
	return idx
}

func t9slBilinearCoord(dstIdx, dstLen, srcLen int) (i0, i1 int, t float64) {
	if srcLen <= 1 {
		return 0, 0, 0
	}
	f := (float64(dstIdx)+0.5)*float64(srcLen)/float64(dstLen) - 0.5
	if f <= 0 {
		return 0, 0, 0
	}
	maxF := float64(srcLen - 1)
	if f >= maxF {
		return srcLen - 1, srcLen - 1, 0
	}
	i0 = int(math.Floor(f))
	i1 = i0 + 1
	if i1 >= srcLen {
		i1 = srcLen - 1
	}
	t = f - float64(i0)
	return i0, i1, t
}

// t9slLerp2 interpolates two straight-alpha NRGBA pixels with alpha-weighted
// RGB blending so transparent neighbors never bleed dark halos into edges.
func t9slLerp2(src *image.NRGBA, o0, o1 int, t float64) (uint8, uint8, uint8, uint8) {
	if t <= 0 || o0 == o1 {
		return src.Pix[o0+0], src.Pix[o0+1], src.Pix[o0+2], src.Pix[o0+3]
	}
	if t >= 1 {
		return src.Pix[o1+0], src.Pix[o1+1], src.Pix[o1+2], src.Pix[o1+3]
	}
	w0 := 1.0 - t
	w1 := t
	a0 := float64(src.Pix[o0+3]) / 255.0
	a1 := float64(src.Pix[o1+3]) / 255.0
	outA := w0*a0 + w1*a1
	if outA <= 1e-12 {
		r := w0*float64(src.Pix[o0+0]) + w1*float64(src.Pix[o1+0])
		g := w0*float64(src.Pix[o0+1]) + w1*float64(src.Pix[o1+1])
		b := w0*float64(src.Pix[o0+2]) + w1*float64(src.Pix[o1+2])
		return QuantizeU8(Clamp01(r / 255.0)), QuantizeU8(Clamp01(g / 255.0)), QuantizeU8(Clamp01(b / 255.0)), 0
	}
	p0 := w0 * a0
	p1 := w1 * a1
	invA := 1.0 / (outA * 255.0)
	r := (p0*float64(src.Pix[o0+0]) + p1*float64(src.Pix[o1+0])) * invA
	g := (p0*float64(src.Pix[o0+1]) + p1*float64(src.Pix[o1+1])) * invA
	b := (p0*float64(src.Pix[o0+2]) + p1*float64(src.Pix[o1+2])) * invA
	return QuantizeU8(Clamp01(r)), QuantizeU8(Clamp01(g)), QuantizeU8(Clamp01(b)), QuantizeU8(Clamp01(outA))
}

// t9slLerp4 bilinearly interpolates four straight-alpha NRGBA pixels with
// alpha-weighted RGB blending.
func t9slLerp4(src *image.NRGBA, o00, o10, o01, o11 int, tx, ty float64) (uint8, uint8, uint8, uint8) {
	if ty <= 0 {
		return t9slLerp2(src, o00, o10, tx)
	}
	if ty >= 1 {
		return t9slLerp2(src, o01, o11, tx)
	}
	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	a00 := float64(src.Pix[o00+3]) / 255.0
	a10 := float64(src.Pix[o10+3]) / 255.0
	a01 := float64(src.Pix[o01+3]) / 255.0
	a11 := float64(src.Pix[o11+3]) / 255.0

	outA := w00*a00 + w10*a10 + w01*a01 + w11*a11
	if outA <= 1e-12 {
		r := w00*float64(src.Pix[o00+0]) + w10*float64(src.Pix[o10+0]) + w01*float64(src.Pix[o01+0]) + w11*float64(src.Pix[o11+0])
		g := w00*float64(src.Pix[o00+1]) + w10*float64(src.Pix[o10+1]) + w01*float64(src.Pix[o01+1]) + w11*float64(src.Pix[o11+1])
		b := w00*float64(src.Pix[o00+2]) + w10*float64(src.Pix[o10+2]) + w01*float64(src.Pix[o01+2]) + w11*float64(src.Pix[o11+2])
		return QuantizeU8(Clamp01(r / 255.0)), QuantizeU8(Clamp01(g / 255.0)), QuantizeU8(Clamp01(b / 255.0)), 0
	}

	p00 := w00 * a00
	p10 := w10 * a10
	p01 := w01 * a01
	p11 := w11 * a11
	invA := 1.0 / (outA * 255.0)
	r := (p00*float64(src.Pix[o00+0]) + p10*float64(src.Pix[o10+0]) + p01*float64(src.Pix[o01+0]) + p11*float64(src.Pix[o11+0])) * invA
	g := (p00*float64(src.Pix[o00+1]) + p10*float64(src.Pix[o10+1]) + p01*float64(src.Pix[o01+1]) + p11*float64(src.Pix[o11+1])) * invA
	b := (p00*float64(src.Pix[o00+2]) + p10*float64(src.Pix[o10+2]) + p01*float64(src.Pix[o01+2]) + p11*float64(src.Pix[o11+2])) * invA
	return QuantizeU8(Clamp01(r)), QuantizeU8(Clamp01(g)), QuantizeU8(Clamp01(b)), QuantizeU8(Clamp01(outA))
}
