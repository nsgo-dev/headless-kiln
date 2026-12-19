package clitest3

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func WriteTestNRGBA(t *testing.T, path string, img *image.NRGBA) {
	t.Helper()
	clikittest.WriteNRGBA(t, path, img)
}

func ReadTestNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	return clikittest.ReadNRGBA(t, path)
}

func SolidNRGBA(w, h int, c color.NRGBA) *image.NRGBA { return clikittest.SolidNRGBA(w, h, c) }
