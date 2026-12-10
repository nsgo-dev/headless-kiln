package scene

import (
	"math"
	"runtime"
	"testing"
)

// legacyPresetTexel is evalPresetTexel as it was before presets became layer stacks, kept verbatim so TestPresetStacksMatchLegacy holds the six original presets to it texel for texel.
func legacyPresetTexel(preset ProcTexPreset, u, v, scale float64, seed uint64, baseLin, secLin [3]float64, spec presetSpec) texelSurface {
	switch preset {
	case PresetBrushedMetal:
		px := maxInt(2, int(math.Round(6*scale)))
		py := maxInt(16, int(math.Round(96*scale)))
		streaks := periodicFBMAniso(u, v, px, py, 3, seed^0x1111)
		fine := periodicValueNoiseAniso(u, v, maxInt(4, int(math.Round(12*scale))), maxInt(32, int(math.Round(192*scale))), seed^0x2222)
		anodize := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 2, seed^0x3333)
		pat := 0.58*streaks + 0.27*fine + 0.15*anodize
		col := lerpRGB(scaleRGB(baseLin, 0.88), scaleRGB(baseLin, 1.12), pat)
		rough := lerpF64(spec.roughMin, spec.roughMax, 1.0-0.65*streaks-0.35*fine)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.65*streaks + 0.35*fine,
			detailTone: (pat - 0.5) * 2.0,
		}

	case PresetPaintedMetal:
		peel := periodicFBM(u, v, maxInt(8, int(math.Round(24*scale))), 3, seed^0x4444)
		macro := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 2, seed^0x5555)
		col := lerpRGB(scaleRGB(baseLin, 0.93), scaleRGB(baseLin, 1.07), macro)
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.6*peel+0.4*macro)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.55*peel + 0.15*macro,
			detailTone: (macro - 0.5) * 1.4,
		}

	case PresetLeather:
		cellP := maxInt(6, int(math.Round(18*scale)))
		f1, edge, cellH := periodicVoronoi(u, v, cellP, seed^0x6666)
		// Rounded pebble dome: high in cell interior, sharp crease along Voronoi edges.
		pebble := smoothstep(0.0, 0.22, edge) * (1.0 - 0.35*f1)
		micro := periodicFBM(u, v, maxInt(12, int(math.Round(36*scale))), 3, seed^0x7777)
		macro := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 2, seed^0x8888)
		tone := clampF64(0.55*pebble+0.25*cellH+0.20*macro, 0, 1)
		col := lerpRGB(scaleRGB(baseLin, 0.72), lerpRGB(baseLin, secLin, 0.55), tone)
		rough := lerpF64(spec.roughMin, spec.roughMax, 1.0-0.6*pebble+0.25*(micro-0.5))
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.72*pebble + 0.18*micro + 0.10*macro,
			detailTone: (tone - 0.5) * 2.0,
		}

	case PresetWood:
		// Warped periodic wood rings + fine longitudinal grain fibers.
		warp := periodicFBM(u, v, maxInt(2, int(math.Round(4*scale))), 3, seed^0x9999)
		ringFreq := float64(maxInt(4, int(math.Round(10*scale))))
		// Periodic along both U and V: rings run along V with organic U-warping.
		phase := (u*ringFreq + (warp-0.5)*2.2) * 2.0 * math.Pi
		ring := 0.5 + 0.5*math.Sin(phase)
		ring = math.Pow(ring, 1.6) // sharper dark latewood bands
		fibers := periodicFBMAniso(u, v, maxInt(16, int(math.Round(64*scale))), maxInt(2, int(math.Round(6*scale))), 3, seed^0xaaaa)
		mixVal := clampF64(0.72*ring+0.28*fibers, 0, 1)
		col := lerpRGB(secLin, baseLin, mixVal)
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.65*(1.0-ring)+0.35*fibers)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.55*ring + 0.45*fibers,
			detailTone: (mixVal - 0.5) * 2.0,
		}

	case PresetFabric:
		// Plain basket/twill weave: warp along U, weft along V.
		threads := float64(maxInt(8, int(math.Round(32*scale))))
		gu := u * threads
		gv := v * threads
		iu := int(math.Floor(gu))
		iv := int(math.Floor(gv))
		fu := gu - float64(iu)
		fv := gv - float64(iv)

		warpOver := ((iu + iv) & 1) == 0
		var threadH, threadMix float64
		if warpOver {
			// Warp thread passes over: arched across fu, gentle dip across fv.
			arch := math.Sin(fu * math.Pi)
			cross := 0.35 + 0.65*math.Sin(fv*math.Pi)
			threadH = arch * cross
			threadMix = 0.0
		} else {
			// Weft thread passes over.
			arch := math.Sin(fv * math.Pi)
			cross := 0.35 + 0.65*math.Sin(fu*math.Pi)
			threadH = arch * cross
			threadMix = 1.0
		}
		fuzz := periodicFBM(u, v, maxInt(16, int(math.Round(48*scale))), 3, seed^0xbbbb)
		col := lerpRGB(baseLin, secLin, 0.35*threadMix+0.45*threadH+0.20*fuzz)
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.55*(1.0-threadH)+0.45*fuzz)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     0.80*threadH + 0.20*fuzz,
			detailTone: (threadH - 0.5) * 1.6,
		}

	default: // PresetStone
		fbm := periodicFBM(u, v, maxInt(4, int(math.Round(8*scale))), 5, seed^0xcccc)
		_, crackEdge, cellH := periodicVoronoi(u, v, maxInt(4, int(math.Round(10*scale))), seed^0xdddd)
		pits := periodicFBM(u, v, maxInt(16, int(math.Round(32*scale))), 3, seed^0xeeee)
		crack := 1.0 - smoothstep(0.0, 0.08, crackEdge)
		fleck := smoothstep(0.62, 0.85, cellH*0.5+pits*0.5)
		col := lerpRGB(scaleRGB(baseLin, 0.78), scaleRGB(baseLin, 1.15), fbm)
		col = lerpRGB(col, secLin, fleck*0.45)
		col = scaleRGB(col, 1.0-0.38*crack)
		height := 0.55*fbm + 0.30*pits - 0.35*crack
		rough := lerpF64(spec.roughMin, spec.roughMax, 0.50*(1.0-fbm)+0.30*pits+0.20*crack)
		return texelSurface{
			colorLin:   clampRGB(col),
			roughness:  rough,
			metallic:   spec.metallic,
			height:     height,
			detailTone: (fbm - 0.5) * 2.0,
		}
	}
}

