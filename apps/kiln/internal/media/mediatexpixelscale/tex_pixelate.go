package mediatexpixelscale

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported block-sampling modes for ApplyTexPixelate and ApplyTexPixelateFile.
const (
	TexPixelateModeAverage  = "average"
	TexPixelateModeCenter   = "center"
	TexPixelateModeDominant = "dominant"
)

const (
	tpxlDefaultBlockSize      = 8
	tpxlMinBlockSize          = 1
	tpxlMaxBlockSize          = 256
	tpxlDefaultAlphaThreshold = 128
	tpxlDefaultOutlineColor   = "#141013"
)

// TexPixelateOptions configures ApplyTexPixelate and ApplyTexPixelateFile.
// Use DefaultTexPixelateOptions when overriding non-zero defaults to zero
// (such as AlphaThreshold: 0 to preserve continuous alpha); a bare zero-value
// TexPixelateOptions{} applies all defaults (BlockSize=8, Mode="average",
// Downscale=false, AlphaThreshold=128, Outline=false, OutlineColor="#141013",
// GridAlpha=0).
type TexPixelateOptions struct {
	BlockSize         int
	BlockSizeSet      bool
	Mode              string
	Downscale         bool
	AlphaThreshold    int
	AlphaThresholdSet bool
	Outline           bool
	OutlineColor      string
	GridAlpha         float64
	GridAlphaSet      bool
}

// DefaultTexPixelateOptions returns pixelation options with all defaults explicitly set.
func DefaultTexPixelateOptions() TexPixelateOptions {
	return TexPixelateOptions{
		BlockSize:         tpxlDefaultBlockSize,
		BlockSizeSet:      true,
		Mode:              TexPixelateModeAverage,
		Downscale:         false,
		AlphaThreshold:    tpxlDefaultAlphaThreshold,
		AlphaThresholdSet: true,
		Outline:           false,
		OutlineColor:      tpxlDefaultOutlineColor,
		GridAlpha:         0.0,
		GridAlphaSet:      true,
	}
}

// TexPixelateReport summarizes a completed pixelation pass.
type TexPixelateReport struct {
	Input         string `json:"input,omitempty"`
	Output        string `json:"output,omitempty"`
	SrcWidth      int    `json:"srcWidth"`
	SrcHeight     int    `json:"srcHeight"`
	OutWidth      int    `json:"outWidth"`
	OutHeight     int    `json:"outHeight"`
	BlockSize     int    `json:"blockSize"`
	GridCols      int    `json:"gridCols"`
	GridRows      int    `json:"gridRows"`
	Mode          string `json:"mode"`
	OutlineBlocks int    `json:"outlineBlocks"`
}

type tpxlResolved struct {
	blockSize      int
	mode           string
	downscale      bool
	alphaThreshold int
	outline        bool
	outlineColor   color.NRGBA
	gridAlpha      float64
}

type tpxlBucket struct {
	count int
	sumR  int
	sumG  int
	sumB  int
}

