package clitest4

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// writeTexturedBoxScene writes a box whose material maps a 64x48 colour ramp and a 64x48 normal map whose columns tilt 45 degrees left and right in turn, so a resize that averages them shortens the normals to about 0.71.
func WriteTexturedBoxScene(t *testing.T, dir string) string {
	t.Helper()
	albedo := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	normal := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for y := range 48 {
		for x := range 64 {
			albedo.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 5), B: 120, A: 255})
			r := uint8(218)
			if x%2 == 1 {
				r = 38
			}
			normal.SetNRGBA(x, y, color.NRGBA{R: r, G: 128, B: 218, A: 255})
		}
	}
	for name, im := range map[string]image.Image{"albedo.png": albedo, "normal.png": normal} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, im); err != nil {
			t.Fatal(err)
		}
		clitest2.WriteFile(t, filepath.Join(dir, name), buf.String())
	}
	clitest2.WriteFile(t, filepath.Join(dir, "box.material.yaml"), "type: material\nversion: 1\ntexture: albedo.png\nnormalMap:\n  texture: normal.png\n")
	scenePath := filepath.Join(dir, "box.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Box
layers:
  - name: main
    objects:
      - id: sun
        rotX: -0.8
        light:
          kind: directional
      - id: box
        mesh: box
        material: box.material.yaml
`)
	return scenePath
}
