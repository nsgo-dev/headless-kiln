package sceneterraingen

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// TestNonSquareTextureTiles checks a wide texture keeps its size and wraps seamlessly on both axes.
func TestNonSquareTextureTiles(t *testing.T) {
	for _, p := range []sceneproctex.ProcTexPreset{sceneproctex.PresetBrick, sceneproctex.PresetStone, sceneproctex.PresetFabric} {
		res, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Preset: p, Size: 256, Height: 64, Seed: 2})
		if err != nil {
			t.Fatal(err)
		}
		if b := res.BaseColor.Bounds(); res.Width != 256 || res.Height != 64 || b.Dx() != 256 || b.Dy() != 64 || res.HeightMap.Bounds() != b {
			t.Fatalf("%s: got %dx%d maps of %v", p, res.Width, res.Height, b)
		}
		img := res.HeightMap
		at := func(x, y int) float64 { return float64(img.Gray16At(x, y).Y) }
		var inner, seamX, seamY float64
		for y := range 64 {
			for x := range 255 {
				inner += math.Abs(at(x, y) - at(x+1, y))
			}
			seamX += math.Abs(at(255, y) - at(0, y))
		}
		for x := range 256 {
			seamY += math.Abs(at(x, 63) - at(x, 0))
		}
		inner /= 255 * 64
		seamX /= 64
		seamY /= 256
		if seamX > 3*inner || seamY > 3*inner {
			t.Errorf("%s: wrap steps %.0f across and %.0f down against %.0f inside", p, seamX, seamY, inner)
		}
	}
}
