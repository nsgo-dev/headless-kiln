package mediasprite

import (
	"flag"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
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
		cell := mediacore.Downsample(shadedDisc(128, 144), 4, nearest)
		mediacore.HardAlpha(cell, cell.Rect)
		for y := range 36 {
			copy(sheet.Pix[sheet.PixOffset(32*i, y):sheet.PixOffset(32*i+32, y)], cell.Pix[cell.PixOffset(0, y):cell.PixOffset(32, y)])
		}
	}
	pal := mediacore.MedianCut(sheet, 5)
	if len(pal) != 5 {
		t.Fatalf("palette %v, want 5 colours", pal)
	}
	left, right := sheet.SubImage(image.Rect(0, 0, 32, 36)).(*image.RGBA), sheet.SubImage(image.Rect(32, 0, 64, 36)).(*image.RGBA)
	mediacore.Quantize(left, pal, false)
	mediacore.Quantize(right, pal, true)
	ink := color.RGBA{R: 0x1d, G: 0x1a, B: 0x2b, A: 255}
	mediacore.Outline(sheet, left.Rect, ink)
	mediacore.Outline(sheet, right.Rect, ink)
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
