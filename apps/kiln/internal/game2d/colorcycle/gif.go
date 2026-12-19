package colorcycle

import (
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
)

// GIFPalette returns pal as a GIF stores it: colours at least half opaque become opaque, and the rest become the transparent colour.
func GIFPalette(pal []color.NRGBA) color.Palette {
	out := make(color.Palette, len(pal))
	for i, c := range pal {
		if c.A < 128 {
			out[i] = color.RGBA{}
		} else {
			out[i] = color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
		}
	}
	return out
}

// EncodeGIF writes frames 0..n-1 of img under c to w as a GIF looping forever. Every frame keeps img's palette indices and carries its own palette, so the file holds the picture once per frame and no colour is approximated. Each frame lasts round(100/FPS) hundredths of a second, at least 2, since viewers slow shorter delays down. A GIF has one transparent colour, so every palette colour less than half opaque shows as transparent.
func EncodeGIF(w io.Writer, img *image.Paletted, c Cycle, n int) error {
	if n < 1 {
		return errors.New("colorcycle: a GIF needs at least one frame")
	}
	b := img.Rect
	delay := max(2, (100+c.FPS/2)/c.FPS)
	g := &gif.GIF{LoopCount: 0, Config: image.Config{Width: b.Dx(), Height: b.Dy()}}
	for i := range n {
		pal := GIFPalette(c.PaletteAt(i))
		// Indices whose colour is transparent all point at the first transparent entry, the one GIF marks.
		clear := -1
		for j, col := range pal {
			if col.(color.RGBA).A == 0 {
				clear = j
				break
			}
		}
		frame := image.NewPaletted(image.Rect(0, 0, b.Dx(), b.Dy()), pal)
		for y := range b.Dy() {
			copy(frame.Pix[y*frame.Stride:][:b.Dx()], img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):][:b.Dx()])
		}
		disposal := byte(gif.DisposalNone)
		if clear >= 0 {
			disposal = gif.DisposalBackground
			for k, j := range frame.Pix {
				if int(j) < len(pal) && pal[j].(color.RGBA).A == 0 {
					frame.Pix[k] = uint8(clear)
				}
			}
		}
		if i == 0 {
			g.Config.ColorModel = pal
		}
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, delay)
		g.Disposal = append(g.Disposal, disposal)
	}
	return gif.EncodeAll(w, g)
}
