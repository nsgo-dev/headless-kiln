package cardface

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Papers a print sheet takes, in millimetres, portrait.
var Papers = map[string][2]float64{"a4": {210, 297}, "letter": {215.9, 279.4}, "a3": {297, 420}}

// PaperNames lists the papers in order.
func PaperNames() []string {
	names := make([]string, 0, len(Papers))
	for n := range Papers {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Print sheet geometry in millimetres: the margin left around the grid, and the crop marks drawn in it, starting a gap away from the bleed.
const (
	PrintMarginMM   = 10.0
	CropMarkMM      = 5.0
	CropMarkGapMM   = 1.0
	DefaultDPI      = 300
	DefaultBleedMM  = 3.0
	MaxDPI          = 1200
	MaxBleedMM      = 10.0
	DefaultPaper    = "a4"
	defaultMarkLine = 0.25 // points, a hairline
)

// PrintOptions configure Print.
type PrintOptions struct {
	DPI     float64
	BleedMM float64
	Paper   string
}

// PrintSheets are pages of faces and the matching pages of backs, laid out mirrored for long-edge duplex printing.
type PrintSheets struct {
	Faces []*image.NRGBA
	Backs []*image.NRGBA // empty without a back
	// Columns and Rows are the grid of one page, and CardPx the trimmed card in pixels.
	Columns, Rows int
	CardPx        [2]int
	BleedPx       int
}

// ParseMM reads a length in millimetres, or with a unit written after it: 3mm, 0.3cm, 0.125in or 9pt.
func ParseMM(s string) (float64, error) {
	t := strings.TrimSpace(s)
	num := strings.TrimRightFunc(t, unicode.IsLetter)
	unit := strings.ToLower(t[len(num):])
	scale, ok := map[string]float64{"": 1, "mm": 1, "cm": 10, "in": 25.4, "pt": 25.4 / 72}[unit]
	if !ok {
		return 0, fmt.Errorf("%q has unknown unit %q: use mm, cm, in or pt", s, unit)
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a length such as 3mm", s)
	}
	return v * scale, nil
}

// Print lays the faces, drawn again at the print resolution with square corners and extended by the bleed, on pages of paper with crop marks at every trim line, and the backs on pages of their own.
func (res *Result) Print(o PrintOptions) (*PrintSheets, error) {
	r := res.r
	if o.Paper == "" {
		o.Paper = DefaultPaper
	}
	paper, ok := Papers[o.Paper]
	if !ok {
		return nil, fmt.Errorf("unknown paper %q: use %s", o.Paper, strings.Join(PaperNames(), ", "))
	}
	if !(o.DPI >= 72 && o.DPI <= MaxDPI) {
		return nil, fmt.Errorf("dpi must be from 72 to %d, got %g", MaxDPI, o.DPI)
	}
	if !(o.BleedMM >= 0 && o.BleedMM <= MaxBleedMM) {
		return nil, fmt.Errorf("bleed must be from 0 to %gmm, got %gmm", MaxBleedMM, o.BleedMM)
	}
	l := r.l
	ratio := float64(l.Size[0]) / float64(l.Size[1])
	if trim := l.Trim[0] / l.Trim[1]; math.Abs(ratio-trim) > 0.01*trim {
		return nil, fmt.Errorf("the card is %dx%d px but trims to %gx%g mm, another shape; set the layout's trim to the card's proportions", l.Size[0], l.Size[1], l.Trim[0], l.Trim[1])
	}
	px := func(mm float64) int { return int(math.Round(mm / 25.4 * o.DPI)) }
	cw, ch, b := px(l.Trim[0]), px(l.Trim[1]), px(o.BleedMM)
	s := float64(cw) / float64(l.Size[0])
	pw, ph, margin := px(paper[0]), px(paper[1]), px(PrintMarginMM)
	cellW, cellH := cw+2*b, ch+2*b
	cols, rows := (pw-2*margin)/cellW, (ph-2*margin)/cellH
	if cols < 1 || rows < 1 {
		return nil, fmt.Errorf("a %gx%g mm card with %gmm bleed does not fit %s paper", l.Trim[0], l.Trim[1], o.BleedMM, o.Paper)
	}
	out := &PrintSheets{Columns: cols, Rows: rows, CardPx: [2]int{cw, ch}, BleedPx: b}
	x0, y0 := (pw-cols*cellW)/2, (ph-rows*cellH)/2
	perPage := cols * rows

	// fit crops or extends an image of about the card's size to exactly cw by ch, repeating its last row and column, so a rounding pixel of the scaled layout never shows as a gap.
	fit := func(img *image.NRGBA) *image.NRGBA {
		w, h := img.Rect.Dx(), img.Rect.Dy()
		if w == cw && h == ch {
			return img
		}
		dst := image.NewNRGBA(image.Rect(0, 0, cw, ch))
		for y := range ch {
			for x := range cw {
				copy(dst.Pix[dst.PixOffset(x, y):][:4], img.Pix[img.PixOffset(min(x, w-1), min(y, h-1)):][:4])
			}
		}
		return dst
	}
	var back *image.NRGBA
	if l.Back != nil {
		img, _, err := r.back(s, true)
		if err != nil {
			return nil, err
		}
		back = bleed(fit(img), b)
	}
	for start := 0; start < len(r.cards); start += perPage {
		cards := r.cards[start:min(len(r.cards), start+perPage)]
		usedRows := (len(cards) + cols - 1) / cols
		page, backs := newPage(pw, ph), newPage(pw, ph)
		for i, c := range cards {
			img, _, _, err := r.face(c, s, true)
			if err != nil {
				return nil, err
			}
			col, row := i%cols, i/cols
			at := image.Pt(x0+col*cellW, y0+row*cellH)
			draw.Draw(page, image.Rectangle{Min: at, Max: at.Add(image.Pt(cellW, cellH))}, bleed(fit(img), b), image.Point{}, draw.Over)
			if back != nil {
				// Long-edge duplex turns the sheet over left to right, so a card's back is in the mirrored column.
				bat := image.Pt(x0+(cols-1-col)*cellW, y0+row*cellH)
				draw.Draw(backs, image.Rectangle{Min: bat, Max: bat.Add(image.Pt(cellW, cellH))}, back, image.Point{}, draw.Over)
			}
		}
		cropMarks(page, x0, y0, cols, usedRows, cellW, cellH, b, cw, ch, px(CropMarkMM), px(CropMarkGapMM), max(1, int(math.Round(defaultMarkLine/72*o.DPI))))
		out.Faces = append(out.Faces, page)
		if back != nil {
			out.Backs = append(out.Backs, backs)
		}
	}
	return out, nil
}

func newPage(w, h int) *image.NRGBA {
	p := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(p, p.Rect, image.NewUniform(color.NRGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	return p
}

// cropMarks draws a short black line in the margin at every trim line of the grid, outside the bleed, so a cutter can find each card's edge.
func cropMarks(p *image.NRGBA, x0, y0, cols, rows, cellW, cellH, b, cw, ch, length, gap, thick int) {
	black := image.NewUniform(color.NRGBA{0, 0, 0, 255})
	line := func(r image.Rectangle) { draw.Draw(p, r.Intersect(p.Rect), black, image.Point{}, draw.Src) }
	top, bottom := y0, y0+rows*cellH
	left, right := x0, x0+cols*cellW
	for c := range cols {
		for _, x := range []int{x0 + c*cellW + b, x0 + c*cellW + b + cw} {
			line(image.Rect(x-thick/2, top-gap-length, x-thick/2+thick, top-gap))
			line(image.Rect(x-thick/2, bottom+gap, x-thick/2+thick, bottom+gap+length))
		}
	}
	for rw := range rows {
		for _, y := range []int{y0 + rw*cellH + b, y0 + rw*cellH + b + ch} {
			line(image.Rect(left-gap-length, y-thick/2, left-gap, y-thick/2+thick))
			line(image.Rect(right+gap, y-thick/2, right+gap+length, y-thick/2+thick))
		}
	}
}

// WritePNGDPI writes img to path as a PNG whose pHYs chunk records dpi, so printing software lays it out at its true size; the file is written atomically.
func WritePNGDPI(path string, img image.Image, dpi float64) error {
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return err
	}
	data := buf.Bytes()
	// The signature (8 bytes) and the IHDR chunk (25 bytes) come first; pHYs must precede the image data.
	const ihdrEnd = 8 + 25
	if len(data) < ihdrEnd || string(data[12:16]) != "IHDR" {
		return fmt.Errorf("cardface: unexpected PNG layout writing %s", path)
	}
	ppm := uint32(math.Round(dpi / 0.0254))
	chunk := make([]byte, 0, 21)
	chunk = binary.BigEndian.AppendUint32(chunk, 9)
	chunk = append(chunk, "pHYs"...)
	chunk = binary.BigEndian.AppendUint32(chunk, ppm)
	chunk = binary.BigEndian.AppendUint32(chunk, ppm)
	chunk = append(chunk, 1) // unit: metre
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(chunk[4:]))
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
		for _, part := range [][]byte{data[:ihdrEnd], chunk, data[ihdrEnd:]} {
			if _, err := w.Write(part); err != nil {
				return err
			}
		}
		return nil
	})
}
