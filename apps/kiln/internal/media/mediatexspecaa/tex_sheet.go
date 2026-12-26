package mediatexspecaa

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// FlipbookFrameMeta records the grid placement, pixel rectangle and normalized UV
// coordinates for one packed frame in a flipbook sprite sheet.
type FlipbookFrameMeta struct {
	Index  int     `json:"index"`
	Source string  `json:"source,omitempty"`
	Col    int     `json:"col"`
	Row    int     `json:"row"`
	X      int     `json:"x"`
	Y      int     `json:"y"`
	W      int     `json:"w"`
	H      int     `json:"h"`
	U0     float64 `json:"u0"`
	V0     float64 `json:"v0"`
	U1     float64 `json:"u1"`
	V1     float64 `json:"v1"`
}

// How PackFlipbookFiles fits frames whose size differs from the cell's, and where it places a frame smaller than its cell.
const (
	FlipbookFitContain = "contain"
	FlipbookFitStretch = "stretch"

	FlipbookAlignCenter       = "center"
	FlipbookAlignTopLeft      = "top-left"
	FlipbookAlignBottomCenter = "bottom-center"
)

// FlipbookPackOptions configures PackFlipbookFiles.
type FlipbookPackOptions struct {
	// Cols is the number of grid columns (0 selects ceil(sqrt(N))).
	Cols int
	// CellWidth and CellHeight are the cell size in pixels. 0 takes the largest frame's, or the first frame's when Fit is stretch.
	CellWidth, CellHeight int
	// Fit is contain (the default), which keeps each frame's aspect ratio, scaling it to the cell only when a cell size is given, or stretch, which resizes each frame to exactly the cell.
	Fit string
	// Align places a frame smaller than its cell: center (the default), top-left or bottom-center.
	Align string
	// Padding is the spacing in pixels between adjacent cells (>= 0, default 0).
	Padding int
	// Margin is the border in pixels around the whole grid (>= 0, default 0).
	Margin int
	// Pow2 grows the sheet to the right and below up to power-of-two sizes.
	Pow2 bool
	// BgColor is the sheet background fill: "transparent" (default), "#RRGGBB" or "#RRGGBBAA".
	BgColor string
	// MetaPath optionally writes the JSON manifest with normalized UV rects.
	MetaPath string
}

// FlipbookPackReport summarizes a completed flipbook pack operation.
type FlipbookPackReport struct {
	Output     string              `json:"output"`
	MetaPath   string              `json:"metaPath,omitempty"`
	Width      int                 `json:"width"`
	Height     int                 `json:"height"`
	Cols       int                 `json:"cols"`
	Rows       int                 `json:"rows"`
	CellWidth  int                 `json:"cellWidth"`
	CellHeight int                 `json:"cellHeight"`
	Padding    int                 `json:"padding"`
	Margin     int                 `json:"margin"`
	Fit        string              `json:"fit"`
	Align      string              `json:"align"`
	FrameCount int                 `json:"frameCount"`
	Frames     []FlipbookFrameMeta `json:"frames"`
}

// ParseFlipbookFit validates and normalizes a fit mode; empty means contain.
func ParseFlipbookFit(s string) (string, error) {
	switch f := strings.ToLower(strings.TrimSpace(s)); f {
	case "":
		return FlipbookFitContain, nil
	case FlipbookFitContain, FlipbookFitStretch:
		return f, nil
	default:
		return "", fmt.Errorf("fit must be %s or %s, got %q", FlipbookFitContain, FlipbookFitStretch, s)
	}
}

// ParseFlipbookAlign validates and normalizes a cell alignment; empty means center.
func ParseFlipbookAlign(s string) (string, error) {
	switch a := strings.ToLower(strings.TrimSpace(s)); a {
	case "":
		return FlipbookAlignCenter, nil
	case FlipbookAlignCenter, FlipbookAlignTopLeft, FlipbookAlignBottomCenter:
		return a, nil
	default:
		return "", fmt.Errorf("align must be %s, %s or %s, got %q", FlipbookAlignCenter, FlipbookAlignTopLeft, FlipbookAlignBottomCenter, s)
	}
}

// ParseFlipbookBgColor parses a flipbook background color ("transparent", "#RRGGBB" or "#RRGGBBAA").
func ParseFlipbookBgColor(s string) (color.NRGBA, error) {
	return tshParseBgColor(s)
}

