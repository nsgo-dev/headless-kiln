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

// FlipbookPackOptions configures PackFlipbookFiles.
type FlipbookPackOptions struct {
	// Cols is the number of grid columns (0 selects ceil(sqrt(N))).
	Cols int
	// CellWidth is the target cell width in pixels (0 infers from the first frame).
	CellWidth int
	// CellHeight is the target cell height in pixels (0 infers from the first frame).
	CellHeight int
	// Padding is the spacing in pixels between adjacent cells (>= 0, default 0).
	Padding int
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
	FrameCount int                 `json:"frameCount"`
	Frames     []FlipbookFrameMeta `json:"frames"`
}

// FlipbookUnpackOptions configures UnpackFlipbookFile.
type FlipbookUnpackOptions struct {
	// Cols is the number of grid columns (>= 1).
	Cols int
	// Rows is the number of grid rows (>= 1).
	Rows int
	// Padding is the spacing in pixels between adjacent cells (>= 0).
	Padding int
	// MaxFrames caps the number of unpacked frames (0 unpacks all Cols * Rows cells).
	MaxFrames int
}

// FlipbookUnpackReport summarizes a completed flipbook unpack operation.
type FlipbookUnpackReport struct {
	Input      string   `json:"input"`
	OutDir     string   `json:"outDir"`
	Cols       int      `json:"cols"`
	Rows       int      `json:"rows"`
	CellWidth  int      `json:"cellWidth"`
	CellHeight int      `json:"cellHeight"`
	FrameCount int      `json:"frameCount"`
	Files      []string `json:"files"`
}

// ParseFlipbookBgColor parses a flipbook background color ("transparent", "#RRGGBB" or "#RRGGBBAA").
func ParseFlipbookBgColor(s string) (color.NRGBA, error) {
	return tshParseBgColor(s)
}

