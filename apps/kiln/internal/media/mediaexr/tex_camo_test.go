package mediaexr

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexCamoPatternsAndSeamlessTiling(t *testing.T) {
	patterns := []TexCamoPattern{
		TexCamoWoodland,
		TexCamoDigital,
		TexCamoSplinter,
		TexCamoTiger,
		TexCamoHex,
	}
	for _, pat := range patterns {
		t.Run(string(pat), func(t *testing.T) {
			opts := DefaultTexCamoOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = pat
			opts.Palette = TexCamoPaletteWoodland
			opts.Scale = 4
			opts.Sharpness = 1.0
			opts.SharpnessSet = true
			opts.Grain = 0.0

			img, rep, err := GenerateTexCamo(opts)
			if err != nil {
				t.Fatalf("GenerateTexCamo(%s): %v", pat, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Pattern != string(pat) || rep.Palette != string(TexCamoPaletteWoodland) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 4 {
				t.Fatalf("unexpected report: %+v", rep)
			}

			// Hard tactical paint edges with zero grain must use only the compact 4-color palette.
			if rep.UniqueColors < 2 || rep.UniqueColors > 4 {
				t.Fatalf("%s hard edges expected 2..4 unique palette colors, got %d", pat, rep.UniqueColors)
			}

			// Verify opaque alpha across all pixels.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s expected opaque alpha 255, got %d", pat, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom edges.
			hDiff, vDiff := tcamSeamMAE(img)
			if hDiff > 0.12 || vDiff > 0.12 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", pat, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", pat, rep.SeamlessEdgeDiff)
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
			if hDiff > interiorH*3.5+0.03 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", pat, hDiff, interiorH)
			}
		})
	}
}

func TestTexCamoAllPalettesDistinct(t *testing.T) {
	palettes := []TexCamoPalette{
		TexCamoPaletteWoodland,
		TexCamoPaletteDesert,
		TexCamoPaletteArctic,
		TexCamoPaletteUrban,
		TexCamoPaletteNaval,
		TexCamoPaletteCyber,
	}

	rendered := make(map[TexCamoPalette][]byte, len(palettes))
	for _, pal := range palettes {
		opts := DefaultTexCamoOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Pattern = TexCamoWoodland
		opts.Palette = pal
		opts.Scale = 4

		img, rep, err := GenerateTexCamo(opts)
		if err != nil {
			t.Fatalf("palette %s: %v", pal, err)
		}
		if rep.Palette != string(pal) {
			t.Fatalf("unexpected palette in report: %q", rep.Palette)
		}
		if rep.UniqueColors < 2 || rep.UniqueColors > 4 {
			t.Fatalf("palette %s expected 2..4 unique colors, got %d", pal, rep.UniqueColors)
		}
		rendered[pal] = append([]byte(nil), img.Pix...)
	}

	for i := range palettes {
		for j := i + 1; j < len(palettes); j++ {
			if bytes.Equal(rendered[palettes[i]], rendered[palettes[j]]) {
				t.Fatalf("palettes %s and %s produced identical pixels", palettes[i], palettes[j])
			}
		}
	}
}

func TestTexCamoSharpnessAndGrainExpandColors(t *testing.T) {
	patterns := []TexCamoPattern{
		TexCamoWoodland,
		TexCamoDigital,
		TexCamoSplinter,
		TexCamoTiger,
		TexCamoHex,
	}
	for _, pat := range patterns {
		t.Run(string(pat), func(t *testing.T) {
			soft := DefaultTexCamoOptions()
			soft.Width = 96
			soft.Height = 96
			soft.Pattern = pat
			soft.Sharpness = 0.0
			soft.SharpnessSet = true
			soft.Grain = 0.0

			_, softRep, err := GenerateTexCamo(soft)
			if err != nil {
				t.Fatalf("soft %s: %v", pat, err)
			}
			if softRep.UniqueColors <= 4 {
				t.Fatalf("%s soft sharpness=0 expected blended transition colors (>4), got %d", pat, softRep.UniqueColors)
			}

			grainy := DefaultTexCamoOptions()
			grainy.Width = 96
			grainy.Height = 96
			grainy.Pattern = pat
			grainy.Sharpness = 1.0
			grainy.SharpnessSet = true
			grainy.Grain = 0.15

			_, grainRep, err := GenerateTexCamo(grainy)
			if err != nil {
				t.Fatalf("grain %s: %v", pat, err)
			}
			if grainRep.UniqueColors <= 4 {
				t.Fatalf("%s grain=0.15 expected expanded micro-grain colors (>4), got %d", pat, grainRep.UniqueColors)
			}
		})
	}
}

func TestTexCamoDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexCamoOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexCamoSplinter
	opts.Palette = TexCamoPaletteNaval
	opts.Seed = 42

	imgA, repA, err := GenerateTexCamo(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexCamo(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexCamo(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "camo.png")
	fileRep, err := GenerateTexCamoFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexCamoFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexCamoInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexCamoOptions)
	}{
		{"unknown-pattern", func(o *TexCamoOptions) { o.Pattern = "flecktarn" }},
		{"unknown-palette", func(o *TexCamoOptions) { o.Palette = "jungle" }},
		{"width-small", func(o *TexCamoOptions) { o.Width = 8 }},
		{"width-large", func(o *TexCamoOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexCamoOptions) { o.Height = 4 }},
		{"height-large", func(o *TexCamoOptions) { o.Height = 5000 }},
		{"scale-neg", func(o *TexCamoOptions) { o.Scale = -1 }},
		{"scale-large", func(o *TexCamoOptions) { o.Scale = 64 }},
		{"sharpness-neg", func(o *TexCamoOptions) { o.Sharpness = -0.1; o.SharpnessSet = true }},
		{"sharpness-high", func(o *TexCamoOptions) { o.Sharpness = 1.5; o.SharpnessSet = true }},
		{"sharpness-nan", func(o *TexCamoOptions) { o.Sharpness = math.NaN(); o.SharpnessSet = true }},
		{"sharpness-inf", func(o *TexCamoOptions) { o.Sharpness = math.Inf(1); o.SharpnessSet = true }},
		{"grain-neg", func(o *TexCamoOptions) { o.Grain = -0.05 }},
		{"grain-high", func(o *TexCamoOptions) { o.Grain = 0.75 }},
		{"grain-nan", func(o *TexCamoOptions) { o.Grain = math.NaN() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCamoOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexCamo(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexCamoFile("", DefaultTexCamoOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
