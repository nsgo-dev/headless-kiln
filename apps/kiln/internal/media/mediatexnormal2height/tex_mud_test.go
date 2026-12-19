package mediatexnormal2height

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexMudModesAndSeamlessTiling(t *testing.T) {
	modes := []TexMudMode{TexMudWetMud, TexMudTireRuts, TexMudForestSoil, TexMudRedClay}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexMudOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6

			img, rep, err := GenerateTexMud(opts)
			if err != nil {
				t.Fatalf("GenerateTexMud(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexMudPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 6 ||
				rep.HeightMap || rep.RoughnessMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.03 || rep.MeanLuminance >= 0.95 {
				t.Fatalf("expected non-degenerate meanLuminance for %s, got %f", mode, rep.MeanLuminance)
			}
			if rep.PuddleFraction <= 0.0 || rep.PuddleFraction >= 1.0 {
				t.Fatalf("expected partial puddle coverage at default wetness for %s, got %f", mode, rep.PuddleFraction)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tmudSeamMAE(img)
			if hDiff > 0.14 || vDiff > 0.14 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Compare seam MAE against interior adjacent column/row MAE.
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

			// Verify exact mathematical periodicity at tile boundaries: f(u+1, v) == f(u, v) and f(u, v+1) == f(u, v).
			p, err := tmudResolve(opts)
			if err != nil {
				t.Fatalf("tmudResolve: %v", err)
			}
			for _, s := range []float64{0.0, 0.13, 0.47, 0.89} {
				s0 := tmudEvalSample(s, 0.31, p)
				sU := tmudEvalSample(s+1.0, 0.31, p)
				sV := tmudEvalSample(s, 1.31, p)
				if math.Abs(s0.height-sU.height) > 1e-9 || math.Abs(s0.height-sV.height) > 1e-9 {
					t.Fatalf("%s height not strictly periodic at s=%v: h0=%g hU=%g hV=%g", mode, s, s0.height, sU.height, sV.height)
				}
				if math.Abs(s0.roughness-sU.roughness) > 1e-9 || math.Abs(s0.roughness-sV.roughness) > 1e-9 {
					t.Fatalf("%s roughness not strictly periodic at s=%v: r0=%g rU=%g rV=%g", mode, s, s0.roughness, sU.roughness, sV.roughness)
				}
				for c := range 3 {
					if math.Abs(s0.rgb[c]-sU.rgb[c]) > 1e-9 || math.Abs(s0.rgb[c]-sV.rgb[c]) > 1e-9 {
						t.Fatalf("%s rgb[%d] not strictly periodic at s=%v", mode, c, s)
					}
				}
			}
		})
	}
}