// PackFlipbookFiles reads ordered PNG/JPEG frame images, fits each to a uniform cell, packs them into a cols x rows PNG sprite sheet atomically at outPath, and optionally writes a JSON UV manifest to opts.MetaPath.
func PackFlipbookFiles(framePaths []string, outPath string, opts FlipbookPackOptions) (FlipbookPackReport, error) {
	if len(framePaths) == 0 {
		return FlipbookPackReport{}, fmt.Errorf("media: at least one frame image is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return FlipbookPackReport{}, fmt.Errorf("media: output path is empty")
	}
	if !strings.EqualFold(filepath.Ext(outPath), ".png") {
		return FlipbookPackReport{}, diag.Usagef("media: flipbook output must end in .png, got %q", outPath)
	}
	if opts.Cols < 0 {
		return FlipbookPackReport{}, fmt.Errorf("media: cols must be >= 0, got %d", opts.Cols)
	}
	if opts.CellWidth < 0 || opts.CellHeight < 0 {
		return FlipbookPackReport{}, fmt.Errorf("media: cell size must be >= 0, got %dx%d", opts.CellWidth, opts.CellHeight)
	}
	if opts.Padding < 0 {
		return FlipbookPackReport{}, fmt.Errorf("media: padding must be >= 0, got %d", opts.Padding)
	}
	if opts.Margin < 0 {
		return FlipbookPackReport{}, fmt.Errorf("media: margin must be >= 0, got %d", opts.Margin)
	}
	fit, err := ParseFlipbookFit(opts.Fit)
	if err != nil {
		return FlipbookPackReport{}, fmt.Errorf("media: %w", err)
	}
	align, err := ParseFlipbookAlign(opts.Align)
	if err != nil {
		return FlipbookPackReport{}, fmt.Errorf("media: %w", err)
	}
	bg, err := tshParseBgColor(opts.BgColor)
	if err != nil {
		return FlipbookPackReport{}, fmt.Errorf("media: %w", err)
	}

	frames := make([]*image.NRGBA, len(framePaths))
	for i, p := range framePaths {
		if strings.TrimSpace(p) == "" {
			return FlipbookPackReport{}, fmt.Errorf("media: frame %d path is empty", i)
		}
		img, err := tshDecodeImage(p)
		if err != nil {
			return FlipbookPackReport{}, err
		}
		b := img.Bounds()
		if b.Dx() <= 0 || b.Dy() <= 0 {
			return FlipbookPackReport{}, fmt.Errorf("media: frame %s is empty", p)
		}
		frames[i] = tshToNRGBA(img)
	}

	n := len(frames)
	cols := opts.Cols
	if cols == 0 {
		cols = int(math.Ceil(math.Sqrt(float64(n))))
	}
	rows := (n + cols - 1) / cols

	autoW, autoH := frames[0].Bounds().Dx(), frames[0].Bounds().Dy()
	if fit == FlipbookFitContain {
		for _, fr := range frames {
			autoW, autoH = max(autoW, fr.Bounds().Dx()), max(autoH, fr.Bounds().Dy())
		}
	}
	scale := opts.CellWidth > 0 || opts.CellHeight > 0
	cellW, cellH := opts.CellWidth, opts.CellHeight
	if cellW == 0 {
		cellW = autoW
	}
	if cellH == 0 {
		cellH = autoH
	}

	pad, margin := opts.Padding, opts.Margin
	sheetW := 2*margin + cols*cellW + (cols-1)*pad
	sheetH := 2*margin + rows*cellH + (rows-1)*pad
	if opts.Pow2 {
		sheetW, sheetH = tshNextPow2(sheetW), tshNextPow2(sheetH)
	}
	sheet := image.NewNRGBA(image.Rect(0, 0, sheetW, sheetH))
	if bg != (color.NRGBA{}) {
		tshFillNRGBA(sheet, bg)
	}

	metas := make([]FlipbookFrameMeta, n)
	invW := 1.0 / float64(sheetW)
	invH := 1.0 / float64(sheetH)
	for i, fr := range frames {
		col := i % cols
		row := i / cols
		x := margin + col*(cellW+pad)
		y := margin + row*(cellH+pad)

		w, h := fr.Bounds().Dx(), fr.Bounds().Dy()
		switch {
		case fit == FlipbookFitStretch:
			w, h = cellW, cellH
		case scale:
			w, h = tshFitAspect(w, h, cellW, cellH)
		}
		if w != fr.Bounds().Dx() || h != fr.Bounds().Dy() {
			fr = tshResizeBilinear(fr, w, h)
		}
		offX, offY := tshAlignOffset(cellW, cellH, w, h, align)
		tshBlitOver(sheet, fr, x+offX, y+offY)

		metas[i] = FlipbookFrameMeta{
			Index:  i,
			Source: framePaths[i],
			Col:    col,
			Row:    row,
			X:      x,
			Y:      y,
			W:      cellW,
			H:      cellH,
			U0:     float64(x) * invW,
			V0:     float64(y) * invH,
			U1:     float64(x+cellW) * invW,
			V1:     float64(y+cellH) * invH,
		}
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return FlipbookPackReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, sheet); err != nil {
		return FlipbookPackReport{}, err
	}

	metaPath := strings.TrimSpace(opts.MetaPath)
	report := FlipbookPackReport{
		Output:     outPath,
		MetaPath:   metaPath,
		Width:      sheetW,
		Height:     sheetH,
		Cols:       cols,
		Rows:       rows,
		CellWidth:  cellW,
		CellHeight: cellH,
		Padding:    pad,
		Margin:     margin,
		Fit:        fit,
		Align:      align,
		FrameCount: n,
		Frames:     metas,
	}

	if metaPath != "" {
		if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
			return FlipbookPackReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(metaPath), err)
		}
		if err := mediaexr.WriteFileAtomic(metaPath, func(w io.Writer) error {
			enc := json.NewEncoder(w)
			enc.SetIndent("", "  ")
			enc.SetEscapeHTML(false)
			return enc.Encode(report)
		}); err != nil {
			return FlipbookPackReport{}, err
		}
	}

	return report, nil
}

