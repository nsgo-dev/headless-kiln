package sceneterraingen

import (
	"math"
	"runtime"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// legacyPresetTexel is evalPresetTexel as it was before presets became layer stacks, kept verbatim so TestPresetStacksMatchLegacy holds the original presets that still look as they did to it texel for texel.
func legacyPresetTexel(preset sceneproctex.ProcTexPreset, u, v, scale float64, seed uint64, baseLin, secLin [3]float64, spec sceneproctex.PresetSpec) sceneproctex.TexelSurface {
	switch preset {
	case sceneproctex.PresetBrushedMetal:
		px := sceneproctex.MaxInt(2, int(math.Round(6*scale)))
		py := sceneproctex.MaxInt(16, int(math.Round(96*scale)))
		streaks := sceneproctex.PeriodicFBMAniso(u, v, px, py, 3, seed^0x1111)
		fine := sceneproctex.PeriodicValueNoiseAniso(u, v, sceneproctex.MaxInt(4, int(math.Round(12*scale))), sceneproctex.MaxInt(32, int(math.Round(192*scale))), seed^0x2222)
		anodize := sceneproctex.PeriodicFBM(u, v, sceneproctex.MaxInt(2, int(math.Round(4*scale))), 2, seed^0x3333)
		pat := 0.58*streaks + 0.27*fine + 0.15*anodize
		col := sceneproctex.LerpRGB(sceneproctex.ScaleRGB(baseLin, 0.88), sceneproctex.ScaleRGB(baseLin, 1.12), pat)
		rough := sceneproctex.LerpF64(spec.RoughMin, spec.RoughMax, 1.0-0.65*streaks-0.35*fine)
		return sceneproctex.TexelSurface{
			ColorLin:   sceneproctex.ClampRGB(col),
			Roughness:  rough,
			Metallic:   spec.Metallic,
			Height:     0.65*streaks + 0.35*fine,
			DetailTone: (pat - 0.5) * 2.0,
		}

	case sceneproctex.PresetPaintedMetal:
		peel := sceneproctex.PeriodicFBM(u, v, sceneproctex.MaxInt(8, int(math.Round(24*scale))), 3, seed^0x4444)
		macro := sceneproctex.PeriodicFBM(u, v, sceneproctex.MaxInt(2, int(math.Round(4*scale))), 2, seed^0x5555)
		col := sceneproctex.LerpRGB(sceneproctex.ScaleRGB(baseLin, 0.93), sceneproctex.ScaleRGB(baseLin, 1.07), macro)
		rough := sceneproctex.LerpF64(spec.RoughMin, spec.RoughMax, 0.6*peel+0.4*macro)
		return sceneproctex.TexelSurface{
			ColorLin:   sceneproctex.ClampRGB(col),
			Roughness:  rough,
			Metallic:   spec.Metallic,
			Height:     0.55*peel + 0.15*macro,
			DetailTone: (macro - 0.5) * 1.4,
		}

	case sceneproctex.PresetWood:
		// Warped periodic wood rings + fine longitudinal grain fibers.
		warp := sceneproctex.PeriodicFBM(u, v, sceneproctex.MaxInt(2, int(math.Round(4*scale))), 3, seed^0x9999)
		ringFreq := float64(sceneproctex.MaxInt(4, int(math.Round(10*scale))))
		// Periodic along both U and V: rings run along V with organic U-warping.
		phase := (u*ringFreq + (warp-0.5)*2.2) * 2.0 * math.Pi
		ring := 0.5 + 0.5*math.Sin(phase)
		ring = math.Pow(ring, 1.6) // sharper dark latewood bands
		fibers := sceneproctex.PeriodicFBMAniso(u, v, sceneproctex.MaxInt(16, int(math.Round(64*scale))), sceneproctex.MaxInt(2, int(math.Round(6*scale))), 3, seed^0xaaaa)
		mixVal := scenesculpt.ClampF64(0.72*ring+0.28*fibers, 0, 1)
		col := sceneproctex.LerpRGB(secLin, baseLin, mixVal)
		rough := sceneproctex.LerpF64(spec.RoughMin, spec.RoughMax, 0.65*(1.0-ring)+0.35*fibers)
		return sceneproctex.TexelSurface{
			ColorLin:   sceneproctex.ClampRGB(col),
			Roughness:  rough,
			Metallic:   spec.Metallic,
			Height:     0.55*ring + 0.45*fibers,
			DetailTone: (mixVal - 0.5) * 2.0,
		}

	default: // PresetStone
		fbm := sceneproctex.PeriodicFBM(u, v, sceneproctex.MaxInt(4, int(math.Round(8*scale))), 5, seed^0xcccc)
		_, crackEdge, cellH := sceneproctex.PeriodicVoronoi(u, v, sceneproctex.MaxInt(4, int(math.Round(10*scale))), seed^0xdddd)
		pits := sceneproctex.PeriodicFBM(u, v, sceneproctex.MaxInt(16, int(math.Round(32*scale))), 3, seed^0xeeee)
		crack := 1.0 - sceneproctex.Smoothstep(0.0, 0.08, crackEdge)
		fleck := sceneproctex.Smoothstep(0.62, 0.85, cellH*0.5+pits*0.5)
		col := sceneproctex.LerpRGB(sceneproctex.ScaleRGB(baseLin, 0.78), sceneproctex.ScaleRGB(baseLin, 1.15), fbm)
		col = sceneproctex.LerpRGB(col, secLin, fleck*0.45)
		col = sceneproctex.ScaleRGB(col, 1.0-0.38*crack)
		height := 0.55*fbm + 0.30*pits - 0.35*crack
		rough := sceneproctex.LerpF64(spec.RoughMin, spec.RoughMax, 0.50*(1.0-fbm)+0.30*pits+0.20*crack)
		return sceneproctex.TexelSurface{
			ColorLin:   sceneproctex.ClampRGB(col),
			Roughness:  rough,
			Metallic:   spec.Metallic,
			Height:     height,
			DetailTone: (fbm - 0.5) * 2.0,
		}
	}
}

// TestPresetStacksMatchLegacy checks that the presets which predate the layer stack and have not been redrawn since evaluate to the colour, roughness, metallic, height and detail tone of their original formulas, at scales that reach their period floors and at several seeds: exactly where Go never fuses a multiply and an add, and to 1e-9 where it may, since which products the original formulas fused depended on how the compiler shared them between expressions.
func TestPresetStacksMatchLegacy(t *testing.T) {
	const size = 64
	tol := 1e-9
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "386" {
		tol = 0
	}
	near := func(a, b float64) bool { return math.Abs(a-b) <= tol }
	for _, p := range []sceneproctex.ProcTexPreset{sceneproctex.PresetBrushedMetal, sceneproctex.PresetPaintedMetal, sceneproctex.PresetWood, sceneproctex.PresetStone} {
		spec, err := sceneproctex.DefaultPresetSpec(p)
		if err != nil {
			t.Fatal(err)
		}
		st, err := sceneassembly.PresetStack(p, spec)
		if err != nil {
			t.Fatal(err)
		}
		baseLin, secLin := sceneproctex.SrgbVecToLinear(spec.BaseColor), sceneproctex.SrgbVecToLinear(spec.SecondaryColor)
		for _, scale := range []float64{1, 0.125, 0.3, 2.7} {
			for _, seed := range []int64{0, 42, -7} {
				ev := newTexEval(st, size, size, scale, seed)
				sc := ev.scratch()
				mixed := uint64(seed) ^ 0x9e3779b97f4a7c15
				var got sceneproctex.TexelSurface
				mismatches := 0
				for y := range size {
					v := (float64(y) + 0.5) / size
					for x := range size {
						u := (float64(x) + 0.5) / size
						ev.texel(&ev.full, sc, x, y, u, v, &got)
						want := legacyPresetTexel(p, u, v, scale, mixed, baseLin, secLin, spec)
						if !near(got.ColorLin[0], want.ColorLin[0]) || !near(got.ColorLin[1], want.ColorLin[1]) || !near(got.ColorLin[2], want.ColorLin[2]) || !near(got.Roughness, want.Roughness) || !near(got.Metallic, want.Metallic) || !near(got.Height, want.Height) || !near(got.DetailTone, want.DetailTone) {
							if mismatches == 0 {
								t.Errorf("%s scale %v seed %d texel (%d,%d): got %+v, want %+v", p, scale, seed, x, y, got, want)
							}
							mismatches++
						}
					}
				}
				if mismatches > 0 {
					t.Errorf("%s scale %v seed %d: %d of %d texels differ", p, scale, seed, mismatches, size*size)
				}
			}
		}
	}
}