func TestTexMudPresetsDistinctPalettes(t *testing.T) {
	presets := []TexMudPreset{
		TexMudPresetPeatBrown,
		TexMudPresetTrenchDark,
		TexMudPresetRedLaterite,
		TexMudPresetMarshOlive,
		TexMudPresetPaleSilt,
	}

	lumByPreset := make(map[TexMudPreset]float64, len(presets))
	pixByPreset := make(map[TexMudPreset][]byte, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexMudOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Preset = preset

			img, rep, err := GenerateTexMud(opts)
			if err != nil {
				t.Fatalf("GenerateTexMud(%s): %v", preset, err)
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

	// Pale silt should be noticeably brighter than dark trench muck.
	if lumByPreset[TexMudPresetPaleSilt] <= lumByPreset[TexMudPresetTrenchDark]+0.18 {
		t.Fatalf("expected pale-silt brighter than trench-dark: pale=%f trench=%f",
			lumByPreset[TexMudPresetPaleSilt], lumByPreset[TexMudPresetTrenchDark])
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

func TestTexMudHeightAndRoughnessMapsGrayscaleInvariant(t *testing.T) {
	modes := []TexMudMode{TexMudWetMud, TexMudTireRuts, TexMudForestSoil, TexMudRedClay}
	for _, mode := range modes {
		t.Run(string(mode)+"/heightmap", func(t *testing.T) {
			opts := DefaultTexMudOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexMud(opts)
			if err != nil {
				t.Fatalf("GenerateTexMud(%s, heightMap): %v", mode, err)
			}
			if !rep.HeightMap || rep.RoughnessMap {
				t.Fatalf("unexpected map flags in report: %+v", rep)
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
		})

		t.Run(string(mode)+"/roughness-map", func(t *testing.T) {
			opts := DefaultTexMudOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.RoughnessMap = true

			img, rep, err := GenerateTexMud(opts)
			if err != nil {
				t.Fatalf("GenerateTexMud(%s, roughnessMap): %v", mode, err)
			}
			if rep.HeightMap || !rep.RoughnessMap {
				t.Fatalf("unexpected map flags in report: %+v", rep)
			}

			var minV uint8 = 255
			var maxV uint8 = 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s roughness-map pixel not grayscale: rgb=(%d,%d,%d)", mode, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s roughness-map alpha expected 255, got %d", mode, a)
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			// Puddles should be smooth/dark (~15) and dry soil rough/bright (~220+).
			if minV > 30 || maxV < 180 {
				t.Fatalf("%s roughness-map expected smooth puddles and rough dry dirt, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.20 {
				t.Fatalf("%s roughness-map seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexMudWetnessControlsPuddlesAndRoughness(t *testing.T) {
	dryOpts := DefaultTexMudOptions()
	dryOpts.Width = 96
	dryOpts.Height = 96
	dryOpts.Wetness = 0.0
	dryOpts.WetnessSet = true
	dryOpts.RoughnessMap = true

	midOpts := dryOpts
	midOpts.Wetness = 0.45

	floodOpts := dryOpts
	floodOpts.Wetness = 0.90

	_, dryRep, err := GenerateTexMud(dryOpts)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	_, midRep, err := GenerateTexMud(midOpts)
	if err != nil {
		t.Fatalf("mid run: %v", err)
	}
	_, floodRep, err := GenerateTexMud(floodOpts)
	if err != nil {
		t.Fatalf("flood run: %v", err)
	}

	if dryRep.PuddleFraction != 0 {
		t.Fatalf("expected 0 puddle fraction at wetness=0, got %f", dryRep.PuddleFraction)
	}
	if !(dryRep.PuddleFraction < midRep.PuddleFraction && midRep.PuddleFraction < floodRep.PuddleFraction) {
		t.Fatalf("expected puddle fraction to increase with wetness: dry=%f mid=%f flood=%f",
			dryRep.PuddleFraction, midRep.PuddleFraction, floodRep.PuddleFraction)
	}
	// In roughness-map mode, MeanLuminance equals mean PBR roughness; higher wetness must lower it.
	if !(dryRep.MeanLuminance > midRep.MeanLuminance && midRep.MeanLuminance > floodRep.MeanLuminance) {
		t.Fatalf("expected mean roughness to decrease with wetness: dry=%f mid=%f flood=%f",
			dryRep.MeanLuminance, midRep.MeanLuminance, floodRep.MeanLuminance)
	}
}

func TestTexMudDeterminismSeedPebblesAndFileOutput(t *testing.T) {
	opts := DefaultTexMudOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexMud(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexMud(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexMud(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	optsNoPebbles := opts
	optsNoPebbles.Pebbles = 0
	optsNoPebbles.PebblesSet = true
	imgNoPebbles, _, err := GenerateTexMud(optsNoPebbles)
	if err != nil {
		t.Fatalf("pebbles=0: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgNoPebbles.Pix) {
		t.Fatalf("expected pebbles=0 to differ from default pebbles")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "mud.png")
	fileRep, err := GenerateTexMudFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexMudFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexMudInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexMudOptions)
	}{
		{"unknown-mode", func(o *TexMudOptions) { o.Mode = "quicksand" }},
		{"unknown-preset", func(o *TexMudOptions) { o.Preset = "moon-mud" }},
		{"width-small", func(o *TexMudOptions) { o.Width = 16 }},
		{"width-large", func(o *TexMudOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexMudOptions) { o.Height = 16 }},
		{"height-large", func(o *TexMudOptions) { o.Height = 5000 }},
		{"scale-small", func(o *TexMudOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexMudOptions) { o.Scale = 64 }},
		{"wetness-neg", func(o *TexMudOptions) { o.Wetness = -0.1; o.WetnessSet = true }},
		{"wetness-high", func(o *TexMudOptions) { o.Wetness = 1.5; o.WetnessSet = true }},
		{"wetness-nan", func(o *TexMudOptions) { o.Wetness = math.NaN(); o.WetnessSet = true }},
		{"pebbles-neg", func(o *TexMudOptions) { o.Pebbles = -0.1; o.PebblesSet = true }},
		{"pebbles-high", func(o *TexMudOptions) { o.Pebbles = 1.5; o.PebblesSet = true }},
		{"pebbles-inf", func(o *TexMudOptions) { o.Pebbles = math.Inf(1); o.PebblesSet = true }},
		{"both-height-and-roughness", func(o *TexMudOptions) { o.HeightMap = true; o.RoughnessMap = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMudOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexMud(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexMudFile("", DefaultTexMudOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
