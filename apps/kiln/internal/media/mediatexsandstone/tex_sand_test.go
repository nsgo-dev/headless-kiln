package mediatexsandstone

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSandModesAndSeamlessTiling(t *testing.T) {
	modes := []TexSandMode{TexSandRipples, TexSandBeach, TexSandCrackedMud, TexSandGravel}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSandOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 8

			img, rep, err := GenerateTexSand(opts)
			if err != nil {
				t.Fatalf("GenerateTexSand(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexSandPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 8 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.98 {
				t.Fatalf("expected non-degenerate meanLuminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tsndSeamMAE(img)
			if hDiff > 0.14 || vDiff > 0.14 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Compare seam MAE against interior adjacent column MAE.
			interiorH := 0.0
			for y := range 128 {
				oA := y*img.Stride + 63*4
				oB := y*img.Stride + 64*4
				interiorH += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
				interiorH += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
				interiorH += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
			}
			interiorH /= 3.0 * 255.0 * 128.0
			if hDiff > interiorH*3.0+0.025 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}

			interiorV := 0.0
			rowA := 63 * img.Stride
			rowB := 64 * img.Stride
			for x := range 128 {
				oA := rowA + x*4
				oB := rowB + x*4
				interiorV += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
				interiorV += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
				interiorV += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
			}
			interiorV /= 3.0 * 255.0 * 128.0
			if vDiff > interiorV*3.0+0.025 {
				t.Fatalf("%s vertical seam discontinuity: edge=%f interior=%f", mode, vDiff, interiorV)
			}
		})
	}
}

func TestTexSandPresetsDistinctPalettes(t *testing.T) {
	presets := []TexSandPreset{
		TexSandPresetSahara,
		TexSandPresetRedMars,
		TexSandPresetWhiteCoral,
		TexSandPresetBlackVolcanic,
		TexSandPresetDryClay,
		TexSandPresetRiverPebble,
	}

	lumByPreset := make(map[TexSandPreset]float64, len(presets))
	pixByPreset := make(map[TexSandPreset][]byte, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexSandOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Preset = preset

			img, rep, err := GenerateTexSand(opts)
			if err != nil {
				t.Fatalf("GenerateTexSand(%s): %v", preset, err)
			}
			if rep.Preset != string(preset) {
				t.Fatalf("expected preset %s, got %s", preset, rep.Preset)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s seamless edge diff too high: %f", preset, rep.SeamlessEdgeDiff)
			}
			lumByPreset[preset] = rep.MeanLuminance
			pixByPreset[preset] = img.Pix
		})
	}

	// White coral should be substantially brighter than black volcanic basalt sand.
	if lumByPreset[TexSandPresetWhiteCoral] <= lumByPreset[TexSandPresetBlackVolcanic]+0.45 {
		t.Fatalf("expected white-coral much brighter than black-volcanic: white=%f black=%f",
			lumByPreset[TexSandPresetWhiteCoral], lumByPreset[TexSandPresetBlackVolcanic])
	}

	// Every pair of presets must yield distinct pixel buffers.
	for i := range presets {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(pixByPreset[presets[i]], pixByPreset[presets[j]]) {
				t.Fatalf("presets %s and %s produced identical images", presets[i], presets[j])
			}
		}
	}
}

func TestTexSandHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexSandMode{TexSandRipples, TexSandBeach, TexSandCrackedMud, TexSandGravel}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSandOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexSand(opts)
			if err != nil {
				t.Fatalf("GenerateTexSand(%s, heightMap): %v", mode, err)
			}
			if !rep.HeightMap {
				t.Fatalf("expected HeightMap=true in report")
			}

			var minV uint8 = 255
			var maxV uint8 = 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s heightmap pixel not grayscale: rgb=(%d,%d,%d)", mode, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s heightmap alpha expected 255, got %d", mode, a)
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			if int(maxV)-int(minV) < 90 {
				t.Fatalf("%s heightmap expected broad dynamic range, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.20 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Verify exact mathematical periodicity at tile boundaries: f(u+1, v) == f(u, v) and f(u, v+1) == f(u, v).
			p, err := tsndResolve(opts)
			if err != nil {
				t.Fatalf("tsndResolve: %v", err)
			}
			eval := func(u, v float64) ([3]float64, float64) {
				switch p.mode {
				case TexSandBeach:
					return tsndEvalBeach(u, v, p)
				case TexSandCrackedMud:
					return tsndEvalCrackedMud(u, v, p)
				case TexSandGravel:
					return tsndEvalGravel(u, v, p)
				default:
					return tsndEvalRipples(u, v, p)
				}
			}
			for _, s := range []float64{0.0, 0.13, 0.47, 0.89} {
				rgb0, h0 := eval(s, 0.31)
				rgbU, hU := eval(s+1.0, 0.31)
				rgbV, hV := eval(s, 1.31)
				if math.Abs(h0-hU) > 1e-9 || math.Abs(h0-hV) > 1e-9 {
					t.Fatalf("%s height not strictly periodic at s=%v: h0=%g hU=%g hV=%g", mode, s, h0, hU, hV)
				}
				for c := range 3 {
					if math.Abs(rgb0[c]-rgbU[c]) > 1e-9 || math.Abs(rgb0[c]-rgbV[c]) > 1e-9 {
						t.Fatalf("%s rgb[%d] not strictly periodic at s=%v", mode, c, s)
					}
				}
			}
		})
	}
}

func TestTexSandDeterminismSeedWarpGrainAndFileOutput(t *testing.T) {
	opts := DefaultTexSandOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexSand(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexSand(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexSand(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	optsNoGrain := opts
	optsNoGrain.Grain = 0
	optsNoGrain.GrainSet = true
	imgNoGrain, _, err := GenerateTexSand(optsNoGrain)
	if err != nil {
		t.Fatalf("grain=0: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgNoGrain.Pix) {
		t.Fatalf("expected grain=0 to differ from default grain")
	}

	optsNoWarp := opts
	optsNoWarp.Warp = 0
	optsNoWarp.WarpSet = true
	imgNoWarp, _, err := GenerateTexSand(optsNoWarp)
	if err != nil {
		t.Fatalf("warp=0: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgNoWarp.Pix) {
		t.Fatalf("expected warp=0 to differ from default warp")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "sand.png")
	fileRep, err := GenerateTexSandFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSandFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexSandInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexSandOptions)
	}{
		{"unknown-mode", func(o *TexSandOptions) { o.Mode = "quicksand" }},
		{"unknown-preset", func(o *TexSandOptions) { o.Preset = "moon-cheese" }},
		{"width-small", func(o *TexSandOptions) { o.Width = 8 }},
		{"width-large", func(o *TexSandOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexSandOptions) { o.Height = 4 }},
		{"height-large", func(o *TexSandOptions) { o.Height = 5000 }},
		{"scale-small", func(o *TexSandOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexSandOptions) { o.Scale = 128 }},
		{"grain-neg", func(o *TexSandOptions) { o.Grain = -0.1; o.GrainSet = true }},
		{"grain-high", func(o *TexSandOptions) { o.Grain = 1.5; o.GrainSet = true }},
		{"grain-nan", func(o *TexSandOptions) { o.Grain = math.NaN(); o.GrainSet = true }},
		{"warp-neg", func(o *TexSandOptions) { o.Warp = -0.1; o.WarpSet = true }},
		{"warp-high", func(o *TexSandOptions) { o.Warp = 5.0; o.WarpSet = true }},
		{"warp-inf", func(o *TexSandOptions) { o.Warp = math.Inf(1); o.WarpSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSandOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexSand(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexSandFile("", DefaultTexSandOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
