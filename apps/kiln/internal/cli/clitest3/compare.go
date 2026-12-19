package clitest3

import (
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// writeDiscReference writes a w x h PNG of black discs on white, pixel (px, py) being world (wx, wy) = ((px+0.5-ax)*mpp, (ay-py-0.5)*mpp) in the front view, and returns its path.
func WriteDiscReference(t *testing.T, dir, name string, w, h int, ax, ay, mpp float64, discs ...clitest1.Disc) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			wx, wy := (float64(x)+0.5-ax)*mpp, (ay-float64(y)-0.5)*mpp
			c := color.RGBA{R: 255, G: 255, B: 255, A: 255}
			for _, d := range discs {
				if math.Hypot(wx-d.X, wy-d.Y) <= d.R {
					c = color.RGBA{R: 30, G: 30, B: 40, A: 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	path := filepath.Join(dir, name)
	if err := climesh.WritePNGFile(path, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func RunCompare(t *testing.T, args ...string) (int, clibakemaps.CompareResult, string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunApp(t, nil, append(append([]string{"compare"}, args...), "-json")...)
	var doc clibakemaps.CompareResult
	clitest1.DecodeOne(t, stdout, &doc)
	return code, doc, stderr
}
