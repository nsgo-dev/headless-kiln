package mediacore

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestMedianCutDeterministic checks that the palette depends only on the pixels: the same colours in another order give the same palette, a palette larger than the colours present stops at those colours, and it is sorted darkest first.
func TestMedianCutDeterministic(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 4, 1))
	cols := []color.RGBA{{200, 10, 10, 255}, {10, 200, 10, 255}, {10, 10, 200, 255}, {0, 0, 0, 0}}
	for i, c := range cols {
		a.SetRGBA(i, 0, c)
	}
	b := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for i, c := range []color.RGBA{cols[2], cols[3], cols[0], cols[1]} {
		b.SetRGBA(i, 0, c)
	}
	pa, pb := MedianCut(a, 8), MedianCut(b, 8)
	if !slices.Equal(pa, pb) || len(pa) != 3 {
		t.Fatalf("palettes %v and %v, want the same 3 colours", pa, pb)
	}
	if pa[0] != cols[2] || pa[2] != cols[1] {
		t.Errorf("palette %v, want blue, red, green (darkest first)", pa)
	}
	if two := MedianCut(a, 2); len(two) != 2 {
		t.Errorf("2-colour palette %v", two)
	}
}

// TestDownsampleHardAlpha checks the two filters and the alpha threshold on a 2x2 block: area averages it, nearest takes its centre pixel (the bottom right one), and hard alpha un-premultiplies at alpha 128 and clears below it.
func TestDownsampleHardAlpha(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	src.SetRGBA(0, 0, color.RGBA{0, 0, 0, 0})
	src.SetRGBA(1, 0, color.RGBA{0, 0, 0, 0})
	src.SetRGBA(0, 1, color.RGBA{100, 0, 0, 255})
	src.SetRGBA(1, 1, color.RGBA{100, 0, 0, 255})
	area := Downsample(src, 2, false)
	if got := area.RGBAAt(0, 0); got != (color.RGBA{50, 0, 0, 128}) {
		t.Fatalf("area = %v", got)
	}
	if got := Downsample(src, 2, true).RGBAAt(0, 0); got != (color.RGBA{100, 0, 0, 255}) {
		t.Errorf("nearest = %v", got)
	}
	HardAlpha(area, area.Rect)
	if got := area.RGBAAt(0, 0); got != (color.RGBA{100, 0, 0, 255}) {
		t.Errorf("hard alpha at 128 = %v, want the un-premultiplied colour, opaque", got)
	}
	low := image.NewRGBA(image.Rect(0, 0, 1, 1))
	low.SetRGBA(0, 0, color.RGBA{40, 40, 40, 127})
	HardAlpha(low, low.Rect)
	if got := low.RGBAAt(0, 0); got != (color.RGBA{}) {
		t.Errorf("hard alpha at 127 = %v, want transparent", got)
	}
}

// TestOutlineStaysInCell checks that the outline goes on the four neighbours of an opaque pixel and not across the cell's edge.
func TestOutlineStaysInCell(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 6, 3))
	img.SetRGBA(2, 1, color.RGBA{255, 255, 255, 255})
	ink := color.RGBA{9, 9, 9, 255}
	Outline(img, image.Rect(0, 0, 3, 3), ink)
	for _, p := range []image.Point{{1, 1}, {2, 0}, {2, 2}} {
		if img.RGBAAt(p.X, p.Y) != ink {
			t.Errorf("%v = %v, want the outline", p, img.RGBAAt(p.X, p.Y))
		}
	}
	for _, p := range []image.Point{{3, 1}, {1, 0}, {0, 1}} {
		if img.RGBAAt(p.X, p.Y).A != 0 {
			t.Errorf("%v = %v, want it left transparent", p, img.RGBAAt(p.X, p.Y))
		}
	}
}

// TestReadPalette reads a .hex palette and refuses a malformed line.
func TestReadPalette(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "p.hex")
	if err := os.WriteFile(good, []byte("#000000\n\nff8000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pal, err := ReadPalette(good)
	if err != nil || len(pal) != 2 || pal[1] != (color.RGBA{255, 128, 0, 255}) {
		t.Fatalf("ReadPalette = %v, %v", pal, err)
	}
	bad := filepath.Join(dir, "q.hex")
	if err := os.WriteFile(bad, []byte("ff80\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPalette(bad); err == nil {
		t.Error("a 4-digit colour was accepted")
	}
}