// TestPresetStacksMatchLegacy checks that the six presets which predate the layer stack evaluate to the colour, roughness, metallic, height and detail tone of their original formulas, at scales that reach their period floors and at several seeds: exactly where Go never fuses a multiply and an add, and to 1e-9 where it may, since which products the original formulas fused depended on how the compiler shared them between expressions.
func TestPresetStacksMatchLegacy(t *testing.T) {
	const size = 64
	tol := 1e-9
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "386" {
		tol = 0
	}
	near := func(a, b float64) bool { return math.Abs(a-b) <= tol }
	for _, p := range procTexPresets[:6] {
		spec, err := defaultPresetSpec(p)
		if err != nil {
			t.Fatal(err)
		}
		st, err := presetStack(p, spec)
		if err != nil {
			t.Fatal(err)
		}
		baseLin, secLin := srgbVecToLinear(spec.baseColor), srgbVecToLinear(spec.secondaryColor)
		for _, scale := range []float64{1, 0.125, 0.3, 2.7} {
			for _, seed := range []int64{0, 42, -7} {
				ev := newTexEval(st, size, size, scale, seed)
				sc := ev.scratch()
				mixed := uint64(seed) ^ 0x9e3779b97f4a7c15
				var got texelSurface
				mismatches := 0
				for y := range size {
					v := (float64(y) + 0.5) / size
					for x := range size {
						u := (float64(x) + 0.5) / size
						ev.texel(&ev.full, sc, x, y, u, v, &got)
						want := legacyPresetTexel(p, u, v, scale, mixed, baseLin, secLin, spec)
						if !near(got.colorLin[0], want.colorLin[0]) || !near(got.colorLin[1], want.colorLin[1]) || !near(got.colorLin[2], want.colorLin[2]) || !near(got.roughness, want.roughness) || !near(got.metallic, want.metallic) || !near(got.height, want.height) || !near(got.detailTone, want.detailTone) {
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
