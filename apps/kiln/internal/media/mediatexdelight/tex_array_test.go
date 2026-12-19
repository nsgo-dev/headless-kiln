package mediatexdelight

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestTexArrayGrid(t *testing.T) {
	for _, c := range []struct {
		layout     string
		n          int
		cols, rows int
	}{
		{TexArrayLayoutColumns, 5, 5, 1},
		{TexArrayLayoutRows, 5, 1, 5},
		{TexArrayLayoutGrid, 8, 4, 2},
		{TexArrayLayoutGrid, 9, 3, 3},
		{TexArrayLayoutGrid, 7, 7, 1},
		{TexArrayLayoutGrid, 12, 4, 3},
		{TexArrayLayoutGrid, 1, 1, 1},
	} {
		cols, rows, err := TexArrayGrid(c.layout, c.n)
		if err != nil || cols != c.cols || rows != c.rows {
			t.Errorf("TexArrayGrid(%s, %d) = %dx%d, %v; want %dx%d", c.layout, c.n, cols, rows, err, c.cols, c.rows)
		}
	}
	if _, _, err := TexArrayGrid("spiral", 4); err == nil {
		t.Error("unknown layout accepted")
	}
	if _, _, err := TexArrayGrid(TexArrayLayoutGrid, 0); err == nil {
		t.Error("zero layers accepted")
	}
}

// texArrayTestLayers returns n distinct layers of each pixel type, with every byte of every pixel varying.
func texArrayTestLayers(kind string, n, w, h int) []image.Image {
	out := make([]image.Image, n)
	for i := range out {
		r := image.Rect(0, 0, w, h)
		var img image.Image
		var pix []byte
		switch kind {
		case "gray8":
			m := image.NewGray(r)
			img, pix = m, m.Pix
		case "gray16":
			m := image.NewGray16(r)
			img, pix = m, m.Pix
		case "rgba8":
			m := image.NewNRGBA(r)
			img, pix = m, m.Pix
		case "rgba16":
			m := image.NewNRGBA64(r)
			img, pix = m, m.Pix
		}
		for j := range pix {
			pix[j] = uint8(j*31 + i*97 + 7)
		}
		out[i] = img
	}
	return out
}

func TestPackTexArrayRoundTripsEachLayerExactly(t *testing.T) {
	for _, kind := range []string{"gray8", "gray16", "rgba8", "rgba16"} {
		for _, layout := range TexArrayLayouts {
			layers := texArrayTestLayers(kind, 6, 5, 3)
			cols, rows, err := TexArrayGrid(layout, len(layers))
			if err != nil {
				t.Fatal(err)
			}
			sheet, err := PackTexArray(layers, cols, rows)
			if err != nil {
				t.Fatalf("%s %s: %v", kind, layout, err)
			}
			if b := sheet.Bounds(); b.Dx() != 5*cols || b.Dy() != 3*rows {
				t.Fatalf("%s %s: sheet is %v", kind, layout, b)
			}
			var buf bytes.Buffer
			if err := png.Encode(&buf, sheet); err != nil {
				t.Fatal(err)
			}
			back, err := png.Decode(&buf)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range layers {
				got, err := TexArrayLayer(back, cols, rows, i)
				if err != nil {
					t.Fatal(err)
				}
				for y := 0; y < 3; y++ {
					for x := 0; x < 5; x++ {
						g := got.At(got.Bounds().Min.X+x, got.Bounds().Min.Y+y)
						if !sameColor(g, want.At(x, y)) {
							t.Fatalf("%s %s: layer %d pixel (%d,%d) = %v, want %v", kind, layout, i, x, y, g, want.At(x, y))
						}
					}
				}
			}
		}
	}
}

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestPackTexArrayRejectsMismatchedLayers(t *testing.T) {
	small := texArrayTestLayers("rgba8", 1, 4, 4)[0]
	big := texArrayTestLayers("rgba8", 1, 8, 4)[0]
	if _, err := PackTexArray([]image.Image{small, big}, 2, 1); err == nil {
		t.Error("layers of different sizes accepted")
	}
	gray := texArrayTestLayers("gray8", 1, 4, 4)[0]
	if _, err := PackTexArray([]image.Image{small, gray}, 2, 1); err == nil {
		t.Error("layers with different channels accepted")
	}
	if _, err := PackTexArray([]image.Image{small, small, small}, 2, 2); err == nil {
		t.Error("a grid with an empty cell accepted")
	}
}
