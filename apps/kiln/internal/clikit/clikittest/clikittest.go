// Package clikittest holds the test helpers that the tests of package cli and of the command packages under internal share.
package clikittest

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// WriteNRGBA writes img to path as a PNG, failing t on error.
func WriteNRGBA(t *testing.T, path string, img *image.NRGBA) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

// ReadNRGBA reads the PNG at path as an NRGBA image, failing t on error.
func ReadNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

// SolidNRGBA returns a w by h image filled with c.
func SolidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// Sprite returns a w by h image of an off-centre disc of many colours on a transparent margin, for tests of sprite tools: its edge fades over a few pixels when soft and is hard otherwise, and two pixels of the margin have alpha 1 and 2 when soft. It is integer arithmetic only, so every architecture builds the same one.
func Sprite(w, h int, soft bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy, r := w*9/20, h*11/20, min(w, h)*3/10
	for y := range h {
		for x := range w {
			d := r*r - (x-cx)*(x-cx) - (y-cy)*(y-cy)
			a := min(max(128+d*8, 0), 255)
			if !soft {
				if a < 128 {
					continue
				}
				a = 255
			}
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(40 + y*5), B: uint8(x*y + 90), A: uint8(a)})
		}
	}
	if soft {
		img.SetNRGBA(1, 2, color.NRGBA{R: 200, A: 1})
		img.SetNRGBA(w-2, h-2, color.NRGBA{G: 200, A: 2})
	}
	return img
}

// Hash returns a hash of the sizes and visible pixels of imgs, in order: the colour of a pixel with alpha 0 does not count. Tests hold it to say that a command still draws what another one drew before it was merged.
func Hash(imgs ...*image.NRGBA) string {
	h := fnv.New64a()
	for _, img := range imgs {
		b := img.Bounds()
		fmt.Fprintf(h, "%dx%d;", b.Dx(), b.Dy())
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := img.NRGBAAt(x, y)
				if c.A == 0 {
					c = color.NRGBA{}
				}
				h.Write([]byte{c.R, c.G, c.B, c.A})
			}
		}
	}
	return fmt.Sprintf("%016x", h.Sum64())
}
