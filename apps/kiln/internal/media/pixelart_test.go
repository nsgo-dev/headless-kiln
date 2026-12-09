package media

import (
	"flag"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
)

var update = flag.Bool("update", false, "rewrite the goldens in testdata/golden")

// shadedDisc draws, with integers only, a w x h premultiplied image of a disc shaded from orange at the top left to dark red at the bottom right, on transparent black, with an 8-bit antialiased rim: the kind of cell a 3D render gives the pixel-art passes.
func shadedDisc(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy, r := w/2, h/2, min(w, h)*2/5
	for y := range h {
		for x := range w {
			dx, dy := x-cx, y-cy
			d2 := dx*dx + dy*dy
			if d2 > (r+2)*(r+2) {
				continue
			}
			a := 255
			if d2 > r*r {
				a = 255 * ((r+2)*(r+2) - d2) / ((r+2)*(r+2) - r*r)
			}
			t := 255 * (x + y) / (w + h)
			c := [3]int{255 - t/3, 160 - t/2, 60 - t/5}
			img.SetRGBA(x, y, color.RGBA{R: uint8(c[0] * a / 255), G: uint8(max(c[1], 0) * a / 255), B: uint8(max(c[2], 0) * a / 255), A: uint8(a)})
		}
	}
	return img
}

// TestPixelArtGolden runs the pixel-art passes on two 32x36 cells shrunk from a 4x oversampled disc: area and nearest filtering, hard alpha, a 5-colour median-cut palette shared by both cells, ordered dithering in the second, and a 1px outline. Every step is integer arithmetic, so the golden holds on every architecture.
func TestPixelArtGolden(t *testing.T) {
	sheet := image.NewRGBA(image.Rect(0, 0, 64, 36))
	for i, nearest := range []bool{false, true} {
		cell := Downsample(shadedDisc(128, 144), 4, nearest)
		HardAlpha(cell, cell.Rect)
		for y := range 36 {
			copy(sheet.Pix[sheet.PixOffset(32*i, y):sheet.PixOffset(32*i+32, y)], cell.Pix[cell.PixOffset(0, y):cell.PixOffset(32, y)])
		}
	}
	pal := MedianCut(sheet, 5)
	if len(pal) != 5 {
		t.Fatalf("palette %v, want 5 colours", pal)
	}
	left, right := sheet.SubImage(image.Rect(0, 0, 32, 36)).(*image.RGBA), sheet.SubImage(image.Rect(32, 0, 64, 36)).(*image.RGBA)
	Quantize(left, pal, false)
	Quantize(right, pal, true)
	ink := color.RGBA{R: 0x1d, G: 0x1a, B: 0x2b, A: 255}
	Outline(sheet, left.Rect, ink)
	Outline(sheet, right.Rect, ink)
	for i := 0; i < len(sheet.Pix); i += 4 {
		p := sheet.Pix[i : i+4]
		if p[3] != 0 && p[3] != 255 {
			t.Fatalf("pixel %d alpha %d", i/4, p[3])
		}
		c := color.RGBA{p[0], p[1], p[2], 255}
		if p[3] == 255 && c != ink && !slices.Contains(pal, c) {
			t.Fatalf("pixel %d %v is neither a palette colour nor the outline", i/4, c)
		}
	}
	path := filepath.Join("testdata", "golden", "pixel-art.png")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := gametest.WritePNG(path, sheet); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, sheet, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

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
