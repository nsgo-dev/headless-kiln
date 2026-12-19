package clitest3

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func WriteTestSpritePNG(t *testing.T, path string, w, h, padL, padT, innerW, innerH int, col color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := padT; y < padT+innerH; y++ {
		for x := padL; x < padL+innerW; x++ {
			img.SetNRGBA(x, y, col)
		}
	}
	if err := mediaexr.WritePNG(path, img); err != nil {
		t.Fatalf("write test sprite %s: %v", path, err)
	}
}
