package media

import (
	"image"
	"image/color"
)

// DrawGuides draws Blender-style composition guides onto dst (*image.RGBA or *image.RGBA64):
// rule-of-thirds lines, center crosshair, and 90% action-safe / 80% title-safe corner marks.
func DrawGuides(dst image.Image) {
	if dst == nil {
		return
	}
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return
	}
	blendPx := func(x, y int, c color.RGBA, alpha uint32) {
		if x < 0 || x >= w || y < 0 || y >= h {
			return
		}
		inv := 255 - alpha
		switch im := dst.(type) {
		case *image.RGBA:
			off := im.PixOffset(b.Min.X+x, b.Min.Y+y)
			im.Pix[off+0] = uint8((uint32(im.Pix[off+0])*inv + uint32(c.R)*alpha + 127) / 255)
			im.Pix[off+1] = uint8((uint32(im.Pix[off+1])*inv + uint32(c.G)*alpha + 127) / 255)
			im.Pix[off+2] = uint8((uint32(im.Pix[off+2])*inv + uint32(c.B)*alpha + 127) / 255)
		case *image.RGBA64:
			off := im.PixOffset(b.Min.X+x, b.Min.Y+y)
			for ch, cv := range [3]uint8{c.R, c.G, c.B} {
				old := uint32(im.Pix[off+2*ch])<<8 | uint32(im.Pix[off+2*ch+1])
				nv := (old*inv + uint32(cv)*257*alpha + 127) / 255
				im.Pix[off+2*ch] = uint8(nv >> 8)
				im.Pix[off+2*ch+1] = uint8(nv)
			}
		}
	}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	yellow := color.RGBA{R: 255, G: 225, B: 80, A: 255}

	// Rule-of-thirds lines.
	for _, x := range []int{w / 3, (2 * w) / 3} {
		for y := range h {
			blendPx(x, y, white, 110)
		}
	}
	for _, y := range []int{h / 3, (2 * h) / 3} {
		for x := range w {
			blendPx(x, y, white, 110)
		}
	}

	// Center crosshair.
	cx, cy := w/2, h/2
	arm := max(3, min(w, h)/24)
	for dx := -arm; dx <= arm; dx++ {
		blendPx(cx+dx, cy, yellow, 200)
	}
	for dy := -arm; dy <= arm; dy++ {
		blendPx(cx, cy+dy, yellow, 200)
	}

	// Action-safe (5% inset) and title-safe (10% inset) dashed borders.
	drawSafe := func(insetFrac float64, alpha uint32) {
		ix := max(1, int(float64(w)*insetFrac))
		iy := max(1, int(float64(h)*insetFrac))
		x0, x1 := ix, w-1-ix
		y0, y1 := iy, h-1-iy
		if x1 <= x0 || y1 <= y0 {
			return
		}
		for x := x0; x <= x1; x++ {
			if (x/3)%2 == 0 {
				blendPx(x, y0, white, alpha)
				blendPx(x, y1, white, alpha)
			}
		}
		for y := y0; y <= y1; y++ {
			if (y/3)%2 == 0 {
				blendPx(x0, y, white, alpha)
				blendPx(x1, y, white, alpha)
			}
		}
	}
	drawSafe(0.05, 115)
	drawSafe(0.10, 90)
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
