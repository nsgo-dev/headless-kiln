package clitests4

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// writeSwordPNG draws a 12x12 pixel-art sword, a diagonal blade with a gold guard and a brown grip ending in a pommel ring, and writes it to path.
func writeSwordPNG(t *testing.T, path string) {
	t.Helper()
	rows := []string{
		"..........ss",
		".........sss",
		"........sss.",
		".......sss..",
		"......sss...",
		".g...sss....",
		".gg.sss.....",
		"..ggss......",
		"...gg.......",
		"..bbbg......",
		"bbb.b.g.....",
		"b.bb........",
	}
	pal := map[byte]color.NRGBA{'s': {205, 212, 224, 255}, 'g': {222, 172, 38, 255}, 'b': {116, 70, 34, 255}}
	img := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y, row := range rows {
		for x := range len(row) {
			if c, ok := pal[row[x]]; ok {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestExtrudeImageGoldens extrudes a sword sprite in both styles and renders each three-quarter on, so the texture mapping, the cutout and the walls hold on every architecture.
func TestExtrudeImageGoldens(t *testing.T) {
	dir := t.TempDir()
	sprite := filepath.Join(dir, "sword.png")
	writeSwordPNG(t, sprite)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"pixel", []string{"-style", "pixel"}},
		{"smooth", []string{"-style", "smooth", "-depth", "0.12", "-bevel", "0.03"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			glb := filepath.Join(dir, tc.name+".glb")
			if code, _, stderr := clitest1.RunCapture(t, append([]string{"extrude", "-image", sprite, "-o", glb}, tc.args...)...); code != clicore.ExitOK {
				t.Fatalf("extrude: exit %d\n%s", code, stderr)
			}
			shot := filepath.Join(dir, tc.name+".png")
			if code, _, stderr := clitest1.RunCapture(t, "render", glb, "-device", "cpu", "-size", "64x36", "-orbit", "35,20", "-o", shot); code != clicore.ExitOK {
				t.Fatalf("render: exit %d\n%s", code, stderr)
			}
			got := clitest3.ReadTestNRGBA(t, shot)
			golden := filepath.Join("testdata", "golden", "extrude-image-"+tc.name+".png")
			if *clitest1.Update {
				if err := gametest.WritePNG(golden, got); err != nil {
					t.Fatal(err)
				}
			}
			gametest.AssertGoldenTolerant(t, golden, got, clitest1.PixelTolerance)
		})
	}
}
