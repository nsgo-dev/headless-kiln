package mediacore

import (
	"image"
	"image/color"
	"strconv"
)

// Glyph metrics of the built-in digit font, in font pixels.
const (
	glyphW   = 3
	glyphH   = 5
	glyphGap = 1
)

// digitGlyphs are the digits 0-9 in a 3x5 bitmap font: one row per entry, top to bottom, with bit 2 the left column.
var digitGlyphs = [10][glyphH]uint8{
	{0b111, 0b101, 0b101, 0b101, 0b111}, // 0
	{0b010, 0b110, 0b010, 0b010, 0b111}, // 1
	{0b111, 0b001, 0b111, 0b100, 0b111}, // 2
	{0b111, 0b001, 0b111, 0b001, 0b111}, // 3
	{0b101, 0b101, 0b111, 0b001, 0b001}, // 4
	{0b111, 0b100, 0b111, 0b001, 0b111}, // 5
	{0b111, 0b100, 0b111, 0b101, 0b111}, // 6
	{0b111, 0b001, 0b010, 0b010, 0b010}, // 7
	{0b111, 0b101, 0b111, 0b101, 0b111}, // 8
	{0b111, 0b101, 0b111, 0b001, 0b111}, // 9
}

// numberSize is the size in image pixels of n drawn by drawNumber at scale.
func numberSize(n, scale int) image.Point {
	digits := len(strconv.Itoa(n))
	return image.Pt((digits*glyphW+(digits-1)*glyphGap)*scale, glyphH*scale)
}

// drawNumber draws the non-negative integer n into dst with its top-left corner at at, each font pixel a scale x scale square of c. Pixels outside dst are clipped.
func drawNumber(dst *image.RGBA, at image.Point, n, scale int, c color.RGBA) {
	x := at.X
	for _, d := range strconv.Itoa(n) {
		g := digitGlyphs[d-'0']
		for row := range glyphH {
			for col := range glyphW {
				if g[row]&(1<<(glyphW-1-col)) == 0 {
					continue
				}
				fill(dst, image.Rect(x+col*scale, at.Y+row*scale, x+(col+1)*scale, at.Y+(row+1)*scale), c)
			}
		}
		x += (glyphW + glyphGap) * scale
	}
}

// fill paints r, clipped to dst, with c.
func fill(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(dst.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o := dst.PixOffset(r.Min.X, y)
		for x := 0; x < r.Dx(); x++ {
			dst.Pix[o+4*x], dst.Pix[o+4*x+1], dst.Pix[o+4*x+2], dst.Pix[o+4*x+3] = c.R, c.G, c.B, c.A
		}
	}
}

// upperGlyphs are 3x5 bitmap glyphs for uppercase ASCII letters A-Z and punctuation for view-sheet labels.
var upperGlyphs = map[byte][glyphH]uint8{
	'A': {0b010, 0b101, 0b111, 0b101, 0b101},
	'B': {0b110, 0b101, 0b110, 0b101, 0b110},
	'C': {0b011, 0b100, 0b100, 0b100, 0b011},
	'D': {0b110, 0b101, 0b101, 0b101, 0b110},
	'E': {0b111, 0b100, 0b110, 0b100, 0b111},
	'F': {0b111, 0b100, 0b110, 0b100, 0b100},
	'G': {0b011, 0b100, 0b101, 0b101, 0b011},
	'H': {0b101, 0b101, 0b111, 0b101, 0b101},
	'I': {0b111, 0b010, 0b010, 0b010, 0b111},
	'J': {0b001, 0b001, 0b001, 0b101, 0b010},
	'K': {0b101, 0b101, 0b110, 0b101, 0b101},
	'L': {0b100, 0b100, 0b100, 0b100, 0b111},
	'M': {0b101, 0b111, 0b111, 0b101, 0b101},
	'N': {0b111, 0b101, 0b101, 0b101, 0b101},
	'O': {0b010, 0b101, 0b101, 0b101, 0b010},
	'P': {0b110, 0b101, 0b110, 0b100, 0b100},
	'Q': {0b010, 0b101, 0b101, 0b111, 0b011},
	'R': {0b110, 0b101, 0b110, 0b101, 0b101},
	'S': {0b011, 0b100, 0b010, 0b001, 0b110},
	'T': {0b111, 0b010, 0b010, 0b010, 0b010},
	'U': {0b101, 0b101, 0b101, 0b101, 0b111},
	'V': {0b101, 0b101, 0b101, 0b101, 0b010},
	'W': {0b101, 0b101, 0b111, 0b111, 0b101},
	'X': {0b101, 0b101, 0b010, 0b101, 0b101},
	'Y': {0b101, 0b101, 0b010, 0b010, 0b010},
	'Z': {0b111, 0b001, 0b010, 0b100, 0b111},
	'-': {0b000, 0b000, 0b111, 0b000, 0b000},
	'_': {0b000, 0b000, 0b000, 0b000, 0b111},
	':': {0b000, 0b010, 0b000, 0b010, 0b000},
	'.': {0b000, 0b000, 0b000, 0b000, 0b010},
	'/': {0b001, 0b001, 0b010, 0b100, 0b100},
	'|': {0b010, 0b010, 0b010, 0b010, 0b010},
	'+': {0b000, 0b010, 0b111, 0b010, 0b000},
	'=': {0b000, 0b111, 0b000, 0b111, 0b000},
	'%': {0b101, 0b001, 0b010, 0b100, 0b101},
	' ': {0b000, 0b000, 0b000, 0b000, 0b000},
}

