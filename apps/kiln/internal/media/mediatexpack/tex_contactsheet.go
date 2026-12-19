package mediatexpack

import (
	"encoding/json"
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

// Supported cell alignments for TexContactSheet and TexContactSheetFiles.
const (
	TexContactSheetAlignCenter       = "center"
	TexContactSheetAlignTopLeft      = "top-left"
	TexContactSheetAlignBottomCenter = "bottom-center"
)

const (
	tcshDefaultBgColor = "transparent"
	tcshDefaultAlign   = TexContactSheetAlignCenter
)

// TexContactSheetInput is one named frame passed to TexContactSheet.
type TexContactSheetInput struct {
	Name  string
	Image image.Image
}

// TexContactSheetOptions configures TexContactSheet and TexContactSheetFiles.
type TexContactSheetOptions struct {
	Cols         int
	CellWidth    int
	CellHeight   int
	Padding      int
	Margin       int
	BgColor      string
	Align        string
	PowerOfTwo   bool
	ManifestPath string
}

// DefaultTexContactSheetOptions returns contact-sheet assembly options with
// defaults explicitly populated.
func DefaultTexContactSheetOptions() TexContactSheetOptions {
	return TexContactSheetOptions{
		Cols:         0,
		CellWidth:    0,
		CellHeight:   0,
		Padding:      0,
		Margin:       0,
		BgColor:      tcshDefaultBgColor,
		Align:        tcshDefaultAlign,
		PowerOfTwo:   false,
		ManifestPath: "",
	}
}

// TexContactSheetCell describes one placed cell in a TexContactSheetReport.
type TexContactSheetCell struct {
	Index  int     `json:"index"`
	Name   string  `json:"name"`
	Col    int     `json:"col"`
	Row    int     `json:"row"`
	X      int     `json:"x"`
	Y      int     `json:"y"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	U0     float64 `json:"u0"`
	V0     float64 `json:"v0"`
	U1     float64 `json:"u1"`
	V1     float64 `json:"v1"`
}

// TexContactSheetReport summarizes a flipbook or contact-sheet grid assembly pass.
type TexContactSheetReport struct {
	OutPath      string                `json:"outPath,omitempty"`
	ManifestPath string                `json:"manifestPath,omitempty"`
	OutWidth     int                   `json:"outWidth"`
	OutHeight    int                   `json:"outHeight"`
	Cols         int                   `json:"cols"`
	Rows         int                   `json:"rows"`
	CellWidth    int                   `json:"cellWidth"`
	CellHeight   int                   `json:"cellHeight"`
	FrameCount   int                   `json:"frameCount"`
	Padding      int                   `json:"padding"`
	Margin       int                   `json:"margin"`
	Align        string                `json:"align"`
	BgColor      string                `json:"bgColor,omitempty"`
	PowerOfTwo   bool                  `json:"powerOfTwo,omitempty"`
	Cells        []TexContactSheetCell `json:"cells"`
}

type tcshResolved struct {
	cols       int
	cellWidth  int
	cellHeight int
	padding    int
	margin     int
	bgColorRaw string
	bgColor    color.NRGBA
	align      string
	powerOfTwo bool
}

// ParseTexContactSheetAlign validates and normalizes a cell alignment string.
func ParseTexContactSheetAlign(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return tcshDefaultAlign, nil
	}
	switch m {
	case TexContactSheetAlignCenter, TexContactSheetAlignTopLeft, TexContactSheetAlignBottomCenter:
		return m, nil
	default:
		return "", fmt.Errorf(
			"media: align must be %q, %q or %q, got %q",
			TexContactSheetAlignCenter, TexContactSheetAlignTopLeft, TexContactSheetAlignBottomCenter, raw,
		)
	}
}

// ParseTexContactSheetBgColor parses "transparent", "#RRGGBB", or "#RRGGBBAA".
func ParseTexContactSheetBgColor(raw string) (color.NRGBA, string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, tcshDefaultBgColor) {
		return color.NRGBA{}, tcshDefaultBgColor, nil
	}
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, "", fmt.Errorf("media: bg-color must be %q, #RRGGBB or #RRGGBBAA, got %q", tcshDefaultBgColor, raw)
	}
	hex := s[1:]
	if len(hex) != 6 && len(hex) != 8 {
		return color.NRGBA{}, "", fmt.Errorf("media: bg-color must be %q, #RRGGBB or #RRGGBBAA, got %q", tcshDefaultBgColor, raw)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return color.NRGBA{}, "", fmt.Errorf("media: invalid bg-color %q: %w", raw, err)
	}
	if len(hex) == 6 {
		c := color.NRGBA{
			R: uint8((v >> 16) & 0xff),
			G: uint8((v >> 8) & 0xff),
			B: uint8(v & 0xff),
			A: 255,
		}
		return c, "#" + strings.ToLower(hex), nil
	}
	c := color.NRGBA{
		R: uint8((v >> 24) & 0xff),
		G: uint8((v >> 16) & 0xff),
		B: uint8((v >> 8) & 0xff),
		A: uint8(v & 0xff),
	}
	return c, "#" + strings.ToLower(hex), nil
}

// TexContactSheet assembles a sequence of input frames into a uniform Cols x Rows
// flipbook or contact-sheet NRGBA image and returns a structured cell/UV report.
func TexContactSheet(inputs []TexContactSheetInput, opts TexContactSheetOptions) (*image.NRGBA, TexContactSheetReport, error) {
	if len(inputs) == 0 {
		return nil, TexContactSheetReport{}, fmt.Errorf("media: at least one input frame is required")
	}
	cfg, err := tcshResolveOptions(opts)
	if err != nil {
		return nil, TexContactSheetReport{}, err
	}

	frames := make([]*image.NRGBA, len(inputs))
	names := make([]string, len(inputs))
	maxW, maxH := 0, 0
	for i, inp := range inputs {
		if inp.Image == nil {
			return nil, TexContactSheetReport{}, fmt.Errorf("media: input frame %d is nil", i)
		}
		nr := InternalToNRGBA(inp.Image)
		w, h := nr.Bounds().Dx(), nr.Bounds().Dy()
		if w <= 0 || h <= 0 {
			return nil, TexContactSheetReport{}, fmt.Errorf("media: input frame %d is empty", i)
		}
		frames[i] = nr
		name := strings.TrimSpace(inp.Name)
		if name == "" {
			name = fmt.Sprintf("frame_%03d", i)
		}
		names[i] = name
		if w > maxW {
			maxW = w
		}
		if h > maxH {
			maxH = h
		}
	}

	cols := cfg.cols
	if cols == 0 {
		cols = int(math.Ceil(math.Sqrt(float64(len(frames)))))
	}
	rows := (len(frames) + cols - 1) / cols

	explicitScale := cfg.cellWidth > 0 || cfg.cellHeight > 0
	cellW := cfg.cellWidth
	if cellW == 0 {
		cellW = maxW
	}
	cellH := cfg.cellHeight
	if cellH == 0 {
		cellH = maxH
	}

	rawW := 2*cfg.margin + cols*cellW + (cols-1)*cfg.padding
	rawH := 2*cfg.margin + rows*cellH + (rows-1)*cfg.padding
	outW, outH := rawW, rawH
	if cfg.powerOfTwo {
		outW = tcshNextPow2(rawW)
		outH = tcshNextPow2(rawH)
	}

	canvas := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	if cfg.bgColor != (color.NRGBA{}) {
		tcshFillNRGBA(canvas, cfg.bgColor)
	}

	cells := make([]TexContactSheetCell, len(frames))
	invW := 1.0 / float64(outW)
	invH := 1.0 / float64(outH)

	for i, frame := range frames {
		col := i % cols
		row := i / cols
		cellX := cfg.margin + col*(cellW+cfg.padding)
		cellY := cfg.margin + row*(cellH+cfg.padding)

		placed := frame
		if explicitScale {
			dstW, dstH := tcshFitAspect(frame.Bounds().Dx(), frame.Bounds().Dy(), cellW, cellH)
			if dstW != frame.Bounds().Dx() || dstH != frame.Bounds().Dy() {
				placed = tcshBilinearResize(frame, dstW, dstH)
			}
		}

		fw, fh := placed.Bounds().Dx(), placed.Bounds().Dy()
		offX, offY := tcshAlignOffset(cellW, cellH, fw, fh, cfg.align)
		tcshBlitOver(canvas, placed, cellX+offX, cellY+offY)

		cells[i] = TexContactSheetCell{
			Index:  i,
			Name:   names[i],
			Col:    col,
			Row:    row,
			X:      cellX,
			Y:      cellY,
			Width:  cellW,
			Height: cellH,
			U0:     float64(cellX) * invW,
			V0:     float64(cellY) * invH,
			U1:     float64(cellX+cellW) * invW,
			V1:     float64(cellY+cellH) * invH,
		}
	}

	report := TexContactSheetReport{
		OutWidth:   outW,
		OutHeight:  outH,
		Cols:       cols,
		Rows:       rows,
		CellWidth:  cellW,
		CellHeight: cellH,
		FrameCount: len(frames),
		Padding:    cfg.padding,
		Margin:     cfg.margin,
		Align:      cfg.align,
		BgColor:    cfg.bgColorRaw,
		PowerOfTwo: cfg.powerOfTwo,
		Cells:      cells,
	}
	return canvas, report, nil
}

// TexContactSheetFiles decodes PNG/JPEG frames from inPaths in order, assembles
// them with TexContactSheet, writes the resulting PNG to outPath, and optionally
// writes the JSON cell/UV manifest to opts.ManifestPath.
func TexContactSheetFiles(inPaths []string, outPath string, opts TexContactSheetOptions) (TexContactSheetReport, error) {
	if len(inPaths) == 0 {
		return TexContactSheetReport{}, fmt.Errorf("media: at least one input file is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexContactSheetReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcshResolveOptions(opts); err != nil {
		return TexContactSheetReport{}, err
	}

	inputs := make([]TexContactSheetInput, 0, len(inPaths))
	for _, p := range inPaths {
		if strings.TrimSpace(p) == "" {
			return TexContactSheetReport{}, fmt.Errorf("media: input path is empty")
		}
		img, err := tcshDecodeImage(p)
		if err != nil {
			return TexContactSheetReport{}, err
		}
		base := filepath.Base(p)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		inputs = append(inputs, TexContactSheetInput{
			Name:  stem,
			Image: img,
		})
	}

	sheet, report, err := TexContactSheet(inputs, opts)
	if err != nil {
		return TexContactSheetReport{}, err
	}

	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexContactSheetReport{}, fmt.Errorf("media: mkdir %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, sheet); err != nil {
		return TexContactSheetReport{}, err
	}
	report.OutPath = outPath

	manifestPath := strings.TrimSpace(opts.ManifestPath)
	if manifestPath != "" {
		report.ManifestPath = manifestPath
		if dir := filepath.Dir(manifestPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return TexContactSheetReport{}, fmt.Errorf("media: mkdir %s: %w", dir, err)
			}
		}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return TexContactSheetReport{}, fmt.Errorf("media: marshal manifest: %w", err)
		}
		data = append(data, '\n')
		if err := mediaexr.WriteFile(manifestPath, data); err != nil {
			return TexContactSheetReport{}, err
		}
	}

	return report, nil
}

func tcshResolveOptions(opts TexContactSheetOptions) (tcshResolved, error) {
	if opts.Cols < 0 {
		return tcshResolved{}, fmt.Errorf("media: cols must be >= 0, got %d", opts.Cols)
	}
	if opts.CellWidth < 0 {
		return tcshResolved{}, fmt.Errorf("media: cell-width must be >= 0, got %d", opts.CellWidth)
	}
	if opts.CellHeight < 0 {
		return tcshResolved{}, fmt.Errorf("media: cell-height must be >= 0, got %d", opts.CellHeight)
	}
	if opts.Padding < 0 {
		return tcshResolved{}, fmt.Errorf("media: padding must be >= 0, got %d", opts.Padding)
	}
	if opts.Margin < 0 {
		return tcshResolved{}, fmt.Errorf("media: margin must be >= 0, got %d", opts.Margin)
	}
	align, err := ParseTexContactSheetAlign(opts.Align)
	if err != nil {
		return tcshResolved{}, err
	}
	bgColor, bgRaw, err := ParseTexContactSheetBgColor(opts.BgColor)
	if err != nil {
		return tcshResolved{}, err
	}
	return tcshResolved{
		cols:       opts.Cols,
		cellWidth:  opts.CellWidth,
		cellHeight: opts.CellHeight,
		padding:    opts.Padding,
		margin:     opts.Margin,
		bgColorRaw: bgRaw,
		bgColor:    bgColor,
		align:      align,
		powerOfTwo: opts.PowerOfTwo,
	}, nil
}

func tcshDecodeImage(path string) (image.Image, error) {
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

func tcshNextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func tcshFitAspect(srcW, srcH, boxW, boxH int) (int, int) {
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

func tcshAlignOffset(cellW, cellH, fw, fh int, align string) (int, int) {
	switch align {
	case TexContactSheetAlignTopLeft:
		return 0, 0
	case TexContactSheetAlignBottomCenter:
		return (cellW - fw) / 2, cellH - fh
	default: // center
		return (cellW - fw) / 2, (cellH - fh) / 2
	}
}

func tcshFillNRGBA(dst *image.NRGBA, c color.NRGBA) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	for y := range h {
		rowOff := y * dst.Stride
		for x := range w {
			off := rowOff + x*4
			dst.Pix[off] = c.R
			dst.Pix[off+1] = c.G
			dst.Pix[off+2] = c.B
			dst.Pix[off+3] = c.A
		}
	}
}

func tcshBlitOver(dst, src *image.NRGBA, dstX, dstY int) {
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
			if sa == 0 {
				continue
			}
			da := dst.Pix[dOff+3]
			if sa == 255 || da == 0 {
				dst.Pix[dOff] = src.Pix[sOff]
				dst.Pix[dOff+1] = src.Pix[sOff+1]
				dst.Pix[dOff+2] = src.Pix[sOff+2]
				dst.Pix[dOff+3] = sa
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
			dst.Pix[dOff] = tcshClampU8((float64(src.Pix[sOff])*sAlpha + float64(dst.Pix[dOff])*dAlpha*(1.0-sAlpha)) * invOutA)
			dst.Pix[dOff+1] = tcshClampU8((float64(src.Pix[sOff+1])*sAlpha + float64(dst.Pix[dOff+1])*dAlpha*(1.0-sAlpha)) * invOutA)
			dst.Pix[dOff+2] = tcshClampU8((float64(src.Pix[sOff+2])*sAlpha + float64(dst.Pix[dOff+2])*dAlpha*(1.0-sAlpha)) * invOutA)
			dst.Pix[dOff+3] = tcshClampU8(outA * 255.0)
		}
	}
}

func tcshBilinearResize(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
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
			dst.Pix[dOff] = tcshClampU8(r * invA)
			dst.Pix[dOff+1] = tcshClampU8(g * invA)
			dst.Pix[dOff+2] = tcshClampU8(b * invA)
			dst.Pix[dOff+3] = tcshClampU8(a * 255.0)
		}
	}
	return dst
}

func tcshClampU8(v float64) uint8 {
	r := math.Round(v)
	if r <= 0 {
		return 0
	}
	if r >= 255 {
		return 255
	}
	return uint8(r)
}
