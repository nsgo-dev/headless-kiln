package mediatexspecaa

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported cell traversal orders for TexSlice and TexSliceFile.
const (
	TexSliceOrderRowMajor = "row-major"
	TexSliceOrderColMajor = "col-major"
)

const (
	tslcDefaultCols   = 4
	tslcDefaultRows   = 4
	tslcDefaultPrefix = "frame_"
)

// TexSliceOptions configures TexSlice and TexSliceFile.
type TexSliceOptions struct {
	Cols      int
	Rows      int
	Margin    int
	Spacing   int
	SkipEmpty bool
	Trim      bool
	Prefix    string
	Order     string
	MaxFrames int
}

// DefaultTexSliceOptions returns sprite-sheet grid slicing options with
// defaults explicitly populated.
func DefaultTexSliceOptions() TexSliceOptions {
	return TexSliceOptions{
		Cols:      tslcDefaultCols,
		Rows:      tslcDefaultRows,
		Margin:    0,
		Spacing:   0,
		SkipEmpty: false,
		Trim:      false,
		Prefix:    tslcDefaultPrefix,
		Order:     TexSliceOrderRowMajor,
		MaxFrames: 0,
	}
}

// TexSliceFrame describes one extracted frame in a TexSliceReport.
type TexSliceFrame struct {
	Index        int    `json:"index"`
	Col          int    `json:"col"`
	Row          int    `json:"row"`
	SrcX         int    `json:"srcX"`
	SrcY         int    `json:"srcY"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Filename     string `json:"filename"`
	OpaquePixels int    `json:"opaquePixels"`
}

// TexSliceReport summarizes a sprite-sheet or flipbook grid slicing pass.
type TexSliceReport struct {
	Input      string `json:"input,omitempty"`
	OutDir     string `json:"outDir,omitempty"`
	SrcWidth   int    `json:"srcWidth"`
	SrcHeight  int    `json:"srcHeight"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
	CellWidth  int    `json:"cellWidth"`
	CellHeight int    `json:"cellHeight"`
	// LeftoverWidth and LeftoverHeight are the pixels right of and below the last cell that the grid does not reach, 0 when it divides the sheet evenly; anything else usually means wrong Cols, Rows, Margin or Spacing.
	LeftoverWidth  int             `json:"leftoverWidth"`
	LeftoverHeight int             `json:"leftoverHeight"`
	TotalCells     int             `json:"totalCells"`
	WrittenFrames  int             `json:"writtenFrames"`
	SkippedEmpty   int             `json:"skippedEmpty"`
	Order          string          `json:"order"`
	Frames         []TexSliceFrame `json:"frames"`
}

type tslcResolved struct {
	cols      int
	rows      int
	margin    int
	spacing   int
	skipEmpty bool
	trim      bool
	prefix    string
	order     string
	maxFrames int
}

// ParseTexSliceOrder validates and normalizes a traversal order string.
func ParseTexSliceOrder(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexSliceOrderRowMajor, nil
	}
	switch m {
	case TexSliceOrderRowMajor, TexSliceOrderColMajor:
		return m, nil
	default:
		return "", fmt.Errorf("media: order must be %q or %q, got %q", TexSliceOrderRowMajor, TexSliceOrderColMajor, raw)
	}
}