// LabelWidth is the width in pixels DrawLabel gives s at scale, backing pill included.
func LabelWidth(s string, scale int) int {
	if len(s) == 0 || scale <= 0 {
		return 0
	}
	return (len(s)*glyphW+(len(s)-1)*glyphGap)*scale + 2*max(2, scale*2)
}

// DrawLabel draws an uppercase ASCII label s with a dark backing pill at at onto dst.
func DrawLabel(dst *image.RGBA, at image.Point, s string, scale int, fg, bg color.RGBA) {
	if len(s) == 0 || scale <= 0 {
		return
	}
	w := (len(s)*glyphW + (len(s)-1)*glyphGap) * scale
	h := glyphH * scale
	pad := max(2, scale*2)
	fill(dst, image.Rect(at.X, at.Y, at.X+w+2*pad, at.Y+h+2*pad), bg)
	x := at.X + pad
	y := at.Y + pad
	for i := range len(s) {
		ch := s[i]
		if ch >= 'a' && ch <= 'z' {
			ch -= 'a' - 'A'
		}
		var g [glyphH]uint8
		if ch >= '0' && ch <= '9' {
			g = digitGlyphs[ch-'0']
		} else if ug, ok := upperGlyphs[ch]; ok {
			g = ug
		}
		for row := range glyphH {
			for col := range glyphW {
				if g[row]&(1<<(glyphW-1-col)) != 0 {
					fill(dst, image.Rect(x+col*scale, y+row*scale, x+(col+1)*scale, y+(row+1)*scale), fg)
				}
			}
		}
		x += (glyphW + glyphGap) * scale
	}
}

// LabeledSheet tiles imgs into a cols-column grid with a 2 px border and stamps each tile with labels[i] in the top-left corner, at a scale that grows with the tile size.
func LabeledSheet(imgs []*image.RGBA, labels []string, cols int) *image.RGBA {
	if len(imgs) == 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	if cols <= 0 {
		cols = 3
	}
	if cols > len(imgs) {
		cols = len(imgs)
	}
	rows := (len(imgs) + cols - 1) / cols
	tw, th := imgs[0].Bounds().Dx(), imgs[0].Bounds().Dy()
	gap := 2
	outW := cols*tw + (cols-1)*gap
	outH := rows*th + (rows-1)*gap
	dst := image.NewRGBA(image.Rect(0, 0, outW, outH))
	bg := color.RGBA{R: 16, G: 18, B: 24, A: 255}
	fg := color.RGBA{R: 245, G: 247, B: 250, A: 255}
	fill(dst, dst.Rect, bg)
	// Labels grow with the tile so they stay readable on large sheets: 2x at 240x180, 4x at 480x360.
	scale := max(1, min(tw/120, th/90))
	for i, im := range imgs {
		r, c := i/cols, i%cols
		ox := c * (tw + gap)
		oy := r * (th + gap)
		b := im.Bounds()
		for y := range th {
			srcOff := im.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := dst.PixOffset(ox, oy+y)
			copy(dst.Pix[dstOff:dstOff+tw*4], im.Pix[srcOff:srcOff+tw*4])
		}
		if i < len(labels) && labels[i] != "" {
			DrawLabel(dst, image.Pt(ox+4, oy+4), labels[i], scale, fg, color.RGBA{R: 16, G: 18, B: 24, A: 220})
		}
	}
	return dst
}
