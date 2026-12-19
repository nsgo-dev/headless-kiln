package clitest4

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitest3"
)

func DecodeExportPNG(t *testing.T, path string) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(clitest3.ReadFile(t, path)))
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}
