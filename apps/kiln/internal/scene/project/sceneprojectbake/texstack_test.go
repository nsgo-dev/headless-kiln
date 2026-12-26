package sceneprojectbake

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// TestTexturePresetGolden holds a 12x12 crop of every preset's base colour, ORM and height in goldens of at most 60x36: five presets a row and three rows a golden, the maps stacked below each other per row of presets.
func TestTexturePresetGolden(t *testing.T) {
	presets := sceneproctex.ProcTexPresets()
	const most = 15
	texturePresetGolden(t, "texture-presets.png", presets[:most])
	texturePresetGolden(t, "texture-presets-2.png", presets[most:])
}

func texturePresetGolden(t *testing.T, name string, presets []string) {
	t.Helper()
	sheet := image.NewNRGBA(image.Rect(0, 0, 60, (len(presets)+4)/5*12))
	for i, p := range presets {
		res, err := sceneterraingen.SynthesizeProcTex(sceneassembly.ProcTexOptions{Preset: sceneproctex.ProcTexPreset(p), Size: 64, Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		col, row := i%5, i/5
		for y := range 12 {
			for x := range 12 {
				sx, sy := x*5, y*5
				var c color.NRGBA
				switch {
				case x < 6:
					c = res.BaseColor.NRGBAAt(sx, sy)
				case y < 6:
					c = res.ORM.NRGBAAt(sx, sy)
				default:
					g := res.HeightMap.Gray16At(sx, sy).Y >> 8
					c = color.NRGBA{uint8(g), uint8(g), uint8(g), 255}
				}
				sheet.SetNRGBA(col*12+x, row*12+y, c)
			}
		}
	}
	path := filepath.Join("testdata", "golden", name)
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