func tshParseBgColor(s string) (color.NRGBA, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.EqualFold(trimmed, "transparent") {
		return color.NRGBA{}, nil
	}
	if !strings.HasPrefix(trimmed, "#") {
		return color.NRGBA{}, fmt.Errorf("invalid bg color %q (want transparent, #RRGGBB or #RRGGBBAA)", s)
	}
	hex := trimmed[1:]
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, fmt.Errorf("invalid bg color %q (want transparent, #RRGGBB or #RRGGBBAA)", s)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("invalid bg hex color %q: %w", s, err)
	}
	if len(hex) == 6 {
		return color.NRGBA{
			R: uint8(v >> 16),
			G: uint8(v >> 8),
			B: uint8(v),
			A: 255,
		}, nil
	}
	return color.NRGBA{
		R: uint8(v >> 24),
		G: uint8(v >> 16),
		B: uint8(v >> 8),
		A: uint8(v),
	}, nil
}

func tshDecodeImage(path string) (image.Image, error) {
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

func tshToNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if nrgba, ok := src.(*image.NRGBA); ok {
		rowBytes := w * 4
		for y := range h {
			sRow := (b.Min.Y+y-nrgba.Rect.Min.Y)*nrgba.Stride + (b.Min.X-nrgba.Rect.Min.X)*4
			dRow := y * dst.Stride
			copy(dst.Pix[dRow:dRow+rowBytes], nrgba.Pix[sRow:sRow+rowBytes])
		}
		return dst
	}
	for y := range h {
		for x := range w {
			dst.Set(x, y, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func tshFillNRGBA(dst *image.NRGBA, c color.NRGBA) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for y := range h {
		row := y * dst.Stride
		for x := range w {
			off := row + x*4
			dst.Pix[off+0] = c.R
			dst.Pix[off+1] = c.G
			dst.Pix[off+2] = c.B
			dst.Pix[off+3] = c.A
		}
	}
}

func tshNextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func tshFitAspect(srcW, srcH, boxW, boxH int) (int, int) {
	scale := math.Min(float64(boxW)/float64(srcW), float64(boxH)/float64(srcH))
	dstW := max(1, int(math.Round(float64(srcW)*scale)))
	dstH := max(1, int(math.Round(float64(srcH)*scale)))
	if dstW > boxW {
		dstW = boxW
	}
	if dstH > boxH {
		dstH = boxH
	}
	return dstW, dstH
}

func tshAlignOffset(cellW, cellH, fw, fh int, align string) (int, int) {
	switch align {
	case FlipbookAlignTopLeft:
		return 0, 0
	case FlipbookAlignBottomCenter:
		return (cellW - fw) / 2, cellH - fh
	default: // center
		return (cellW - fw) / 2, (cellH - fh) / 2
	}
}

// tshBlitOver composites src over dst with its top left at dstX, dstY.
func tshBlitOver(dst, src *image.NRGBA, dstX, dstY int) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	for y := range sh {
		ty := dstY + y
		if ty < 0 || ty >= dh {
			continue
		}
		sRow := y * src.Stride
		dRow := ty * dst.Stride
		for x := range sw {
			tx := dstX + x
			if tx < 0 || tx >= dw {
				continue
			}
			sOff := sRow + x*4
			dOff := dRow + tx*4
			sa := src.Pix[sOff+3]
			da := dst.Pix[dOff+3]
			if sa == 255 || da == 0 {
				// Over nothing a frame keeps the color of its transparent pixels, which texture filtering reads.
				dst.Pix[dOff] = src.Pix[sOff]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = sa
				continue
			}
			if sa == 0 {
				continue
			}
			// Straight-alpha Porter-Duff source-over compositing.
			sAlpha := float64(sa) / 255.0
			dAlpha := float64(da) / 255.0
			outA := sAlpha + dAlpha*(1.0-sAlpha)
			if outA <= 0 {
				dst.Pix[dOff] = 0
				dst.Pix[dOff+1] = 0
				dst.Pix[dOff+2] = 0
				dst.Pix[dOff+3] = 0
				continue
			}
			invOutA := 1.0 / outA
			dst.Pix[dOff] = tshClampU8((float64(src.Pix[sOff])*sAlpha + float64(dst.Pix[dOff])*dAlpha*(1.0-sAlpha)) * invOutA)
			dst.Pix[dOff+1] = tshClampU8((float64(src.Pix[sOff+1])*sAlpha + float64(dst.Pix[dOff+1])*dAlpha*(1.0-sAlpha)) * invOutA)
			dst.Pix[dOff+2] = tshClampU8((float64(src.Pix[sOff+2])*sAlpha + float64(dst.Pix[dOff+2])*dAlpha*(1.0-sAlpha)) * invOutA)
			dst.Pix[dOff+3] = tshClampU8(outA * 255.0)
		}
	}
}

// tshResizeBilinear resizes src by bilinear sampling of premultiplied color, so transparent pixels lend no color to an edge.
func tshResizeBilinear(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)
	maxX := float64(srcW - 1)
	maxY := float64(srcH - 1)

	for dy := range dstH {
		v := (float64(dy)+0.5)*scaleY - 0.5
		if v < 0 {
			v = 0
		} else if v > maxY {
			v = maxY
		}
		y0 := int(math.Floor(v))
		y1 := min(y0+1, srcH-1)
		fy := v - float64(y0)
		row0 := y0 * src.Stride
		row1 := y1 * src.Stride
		dRow := dy * dst.Stride

		for dx := range dstW {
			u := (float64(dx)+0.5)*scaleX - 0.5
			if u < 0 {
				u = 0
			} else if u > maxX {
				u = maxX
			}
			x0 := int(math.Floor(u))
			x1 := min(x0+1, srcW-1)
			fx := u - float64(x0)

			w00 := (1.0 - fx) * (1.0 - fy)
			w10 := fx * (1.0 - fy)
			w01 := (1.0 - fx) * fy
			w11 := fx * fy

			o00 := row0 + x0*4
			o10 := row0 + x1*4
			o01 := row1 + x0*4
			o11 := row1 + x1*4

			a00 := float64(src.Pix[o00+3]) / 255.0
			a10 := float64(src.Pix[o10+3]) / 255.0
			a01 := float64(src.Pix[o01+3]) / 255.0
			a11 := float64(src.Pix[o11+3]) / 255.0

			a := w00*a00 + w10*a10 + w01*a01 + w11*a11
			dOff := dRow + dx*4
			if a <= 1e-6 {
				dst.Pix[dOff] = 0
				dst.Pix[dOff+1] = 0
				dst.Pix[dOff+2] = 0
				dst.Pix[dOff+3] = 0
				continue
			}

			r := w00*float64(src.Pix[o00])*a00 + w10*float64(src.Pix[o10])*a10 + w01*float64(src.Pix[o01])*a01 + w11*float64(src.Pix[o11])*a11
			g := w00*float64(src.Pix[o00+1])*a00 + w10*float64(src.Pix[o10+1])*a10 + w01*float64(src.Pix[o01+1])*a01 + w11*float64(src.Pix[o11+1])*a11
			b := w00*float64(src.Pix[o00+2])*a00 + w10*float64(src.Pix[o10+2])*a10 + w01*float64(src.Pix[o01+2])*a01 + w11*float64(src.Pix[o11+2])*a11

			invA := 1.0 / a
			dst.Pix[dOff] = tshClampU8(r * invA)
			dst.Pix[dOff+1] = tshClampU8(g * invA)
			dst.Pix[dOff+2] = tshClampU8(b * invA)
			dst.Pix[dOff+3] = tshClampU8(a * 255.0)
		}
	}
	return dst
}

func tshClampU8(v float64) uint8 {
	r := math.Round(v)
	if r <= 0 {
		return 0
	}
	if r >= 255 {
		return 255
	}
	return uint8(r)
}
