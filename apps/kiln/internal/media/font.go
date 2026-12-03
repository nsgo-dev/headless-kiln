package media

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
