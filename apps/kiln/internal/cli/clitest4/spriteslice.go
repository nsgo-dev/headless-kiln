package clitest4

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// spritesliceSheet draws two rows of figures on an opaque magenta backdrop, as an image generator delivers a sheet: idle (two frames) and walk (three, the middle one raised as a jump), and returns their rectangles in reading order.
func SpritesliceSheet(t *testing.T, path string) []image.Rectangle {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 120, 70))
	rects := []image.Rectangle{
		image.Rect(4, 4, 20, 30), image.Rect(30, 6, 46, 30),
		image.Rect(4, 40, 22, 66), image.Rect(30, 38, 48, 58), image.Rect(60, 40, 76, 66),
	}
	for y := range 70 {
		for x := range 120 {
			c := color.NRGBA{255, 0, 255, 255}
			for _, r := range rects {
				if image.Pt(x, y).In(r) {
					c = color.NRGBA{30, 160, 60, 255}
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	clitest3.WriteTestNRGBA(t, path, img)
	return rects
}
