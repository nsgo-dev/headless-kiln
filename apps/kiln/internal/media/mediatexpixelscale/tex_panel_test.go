package mediatexpixelscale

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexPanelModesAndSeamlessTiling(t *testing.T) {
	modes := []TexPanelMode{TexPanelHull, TexPanelBulkhead, TexPanelGreeble, TexPanelTrim}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexPanelOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Grid = 4

			img, rep, err := GenerateTexPanel(opts)
			if err != nil {
				t.Fatalf("GenerateTexPanel(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexPanelPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.HeightMap || rep.EmissiveOnly {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.PanelsGenerated < 1 {
				t.Fatalf("%s: expected PanelsGenerated >= 1, got %d", mode, rep.PanelsGenerated)
			}
			if rep.VentsGenerated < 1 {
				t.Fatalf("%s: expected VentsGenerated >= 1, got %d", mode, rep.VentsGenerated)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.98 {
				t.Fatalf("expected non-degenerate meanLuminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on all pixels.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity across horizontal and vertical borders.
			hDiff, vDiff := tpnlSeamMAE(img)
			if hDiff > 0.14 || vDiff > 0.14 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexPanelPresetsDistinctPalettes(t *testing.T) {
	presets := []TexPanelPreset{
		TexPanelPresetTitanium,
		TexPanelPresetOrbitalWhite,
		TexPanelPresetMilitaryOlive,
		TexPanelPresetCyberDark,
		TexPanelPresetRustFreighter,
	}

	lumByPreset := make(map[TexPanelPreset]float64, len(presets))
	pixByPreset := make(map[TexPanelPreset][]byte, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexPanelOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Preset = preset

			img, rep, err := GenerateTexPanel(opts)
			if err != nil {
				t.Fatalf("GenerateTexPanel(%s): %v", preset, err)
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

	// Orbital white ceramic plating must be substantially brighter than cyber-dark obsidian.
	if lumByPreset[TexPanelPresetOrbitalWhite] <= lumByPreset[TexPanelPresetCyberDark]+0.35 {
		t.Fatalf("expected orbital-white much brighter than cyber-dark: white=%f dark=%f",
			lumByPreset[TexPanelPresetOrbitalWhite], lumByPreset[TexPanelPresetCyberDark])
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

func TestTexPanelHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexPanelMode{TexPanelHull, TexPanelBulkhead, TexPanelGreeble, TexPanelTrim}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexPanelOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexPanel(opts)
			if err != nil {
				t.Fatalf("GenerateTexPanel(%s, heightMap): %v", mode, err)
			}
			if !rep.HeightMap || rep.EmissiveOnly {
				t.Fatalf("expected HeightMap=true, EmissiveOnly=false, got %+v", rep)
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
			if maxV-minV < 60 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", mode, minV, maxV)
			}
		})
	}
}

func TestTexPanelEmissiveOnlyMask(t *testing.T) {
	modes := []TexPanelMode{TexPanelHull, TexPanelBulkhead, TexPanelGreeble, TexPanelTrim}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexPanelOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.EmissiveOnly = true
			opts.Lights = true
			opts.LightsSet = true

			img, rep, err := GenerateTexPanel(opts)
			if err != nil {
				t.Fatalf("GenerateTexPanel(%s, emissive): %v", mode, err)
			}
			if !rep.EmissiveOnly || rep.HeightMap {
				t.Fatalf("expected EmissiveOnly=true, HeightMap=false, got %+v", rep)
			}

			darkPx := 0
			litPx := 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
				if r == 0 && g == 0 && b == 0 {
					darkPx++
				} else if r > 40 || g > 40 || b > 40 {
					litPx++
				}
			}
			if darkPx == 0 {
				t.Fatalf("%s emissive mask should have black background pixels", mode)
			}
			if litPx == 0 {
				t.Fatalf("%s emissive mask should have glowing LED pixels when Lights=true", mode)
			}
		})
	}

	// EmissiveOnly with Lights=false produces a pure black image.
	opts := DefaultTexPanelOptions()
	opts.Width = 64
	opts.Height = 64
	opts.EmissiveOnly = true
	opts.Lights = false
	opts.LightsSet = true
	img, rep, err := GenerateTexPanel(opts)
	if err != nil {
		t.Fatalf("GenerateTexPanel(emissive, lights=false): %v", err)
	}
	if rep.MeanLuminance != 0 {
		t.Fatalf("expected 0 mean luminance with lights=false in emissive mode, got %f", rep.MeanLuminance)
	}
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 || img.Pix[i+1] != 0 || img.Pix[i+2] != 0 {
			t.Fatalf("expected pure black pixel when lights=false, got (%d,%d,%d)", img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
}

func TestTexPanelDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultTexPanelOptions()
	optsA.Width = 96
	optsA.Height = 96
	optsA.Mode = TexPanelHull
	optsA.Seed = 42

	img1, rep1, err := GenerateTexPanel(optsA)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexPanel(optsA)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("identical seeds produced non-deterministic pixels")
	}
	if rep1 != rep2 {
		t.Fatalf("identical seeds produced differing reports: %+v vs %+v", rep1, rep2)
	}

	optsB := optsA
	optsB.Seed = 99
	img3, _, err := GenerateTexPanel(optsB)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("different seeds produced identical pixels")
	}
}

func TestTexPanelInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexPanelOptions)
	}{
		{"heightmap+emissive", func(o *TexPanelOptions) { o.HeightMap = true; o.EmissiveOnly = true }},
		{"width too small", func(o *TexPanelOptions) { o.Width = 32 }},
		{"width too large", func(o *TexPanelOptions) { o.Width = 5000 }},
		{"height too small", func(o *TexPanelOptions) { o.Height = 16 }},
		{"height too large", func(o *TexPanelOptions) { o.Height = 8192 }},
		{"bad mode", func(o *TexPanelOptions) { o.Mode = "organic" }},
		{"bad preset", func(o *TexPanelOptions) { o.Preset = "marble" }},
		{"grid too small", func(o *TexPanelOptions) { o.Grid = 1 }},
		{"grid too large", func(o *TexPanelOptions) { o.Grid = 32 }},
		{"bevel too small", func(o *TexPanelOptions) { o.Bevel = 0.001 }},
		{"bevel too large", func(o *TexPanelOptions) { o.Bevel = 0.5 }},
		{"bevel NaN", func(o *TexPanelOptions) { o.Bevel = math.NaN() }},
		{"wear negative", func(o *TexPanelOptions) { o.Wear = -0.1; o.WearSet = true }},
		{"wear too large", func(o *TexPanelOptions) { o.Wear = 1.5; o.WearSet = true }},
		{"wear Inf", func(o *TexPanelOptions) { o.Wear = math.Inf(1); o.WearSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexPanelOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexPanel(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexPanelFile("", DefaultTexPanelOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "hull.png")
	opts := DefaultTexPanelOptions()
	opts.Width = 64
	opts.Height = 64
	rep, err := GenerateTexPanelFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexPanelFile: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("expected Output=%q, got %q", outPath, rep.Output)
	}
}