// TexSlice slices a Cols x Rows sprite sheet or flipbook grid into individual
// NRGBA frames and returns the frames alongside a structured slicing report.
func TexSlice(img image.Image, opts TexSliceOptions) ([]*image.NRGBA, TexSliceReport, error) {
	if img == nil {
		return nil, TexSliceReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tslcResolveOptions(opts)
	if err != nil {
		return nil, TexSliceReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexSliceReport{}, fmt.Errorf("media: input image is empty")
	}

	usableW := srcW - 2*cfg.margin - (cfg.cols-1)*cfg.spacing
	usableH := srcH - 2*cfg.margin - (cfg.rows-1)*cfg.spacing
	if usableW < cfg.cols || usableH < cfg.rows {
		return nil, TexSliceReport{}, fmt.Errorf(
			"media: grid %dx%d with margin=%d and spacing=%d does not fit in %dx%d image",
			cfg.cols, cfg.rows, cfg.margin, cfg.spacing, srcW, srcH,
		)
	}

	cellW := usableW / cfg.cols
	cellH := usableH / cfg.rows
	totalCells := cfg.cols * cfg.rows

	frames := make([]*image.NRGBA, 0, totalCells)
	meta := make([]TexSliceFrame, 0, totalCells)
	skippedEmpty := 0

	processCell := func(col, row int) bool {
		if cfg.maxFrames > 0 && len(frames) >= cfg.maxFrames {
			return false
		}
		cellX := cfg.margin + col*(cellW+cfg.spacing)
		cellY := cfg.margin + row*(cellH+cfg.spacing)

		opaque, minX, minY, maxX, maxY := tslcScanCell(in, cellX, cellY, cellW, cellH)
		if opaque == 0 && cfg.skipEmpty {
			skippedEmpty++
			return true
		}

		subX, subY, subW, subH := 0, 0, cellW, cellH
		if cfg.trim {
			if opaque > 0 {
				subX = minX
				subY = minY
				subW = maxX - minX + 1
				subH = maxY - minY + 1
			} else {
				subX, subY, subW, subH = 0, 0, 1, 1
			}
		}

		srcX := cellX + subX
		srcY := cellY + subY
		frameImg := tslcExtractRect(in, srcX, srcY, subW, subH)
		idx := len(frames)
		frames = append(frames, frameImg)
		meta = append(meta, TexSliceFrame{
			Index:        idx,
			Col:          col,
			Row:          row,
			SrcX:         srcX,
			SrcY:         srcY,
			Width:        subW,
			Height:       subH,
			Filename:     fmt.Sprintf("%s%03d.png", cfg.prefix, idx),
			OpaquePixels: opaque,
		})
		return true
	}

	if cfg.order == TexSliceOrderColMajor {
	colLoop:
		for col := range cfg.cols {
			for row := range cfg.rows {
				if !processCell(col, row) {
					break colLoop
				}
			}
		}
	} else {
	rowLoop:
		for row := range cfg.rows {
			for col := range cfg.cols {
				if !processCell(col, row) {
					break rowLoop
				}
			}
		}
	}

	report := TexSliceReport{
		SrcWidth:       srcW,
		SrcHeight:      srcH,
		Cols:           cfg.cols,
		Rows:           cfg.rows,
		CellWidth:      cellW,
		CellHeight:     cellH,
		LeftoverWidth:  usableW % cfg.cols,
		LeftoverHeight: usableH % cfg.rows,
		TotalCells:     totalCells,
		WrittenFrames:  len(frames),
		SkippedEmpty:   skippedEmpty,
		Order:          cfg.order,
		Frames:         meta,
	}
	return frames, report, nil
}

// TexSliceFile reads an input sprite sheet from inPath, slices it with TexSlice,
// creates outDir if needed, and deterministically writes each numbered PNG frame.
func TexSliceFile(inPath, outDir string, opts TexSliceOptions) (TexSliceReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSliceReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return TexSliceReport{}, fmt.Errorf("media: output directory is empty")
	}
	if _, err := tslcResolveOptions(opts); err != nil {
		return TexSliceReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSliceReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSliceReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	frames, report, err := TexSlice(src, opts)
	if err != nil {
		return TexSliceReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return TexSliceReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}
	for i, frameImg := range frames {
		outPath := filepath.Join(outDir, report.Frames[i].Filename)
		if err := mediaexr.WritePNG(outPath, frameImg); err != nil {
			return TexSliceReport{}, err
		}
	}

	report.Input = inPath
	report.OutDir = outDir
	return report, nil
}

func tslcResolveOptions(opts TexSliceOptions) (tslcResolved, error) {
	if opts.Cols < 1 {
		return tslcResolved{}, fmt.Errorf("media: cols must be >= 1, got %d", opts.Cols)
	}
	if opts.Rows < 1 {
		return tslcResolved{}, fmt.Errorf("media: rows must be >= 1, got %d", opts.Rows)
	}
	if opts.Margin < 0 {
		return tslcResolved{}, fmt.Errorf("media: margin must be >= 0, got %d", opts.Margin)
	}
	if opts.Spacing < 0 {
		return tslcResolved{}, fmt.Errorf("media: spacing must be >= 0, got %d", opts.Spacing)
	}
	if opts.MaxFrames < 0 {
		return tslcResolved{}, fmt.Errorf("media: max-frames must be >= 0, got %d", opts.MaxFrames)
	}
	order, err := ParseTexSliceOrder(opts.Order)
	if err != nil {
		return tslcResolved{}, err
	}
	prefix := opts.Prefix
	if prefix == "" {
		prefix = tslcDefaultPrefix
	}
	if strings.ContainsAny(prefix, `/\`) {
		return tslcResolved{}, fmt.Errorf("media: prefix must not contain path separators, got %q", opts.Prefix)
	}
	return tslcResolved{
		cols:      opts.Cols,
		rows:      opts.Rows,
		margin:    opts.Margin,
		spacing:   opts.Spacing,
		skipEmpty: opts.SkipEmpty,
		trim:      opts.Trim,
		prefix:    prefix,
		order:     order,
		maxFrames: opts.MaxFrames,
	}, nil
}

func tslcScanCell(in *image.NRGBA, cellX, cellY, cellW, cellH int) (opaque, minX, minY, maxX, maxY int) {
	minX, minY = cellW, cellH
	maxX, maxY = -1, -1
	for y := range cellH {
		rowOff := (cellY + y) * in.Stride
		for x := range cellW {
			if in.Pix[rowOff+(cellX+x)*4+3] > 0 {
				opaque++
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
	}
	return opaque, minX, minY, maxX, maxY
}

func tslcExtractRect(in *image.NRGBA, srcX, srcY, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	rowBytes := w * 4
	for y := range h {
		sOff := (srcY+y)*in.Stride + srcX*4
		dOff := y * out.Stride
		copy(out.Pix[dOff:dOff+rowBytes], in.Pix[sOff:sOff+rowBytes])
	}
	return out
}