// PackFlipbookFiles reads ordered PNG/JPEG frame images, optionally bilinear-resizes them
// to a uniform cell size, packs them into a cols x rows PNG sprite sheet atomically at
// outPath, and optionally writes a JSON UV manifest to opts.MetaPath.
func PackFlipbookFiles(framePaths []string, outPath string, opts FlipbookPackOptions) (FlipbookPackReport, error) {
	if len(framePaths) == 0 {
		return FlipbookPackReport{}, fmt.Errorf("media: at least one frame image is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return FlipbookPackReport{}, fmt.Errorf("media: output path is empty")
	}
	if !strings.EqualFold(filepath.Ext(outPath), ".png") {
		return FlipbookPackReport{}, fmt.Errorf("media: flipbook output must end in .png, got %q", outPath)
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

	cellW := opts.CellWidth
	if cellW == 0 {
		cellW = frames[0].Bounds().Dx()
	}
	cellH := opts.CellHeight
	if cellH == 0 {
		cellH = frames[0].Bounds().Dy()
	}

	pad := opts.Padding
	sheetW := cols*cellW + (cols-1)*pad
	sheetH := rows*cellH + (rows-1)*pad
	sheet := image.NewNRGBA(image.Rect(0, 0, sheetW, sheetH))
	if bg.R != 0 || bg.G != 0 || bg.B != 0 || bg.A != 0 {
		tshFillNRGBA(sheet, bg)
	}

	metas := make([]FlipbookFrameMeta, n)
	invW := 1.0 / float64(sheetW)
	invH := 1.0 / float64(sheetH)
	for i, fr := range frames {
		col := i % cols
		row := i / cols
		x := col * (cellW + pad)
		y := row * (cellH + pad)

		cell := fr
		if fr.Bounds().Dx() != cellW || fr.Bounds().Dy() != cellH {
			cell = tshResizeBilinear(fr, cellW, cellH)
		}
		tshBlitCell(sheet, cell, x, y, bg.A > 0)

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

// UnpackFlipbookFile slices a cols x rows flipbook sprite sheet at inPath into individual
// ordered frame PNGs (frame_000.png, frame_001.png, ...) inside outDir.
func UnpackFlipbookFile(inPath, outDir string, opts FlipbookUnpackOptions) (FlipbookUnpackReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return FlipbookUnpackReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return FlipbookUnpackReport{}, fmt.Errorf("media: output directory is empty")
	}
	if opts.Cols < 1 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: cols must be >= 1, got %d", opts.Cols)
	}
	if opts.Rows < 1 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: rows must be >= 1, got %d", opts.Rows)
	}
	if opts.Padding < 0 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: padding must be >= 0, got %d", opts.Padding)
	}
	if opts.MaxFrames < 0 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: max-frames must be >= 0, got %d", opts.MaxFrames)
	}

	img, err := tshDecodeImage(inPath)
	if err != nil {
		return FlipbookUnpackReport{}, err
	}
	sheet := tshToNRGBA(img)
	sheetW, sheetH := sheet.Bounds().Dx(), sheet.Bounds().Dy()
	if sheetW <= 0 || sheetH <= 0 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: input sheet %s is empty", inPath)
	}

	pad := opts.Padding
	availW := sheetW - (opts.Cols-1)*pad
	availH := sheetH - (opts.Rows-1)*pad
	if availW <= 0 || availH <= 0 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: sheet %dx%d is too small for %dx%d grid with padding %d",
			sheetW, sheetH, opts.Cols, opts.Rows, pad)
	}
	if availW%opts.Cols != 0 || availH%opts.Rows != 0 {
		return FlipbookUnpackReport{}, fmt.Errorf("media: sheet %dx%d is not evenly divisible into %dx%d cells with padding %d",
			sheetW, sheetH, opts.Cols, opts.Rows, pad)
	}

	cellW := availW / opts.Cols
	cellH := availH / opts.Rows
	totalSlots := opts.Cols * opts.Rows
	frameCount := totalSlots
	if opts.MaxFrames > 0 && opts.MaxFrames < frameCount {
		frameCount = opts.MaxFrames
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return FlipbookUnpackReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	files := make([]string, frameCount)
	for i := range frameCount {
		col := i % opts.Cols
		row := i / opts.Cols
		x := col * (cellW + pad)
		y := row * (cellH + pad)
		cell := tshSliceCell(sheet, x, y, cellW, cellH)
		outPath := filepath.Join(outDir, fmt.Sprintf("frame_%03d.png", i))
		if err := mediaexr.WritePNG(outPath, cell); err != nil {
			return FlipbookUnpackReport{}, err
		}
		files[i] = outPath
	}

	return FlipbookUnpackReport{
		Input:      inPath,
		OutDir:     outDir,
		Cols:       opts.Cols,
		Rows:       opts.Rows,
		CellWidth:  cellW,
		CellHeight: cellH,
		FrameCount: frameCount,
		Files:      files,
	}, nil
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

func tshBlitCell(dst, src *image.NRGBA, dstX, dstY int, composite bool) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if !composite {
		rowBytes := w * 4
		for y := range h {
			sRow := y * src.Stride
			dRow := (dstY+y)*dst.Stride + dstX*4
			copy(dst.Pix[dRow:dRow+rowBytes], src.Pix[sRow:sRow+rowBytes])
		}
		return
	}
	for y := range h {
		sRow := y * src.Stride
		dRow := (dstY+y)*dst.Stride + dstX*4
		for x := range w {
			so := sRow + x*4
			do := dRow + x*4
			sa := src.Pix[so+3]
			if sa == 255 {
				dst.Pix[do+0] = src.Pix[so+0]
				dst.Pix[do+1] = src.Pix[so+1]
				dst.Pix[do+2] = src.Pix[so+2]
				dst.Pix[do+3] = 255
				continue
			}
			if sa == 0 {
				continue
			}
			saf := float64(sa) / 255.0
			daf := float64(dst.Pix[do+3]) / 255.0
			outA := saf + daf*(1.0-saf)
			if outA <= 0 {
				dst.Pix[do+0] = 0
				dst.Pix[do+1] = 0
				dst.Pix[do+2] = 0
				dst.Pix[do+3] = 0
				continue
			}
			invOutA := 1.0 / outA
			for c := range 3 {
				sc := float64(src.Pix[so+c]) / 255.0
				dc := float64(dst.Pix[do+c]) / 255.0
				outC := (sc*saf + dc*daf*(1.0-saf)) * invOutA
				dst.Pix[do+c] = tshToU8(outC)
			}
			dst.Pix[do+3] = tshToU8(outA)
		}
	}
}

func tshSliceCell(src *image.NRGBA, x, y, w, h int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for row := range h {
		so := (y+row)*src.Stride + x*4
		do := row * dst.Stride
		copy(dst.Pix[do:do+rowBytes], src.Pix[so:so+rowBytes])
	}
	return dst
}

func tshResizeBilinear(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for dy := range dstH {
		sy := (float64(dy)+0.5)*scaleY - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		y1 := tshClampInt(y0+1, 0, srcH-1)
		y0 = tshClampInt(y0, 0, srcH-1)
		wy0 := 1.0 - fy
		wy1 := fy

		row0 := y0 * src.Stride
		row1 := y1 * src.Stride
		dRow := dy * dst.Stride

		for dx := range dstW {
			sx := (float64(dx)+0.5)*scaleX - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			x1 := tshClampInt(x0+1, 0, srcW-1)
			x0 = tshClampInt(x0, 0, srcW-1)
			wx0 := 1.0 - fx
			wx1 := fx

			o00 := row0 + x0*4
			o10 := row0 + x1*4
			o01 := row1 + x0*4
			o11 := row1 + x1*4
			do := dRow + dx*4

			for c := range 4 {
				top := wx0*float64(src.Pix[o00+c]) + wx1*float64(src.Pix[o10+c])
				bot := wx0*float64(src.Pix[o01+c]) + wx1*float64(src.Pix[o11+c])
				val := wy0*top + wy1*bot
				dst.Pix[do+c] = tshClampU8(val)
			}
		}
	}
	return dst
}

func tshClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tshToU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func tshClampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
