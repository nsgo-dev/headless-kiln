package clitest2

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
)

// writeSheet writes a 480x200 turnaround sheet of three discs of radius 60 px centred at x 80, 240 and 400, y 100, with a row of label specks under each and a lone speck between the first two, on bg (transparent when bg's alpha is 0), and returns its path.
func WriteSheet(t *testing.T, dir string, bg color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 480, 200))
	ink := color.NRGBA{R: 40, G: 40, B: 50, A: 255}
	for y := range 200 {
		for x := range 480 {
			c := bg
			for _, cx := range []float64{80, 240, 400} {
				if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-100) <= 60 {
					c = ink
				}
				// Five 2x2 letters under each figure, inside its columns.
				for k := range 5 {
					lx := int(cx) - 20 + 10*k
					if x >= lx && x < lx+2 && y >= 186 && y < 188 {
						c = ink
					}
				}
			}
			if x == 160 && y == 20 {
				c = ink
			}
			img.SetNRGBA(x, y, c)
		}
	}
	path := filepath.Join(dir, "sheet.png")
	if err := climesh.WritePNGFile(path, img); err != nil {
		t.Fatal(err)
	}
	return path
}
