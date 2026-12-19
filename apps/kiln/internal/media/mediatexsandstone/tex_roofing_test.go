package mediatexsandstone

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexRoofingAllStylesAndModes(t *testing.T) {
	styles := []TexRoofingStyle{
		TexRoofingTerracotta,
		TexRoofingSlate,
		TexRoofingScallop,
		TexRoofingShake,
		TexRoofingThatch,
	}
	modes := []TexRoofingMode{
		TexRoofingAlbedo,
		TexRoofingHeight,
		TexRoofingRoughness,
		TexRoofingMask,
	}

	for _, style := range styles {
		for _, mode := range modes {
			opts := DefaultTexRoofingOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Style = style
			opts.Mode = mode
			opts.Rows = 4
			opts.Cols = 4
			opts.Seed = 7

			img, report, err := GenerateTexRoofing(opts)
			if err != nil {
				t.Fatalf("style=%s mode=%s: unexpected error: %v", style, mode, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("style=%s mode=%s: unexpected bounds %v", style, mode, img.Bounds())
			}
			if report.Style != string(style) || report.Mode != string(mode) {
				t.Fatalf("style=%s mode=%s: unexpected report %+v", style, mode, report)
			}
			if report.MeanHeight <= 0 || report.MeanHeight >= 1 {
				t.Fatalf("style=%s mode=%s: degenerate MeanHeight=%.4f", style, mode, report.MeanHeight)
			}
			if report.MeanRoughness <= 0 || report.MeanRoughness >= 1 {
				t.Fatalf("style=%s mode=%s: degenerate MeanRoughness=%.4f", style, mode, report.MeanRoughness)
			}
			if report.TileCoverage <= 0 || report.TileCoverage > 1 {
				t.Fatalf("style=%s mode=%s: degenerate TileCoverage=%.4f", style, mode, report.TileCoverage)
			}

			// Verify grayscale invariant for non-albedo modes and full alpha for all modes.
			var minV, maxV uint8 = 255, 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("style=%s mode=%s: expected alpha=255, got %d", style, mode, a)
				}
				if mode != TexRoofingAlbedo {
					if r != g || g != b {
						t.Fatalf("style=%s mode=%s: expected grayscale pixel, got (%d,%d,%d)", style, mode, r, g, b)
					}
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			if maxV-minV < 12 {
				t.Fatalf("style=%s mode=%s: low contrast range [%d, %d]", style, mode, minV, maxV)
			}
		}
	}
}

func TestTexRoofingSeamlessPeriodicity(t *testing.T) {
	for _, style := range ListTexRoofingStyles() {
		opts := DefaultTexRoofingOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = TexRoofingStyle(style)
		opts.Rows = 6
		opts.Cols = 6
		opts.Moss = 0.35
		opts.Wear = 0.4
		opts.Seed = 42

		p, err := trfgResolveParams(opts)
		if err != nil {
			t.Fatalf("style=%s: resolve: %v", style, err)
		}

		// Exact mathematical wrap continuity at u=0 vs u=1 and v=0 vs v=1.
		for i := range 16 {
			c := (float64(i) + 0.5) / 16.0
			sL := trfgEvalStyle(p, 0.0, c)
			sR := trfgEvalStyle(p, 1.0, c)
			if math.Abs(sL.height-sR.height) > 1e-9 || math.Abs(sL.mask-sR.mask) > 1e-9 {
				t.Fatalf("style=%s: X periodicity mismatch at v=%g: left=%+v right=%+v", style, c, sL, sR)
			}
			sT := trfgEvalStyle(p, c, 0.0)
			sB := trfgEvalStyle(p, c, 1.0)
			if math.Abs(sT.height-sB.height) > 1e-9 || math.Abs(sT.mask-sB.mask) > 1e-9 {
				t.Fatalf("style=%s: Y periodicity mismatch at u=%g: top=%+v bottom=%+v", style, c, sT, sB)
			}
		}

		// Check rendered edge MAE is reasonably small across opposite borders.
		_, report, err := GenerateTexRoofing(opts)
		if err != nil {
			t.Fatalf("style=%s: generate: %v", style, err)
		}
		if report.SeamlessEdgeDiff > 0.25 {
			t.Fatalf("style=%s: high seamless edge diff %.4f", style, report.SeamlessEdgeDiff)
		}
	}
}

func TestTexRoofingDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexRoofingOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexRoofingSlate
	opts.Seed = 101

	set1, rep1, err := GenerateTexRoofingSet(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	set2, rep2, err := GenerateTexRoofingSet(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(set1.Albedo.Pix, set2.Albedo.Pix) ||
		!bytes.Equal(set1.Height.Pix, set2.Height.Pix) ||
		!bytes.Equal(set1.Roughness.Pix, set2.Roughness.Pix) ||
		!bytes.Equal(set1.Mask.Pix, set2.Mask.Pix) {
		t.Fatal("expected byte-identical deterministic output for same seed")
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ for identical options: %+v vs %+v", rep1, rep2)
	}

	opts.Seed = 202
	set3, _, err := GenerateTexRoofingSet(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(set1.Albedo.Pix, set3.Albedo.Pix) {
		t.Fatal("expected different seed to produce distinct albedo pixels")
	}
}

func TestTexRoofingMossToggle(t *testing.T) {
	base := DefaultTexRoofingOptions()
	base.Width = 64
	base.Height = 64
	base.Style = TexRoofingTerracotta
	base.Color1 = "#B84A2C"
	base.Color2 = "#8C331D"
	base.MossColor = "#2E7D32"
	base.Moss = 0.0
	base.Seed = 11

	noMossSet, noMossRep, err := GenerateTexRoofingSet(base)
	if err != nil {
		t.Fatalf("moss=0: %v", err)
	}

	heavy := base
	heavy.Moss = 0.85
	mossSet, mossRep, err := GenerateTexRoofingSet(heavy)
	if err != nil {
		t.Fatalf("moss=0.85: %v", err)
	}

	if bytes.Equal(noMossSet.Albedo.Pix, mossSet.Albedo.Pix) {
		t.Fatal("expected moss=0.85 to change albedo compared to moss=0")
	}
	if mossRep.MeanRoughness <= noMossRep.MeanRoughness {
		t.Fatalf("expected moss to increase mean roughness: noMoss=%.4f moss=%.4f",
			noMossRep.MeanRoughness, mossRep.MeanRoughness)
	}
}

func TestTexRoofingMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	outs := TexRoofingOutputs{
		Primary:   filepath.Join(dir, "roof_albedo.png"),
		Height:    filepath.Join(dir, "roof_height.png"),
		Roughness: filepath.Join(dir, "roof_roughness.png"),
		Mask:      filepath.Join(dir, "roof_mask.png"),
	}
	opts := DefaultTexRoofingOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Style = TexRoofingScallop

	report, err := GenerateTexRoofingFiles(outs, opts)
	if err != nil {
		t.Fatalf("GenerateTexRoofingFiles: %v", err)
	}
	if report.Output != outs.Primary || report.HeightOutput != outs.Height ||
		report.RoughnessOutput != outs.Roughness || report.MaskOutput != outs.Mask {
		t.Fatalf("unexpected output paths in report: %+v", report)
	}
	for _, p := range []string{outs.Primary, outs.Height, outs.Roughness, outs.Mask} {
		info, err := os.Stat(p)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty PNG at %s (err=%v)", p, err)
		}
	}
}

func TestTexRoofingValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexRoofingOptions)
	}{
		{"negative width", func(o *TexRoofingOptions) { o.Width = -1 }},
		{"huge width", func(o *TexRoofingOptions) { o.Width = MaxTexRoofingDim + 1 }},
		{"negative height", func(o *TexRoofingOptions) { o.Height = -4 }},
		{"bad style", func(o *TexRoofingOptions) { o.Style = "metal" }},
		{"bad mode", func(o *TexRoofingOptions) { o.Mode = "normal" }},
		{"bad rows", func(o *TexRoofingOptions) { o.Rows = -2 }},
		{"bad cols", func(o *TexRoofingOptions) { o.Cols = MaxTexRoofingCols + 1 }},
		{"moss low", func(o *TexRoofingOptions) { o.Moss = -0.1 }},
		{"moss high", func(o *TexRoofingOptions) { o.Moss = 1.2 }},
		{"wear nan", func(o *TexRoofingOptions) { o.Wear = math.NaN() }},
		{"bad color1", func(o *TexRoofingOptions) { o.Color1 = "nothex" }},
		{"bad color2", func(o *TexRoofingOptions) { o.Color2 = "#12345" }},
		{"bad moss color", func(o *TexRoofingOptions) { o.MossColor = "#GGGGGG" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexRoofingOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexRoofing(opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexRoofingFile("", DefaultTexRoofingOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