// ApplyTexPixelate converts src into a crisp pixel-art image with optional
// downscaling, binary alpha thresholding, 1-block silhouette outlining, and
// pixel-grid separator lines.
func ApplyTexPixelate(src image.Image, opts TexPixelateOptions) (*image.NRGBA, TexPixelateReport, error) {
	if src == nil {
		return nil, TexPixelateReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexPixelateReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tpxlResolveOptions(opts)
	if err != nil {
		return nil, TexPixelateReport{}, err
	}

	bs := cfg.blockSize
	cols := (srcW + bs - 1) / bs
	rows := (srcH + bs - 1) / bs
	grid := make([]color.NRGBA, cols*rows)

	for by := range rows {
		y0 := by * bs
		y1 := min(y0+bs, srcH)
		for bx := range cols {
			x0 := bx * bs
			x1 := min(x0+bs, srcW)

			var c color.NRGBA
			switch cfg.mode {
			case TexPixelateModeAverage:
				c = tpxlSampleAverage(in, x0, y0, x1, y1)
			case TexPixelateModeCenter:
				c = tpxlSampleCenter(in, x0, y0, x1, y1)
			case TexPixelateModeDominant:
				c = tpxlSampleDominant(in, x0, y0, x1, y1)
			}

			if cfg.alphaThreshold > 0 {
				if int(c.A) >= cfg.alphaThreshold {
					c.A = 255
				} else {
					c = color.NRGBA{}
				}
			}

			grid[by*cols+bx] = c
		}
	}

	outlineBlocks := 0
	if cfg.outline {
		outlineBlocks = tpxlApplyOutline(grid, cols, rows, cfg.outlineColor)
	}

	var out *image.NRGBA
	var outW, outH int
	if cfg.downscale {
		outW, outH = cols, rows
		out = image.NewNRGBA(image.Rect(0, 0, outW, outH))
		for by := range rows {
			dRow := by * out.Stride
			for bx := range cols {
				c := grid[by*cols+bx]
				dOff := dRow + bx*4
				out.Pix[dOff+0] = c.R
				out.Pix[dOff+1] = c.G
				out.Pix[dOff+2] = c.B
				out.Pix[dOff+3] = c.A
			}
		}
	} else {
		outW, outH = srcW, srcH
		out = image.NewNRGBA(image.Rect(0, 0, outW, outH))
		keep := 1.0 - cfg.gridAlpha
		drawGrid := cfg.gridAlpha > 0 && bs > 1

		for by := range rows {
			y0 := by * bs
			y1 := min(y0+bs, srcH)
			for bx := range cols {
				x0 := bx * bs
				x1 := min(x0+bs, srcW)
				c := grid[by*cols+bx]

				gridC := c
				if drawGrid && c.A > 0 {
					gridC.R = uint8(math.Round(float64(c.R) * keep))
					gridC.G = uint8(math.Round(float64(c.G) * keep))
					gridC.B = uint8(math.Round(float64(c.B) * keep))
				}

				for y := y0; y < y1; y++ {
					dRow := y * out.Stride
					isRowLine := drawGrid && y > 0 && y == y0
					for x := x0; x < x1; x++ {
						px := c
						if isRowLine || (drawGrid && x > 0 && x == x0) {
							px = gridC
						}
						dOff := dRow + x*4
						out.Pix[dOff+0] = px.R
						out.Pix[dOff+1] = px.G
						out.Pix[dOff+2] = px.B
						out.Pix[dOff+3] = px.A
					}
				}
			}
		}
	}

	report := TexPixelateReport{
		SrcWidth:      srcW,
		SrcHeight:     srcH,
		OutWidth:      outW,
		OutHeight:     outH,
		BlockSize:     bs,
		GridCols:      cols,
		GridRows:      rows,
		Mode:          cfg.mode,
		OutlineBlocks: outlineBlocks,
	}
	return out, report, nil
}

// ApplyTexPixelateFile reads an input image from inPath, applies ApplyTexPixelate,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexPixelateFile(inPath, outPath string, opts TexPixelateOptions) (TexPixelateReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexPixelateReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexPixelateReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tpxlResolveOptions(opts); err != nil {
		return TexPixelateReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexPixelateReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexPixelateReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexPixelateReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexPixelate(src, opts)
	if err != nil {
		return TexPixelateReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexPixelateReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexPixelateReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tpxlResolveOptions(opts TexPixelateOptions) (tpxlResolved, error) {
	blockSize := opts.BlockSize
	if !opts.BlockSizeSet && blockSize == 0 {
		blockSize = tpxlDefaultBlockSize
	}
	if blockSize < tpxlMinBlockSize || blockSize > tpxlMaxBlockSize {
		return tpxlResolved{}, fmt.Errorf("media: blockSize must be between %d and %d, got %d",
			tpxlMinBlockSize, tpxlMaxBlockSize, blockSize)
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexPixelateModeAverage
	}
	switch mode {
	case TexPixelateModeAverage, TexPixelateModeCenter, TexPixelateModeDominant:
	default:
		return tpxlResolved{}, fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexPixelateModeAverage, TexPixelateModeCenter, TexPixelateModeDominant, opts.Mode)
	}

	alphaThreshold := opts.AlphaThreshold
	if !opts.AlphaThresholdSet && alphaThreshold == 0 {
		alphaThreshold = tpxlDefaultAlphaThreshold
	}
	if alphaThreshold < 0 || alphaThreshold > 255 {
		return tpxlResolved{}, fmt.Errorf("media: alphaThreshold must be between 0 and 255, got %d", alphaThreshold)
	}

	outlineHex := strings.TrimSpace(opts.OutlineColor)
	if outlineHex == "" {
		outlineHex = tpxlDefaultOutlineColor
	}
	outlineColor, err := tpxlParseHexColor(outlineHex)
	if err != nil {
		return tpxlResolved{}, err
	}

	gridAlpha := opts.GridAlpha
	if math.IsNaN(gridAlpha) || math.IsInf(gridAlpha, 0) || gridAlpha < 0 || gridAlpha > 1 {
		return tpxlResolved{}, fmt.Errorf("media: gridAlpha must be between 0 and 1, got %v", gridAlpha)
	}

	return tpxlResolved{
		blockSize:      blockSize,
		mode:           mode,
		downscale:      opts.Downscale,
		alphaThreshold: alphaThreshold,
		outline:        opts.Outline,
		outlineColor:   outlineColor,
		gridAlpha:      gridAlpha,
	}, nil
}

func tpxlParseHexColor(spec string) (color.NRGBA, error) {
	tok := strings.TrimSpace(spec)
	hexStr := strings.TrimPrefix(tok, "#")
	if len(hexStr) != 6 {
		return color.NRGBA{}, fmt.Errorf("media: invalid outline color %q (want #RRGGBB)", spec)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("media: invalid outline color %q (want #RRGGBB)", spec)
	}
	return color.NRGBA{
		R: uint8(v >> 16),
		G: uint8(v >> 8),
		B: uint8(v),
		A: 255,
	}, nil
}

func tpxlSampleAverage(in *image.NRGBA, x0, y0, x1, y1 int) color.NRGBA {
	var sumR, sumG, sumB, sumA float64
	count := 0
	for y := y0; y < y1; y++ {
		row := y * in.Stride
		for x := x0; x < x1; x++ {
			off := row + x*4
			a := float64(in.Pix[off+3]) / 255.0
			sumR += (float64(in.Pix[off+0]) / 255.0) * a
			sumG += (float64(in.Pix[off+1]) / 255.0) * a
			sumB += (float64(in.Pix[off+2]) / 255.0) * a
			sumA += a
			count++
		}
	}
	if count == 0 || sumA == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: mediatexpack.QuantizeU8(sumR / sumA),
		G: mediatexpack.QuantizeU8(sumG / sumA),
		B: mediatexpack.QuantizeU8(sumB / sumA),
		A: mediatexpack.QuantizeU8(sumA / float64(count)),
	}
}

