package mediacore

import (
	"image"
	"image/color"
)

// DrawGuides draws Blender-style composition guides onto dst (*image.RGBA or *image.RGBA64):
// rule-of-thirds lines, center crosshair, and 90% action-safe / 80% title-safe corner marks.
func DrawGuides(dst image.Image) {
	DrawGuidesWith(dst, DefaultGuideOptions())
}

// DrawStamp burns a metadata strip with text along the bottom of dst (*image.RGBA or *image.RGBA64), like Blender's Metadata Burn-In.
func DrawStamp(dst image.Image, text string) {
	if dst == nil || text == "" {
		return
	}
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 10 {
		return
	}
	scale := 1
	if w >= 640 && h >= 360 {
		scale = 2
	}
	padY := max(2, scale*2)
	barH := glyphH*scale + 2*padY
	if barH >= h {
		return
	}
	y0 := h - barH
	switch im := dst.(type) {
	case *image.RGBA:
		fill(im, image.Rect(b.Min.X, b.Min.Y+y0, b.Max.X, b.Max.Y), color.RGBA{R: 12, G: 14, B: 18, A: 255})
		DrawLabel(im, image.Pt(b.Min.X+2, b.Min.Y+y0), text, scale, color.RGBA{R: 240, G: 244, B: 248, A: 255}, color.RGBA{R: 12, G: 14, B: 18, A: 255})
	case *image.RGBA64:
		// Render stamp strip into an 8-bit band and copy scaled to 16-bit.
		band := image.NewRGBA(image.Rect(0, 0, w, barH))
		fill(band, band.Rect, color.RGBA{R: 12, G: 14, B: 18, A: 255})
		DrawLabel(band, image.Pt(2, 0), text, scale, color.RGBA{R: 240, G: 244, B: 248, A: 255}, color.RGBA{R: 12, G: 14, B: 18, A: 255})
		for y := range barH {
			for x := range w {
				c := band.RGBAAt(x, y)
				im.SetRGBA64(b.Min.X+x, b.Min.Y+y0+y, color.RGBA64{
					R: uint16(c.R) * 257,
					G: uint16(c.G) * 257,
					B: uint16(c.B) * 257,
					A: 65535,
				})
			}
		}
	}
}
