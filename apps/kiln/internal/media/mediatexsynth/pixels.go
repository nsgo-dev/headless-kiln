package mediatexsynth

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg" // decode JPEG samples
	_ "image/png"  // decode PNG samples
	"os"
)

// pixels is an image as 16-bit non-premultiplied RGBA, four values per pixel, so 8- and 16-bit maps copy through quilting unchanged.
type pixels struct {
	w, h int
	pix  []uint16
	// deep says the source had more than 8 bits per channel, so it is written back as a 16-bit PNG.
	deep bool
}

func toPixels(img image.Image) pixels {
	b := img.Bounds()
	p := pixels{w: b.Dx(), h: b.Dy(), pix: make([]uint16, b.Dx()*b.Dy()*4)}
	switch src := img.(type) {
	case *image.NRGBA:
		for y := range p.h {
			row := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):]
			for x := range p.w * 4 {
				p.pix[(y*p.w)*4+x] = uint16(row[x]) * 257
			}
		}
		return p
	case *image.NRGBA64, *image.RGBA64, *image.Gray16:
		p.deep = true
	}
	for y := range p.h {
		for x := range p.w {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
			i := (y*p.w + x) * 4
			p.pix[i], p.pix[i+1], p.pix[i+2], p.pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
	return p
}

func newPixels(w, h int, deep bool) pixels {
	return pixels{w: w, h: h, pix: make([]uint16, w*h*4), deep: deep}
}

// image returns p as an 8-bit NRGBA image, or a 16-bit NRGBA64 one when p is deep.
func (p pixels) image() image.Image {
	if p.deep {
		img := image.NewNRGBA64(image.Rect(0, 0, p.w, p.h))
		for i, v := range p.pix {
			img.Pix[2*i], img.Pix[2*i+1] = uint8(v>>8), uint8(v)
		}
		return img
	}
	img := image.NewNRGBA(image.Rect(0, 0, p.w, p.h))
	for i, v := range p.pix {
		img.Pix[i] = uint8(v >> 8)
	}
	return img
}

// rgb returns the colour of pixel (x, y) in [0, 1].
func (p pixels) rgb(x, y int) [3]float64 {
	i := (y*p.w + x) * 4
	return [3]float64{float64(p.pix[i]) / 65535, float64(p.pix[i+1]) / 65535, float64(p.pix[i+2]) / 65535}
}

// decodeFile reads the image at path.
func decodeFile(path string) (image.Image, error) {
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