func tpxlSampleCenter(in *image.NRGBA, x0, y0, x1, y1 int) color.NRGBA {
	cx := x0 + (x1-x0)/2
	cy := y0 + (y1-y0)/2
	off := cy*in.Stride + cx*4
	return color.NRGBA{
		R: in.Pix[off+0],
		G: in.Pix[off+1],
		B: in.Pix[off+2],
		A: in.Pix[off+3],
	}
}

func tpxlSampleDominant(in *image.NRGBA, x0, y0, x1, y1 int) color.NRGBA {
	buckets := make(map[uint16]tpxlBucket, 16)
	var sumA float64
	count := 0

	for y := y0; y < y1; y++ {
		row := y * in.Stride
		for x := x0; x < x1; x++ {
			off := row + x*4
			a := in.Pix[off+3]
			sumA += float64(a) / 255.0
			count++
			if a == 0 {
				continue
			}
			r := in.Pix[off+0]
			g := in.Pix[off+1]
			b := in.Pix[off+2]
			key := uint16(r>>3)<<10 | uint16(g>>3)<<5 | uint16(b>>3)
			bk := buckets[key]
			bk.count++
			bk.sumR += int(r)
			bk.sumG += int(g)
			bk.sumB += int(b)
			buckets[key] = bk
		}
	}

	if count == 0 || len(buckets) == 0 {
		return color.NRGBA{}
	}

	var bestKey uint16
	var best tpxlBucket
	first := true
	for key, bk := range buckets {
		if first || bk.count > best.count || (bk.count == best.count && key < bestKey) {
			bestKey = key
			best = bk
			first = false
		}
	}

	return color.NRGBA{
		R: uint8((best.sumR + best.count/2) / best.count),
		G: uint8((best.sumG + best.count/2) / best.count),
		B: uint8((best.sumB + best.count/2) / best.count),
		A: mediatexpack.QuantizeU8(sumA / float64(count)),
	}
}

func tpxlApplyOutline(grid []color.NRGBA, cols, rows int, outlineColor color.NRGBA) int {
	opaque := make([]bool, len(grid))
	for i, c := range grid {
		opaque[i] = c.A >= 128
	}

	added := 0
	for by := range rows {
		for bx := range cols {
			idx := by*cols + bx
			if grid[idx].A != 0 {
				continue
			}
			if (bx > 0 && opaque[idx-1]) ||
				(bx+1 < cols && opaque[idx+1]) ||
				(by > 0 && opaque[idx-cols]) ||
				(by+1 < rows && opaque[idx+cols]) {
				grid[idx] = outlineColor
				added++
			}
		}
	}
	return added
}
