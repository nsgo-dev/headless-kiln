package cursorset

import (
	"image"
	"image/color"
	"image/draw"
)

// previewGap is the room around each cell of a preview sheet, in pixels.
const previewGap = 8

// Preview is a contact sheet of s at true size: a row per scale and a column per cursor, each on a checkerboard cell framing its image's bounds, with the hotspot marked by a red cross.
func (s *Set) Preview() *image.NRGBA {
	cell := s.Size * s.Scales[len(s.Scales)-1]
	w := previewGap + len(s.Cursors)*(cell+previewGap)
	h := previewGap + len(s.Scales)*(cell+previewGap)
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(sheet, sheet.Rect, image.NewUniform(color.NRGBA{0x5A, 0x60, 0x6B, 0xFF}), image.Point{}, draw.Src)
	light, dark := color.NRGBA{0xF2, 0xF3, 0xF5, 0xFF}, color.NRGBA{0xD4, 0xD8, 0xDE, 0xFF}
	mark := color.NRGBA{0xFF, 0x2D, 0x55, 0xFF}
	for col, c := range s.Cursors {
		for row, k := range s.Scales {
			img := c.Frames[0][row]
			x0 := previewGap + col*(cell+previewGap)
			y0 := previewGap + row*(cell+previewGap)
			r := image.Rect(x0, y0, x0+img.Rect.Dx(), y0+img.Rect.Dy())
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					if ((x-x0)/8+(y-y0)/8)%2 == 0 {
						sheet.SetNRGBA(x, y, light)
					} else {
						sheet.SetNRGBA(x, y, dark)
					}
				}
			}
			draw.Draw(sheet, r, img, img.Rect.Min, draw.Over)
			hot := c.HotspotAt(k).Add(r.Min)
			arm := 2 + k
			for d := -arm; d <= arm; d++ {
				for _, p := range []image.Point{{hot.X + d, hot.Y}, {hot.X, hot.Y + d}} {
					if p.In(r) {
						sheet.SetNRGBA(p.X, p.Y, mark)
					}
				}
			}
		}
	}
	return sheet
}
