package mediasprite

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexScratchesModesAndSeamlessTiling(t *testing.T) {
	modes := []TexScratchesMode{
		TexScratchesMicro,
		TexScratchesGouges,
		TexScratchesDirectional,
		TexScratchesCracks,
	}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexScratchesOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Count = 120

			img, rep, err := GenerateTexScratches(opts)
			if err != nil {
				t.Fatalf("GenerateTexScratches(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Count != 120 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.CoverageFraction <= 0.02 || rep.CoverageFraction >= 0.99 {
				t.Fatalf("%s: expected non-trivial scratch coverage, got %f", mode, rep.CoverageFraction)
			}
			if rep.MeanIntensity <= 0.01 || rep.MeanIntensity >= 0.95 {
				t.Fatalf("%s: expected non-trivial mean intensity, got %f", mode, rep.MeanIntensity)
			}

			// Verify opaque alpha when AlphaMask is false.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255 when AlphaMask=false, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom edges.
			hDiff, vDiff := tscrSeamMAE(img, false)
			if hDiff > 0.25 || vDiff > 0.25 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.25 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Compare wrap border MAE against immediately adjacent interior columns/rows
			// so localized crack clusters near the border still verify true toroidal continuity.
			adjH := 0.0
			for y := range 128 {
				o0 := y*img.Stride + 0*4
				o1 := y*img.Stride + 1*4
				oL := y*img.Stride + 126*4
				oR := y*img.Stride + 127*4
				adjH += math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
				adjH += math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
				adjH += math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
				adjH += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
				adjH += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
				adjH += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
			}
			adjH /= 2.0 * 3.0 * 255.0 * 128.0
			if hDiff > adjH*2.0+0.02 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f adjacent=%f", mode, hDiff, adjH)
			}

			adjV := 0.0
			for x := range 128 {
				o0 := 0*img.Stride + x*4
				o1 := 1*img.Stride + x*4
				oT := 126*img.Stride + x*4
				oB := 127*img.Stride + x*4
				adjV += math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
				adjV += math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
				adjV += math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
				adjV += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
				adjV += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
				adjV += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
			}
			adjV /= 2.0 * 3.0 * 255.0 * 128.0
			if vDiff > adjV*2.0+0.02 {
				t.Fatalf("%s vertical seam discontinuity: edge=%f adjacent=%f", mode, vDiff, adjV)
			}
		})
	}
}

func TestTexScratchesInvert(t *testing.T) {
	base := DefaultTexScratchesOptions()
	base.Width = 96
	base.Height = 96
	base.Mode = TexScratchesGouges
	base.Count = 60

	inv := base
	inv.Invert = true

	imgBase, repBase, err := GenerateTexScratches(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	imgInv, repInv, err := GenerateTexScratches(inv)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}

	if repInv.CoverageFraction != repBase.CoverageFraction {
		t.Fatalf("expected identical coverage on invert, got base=%f inv=%f", repBase.CoverageFraction, repInv.CoverageFraction)
	}
	if math.Abs((repBase.MeanIntensity+repInv.MeanIntensity)-1.0) > 1e-3 {
		t.Fatalf("expected inverted MeanIntensity to sum to ~1.0, got base=%f inv=%f", repBase.MeanIntensity, repInv.MeanIntensity)
	}

	// Verify pixel-wise RGB inversion (within rounding of 1).
	for i := 0; i < len(imgBase.Pix); i += 4 {
		sum := int(imgBase.Pix[i]) + int(imgInv.Pix[i])
		if sum < 254 || sum > 256 {
			t.Fatalf("pixel %d not inverted: base=%d inv=%d", i/4, imgBase.Pix[i], imgInv.Pix[i])
		}
		if imgInv.Pix[i+3] != 255 {
			t.Fatalf("expected opaque alpha on invert without alpha-mask, got %d", imgInv.Pix[i+3])
		}
	}
}

func TestTexScratchesAlphaMask(t *testing.T) {
	modes := []TexScratchesMode{
		TexScratchesMicro,
		TexScratchesGouges,
		TexScratchesDirectional,
		TexScratchesCracks,
	}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexScratchesOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.Count = 50
			opts.AlphaMask = true

			img, rep, err := GenerateTexScratches(opts)
			if err != nil {
				t.Fatalf("GenerateTexScratches(%s, alphaMask): %v", mode, err)
			}

			transparentCount := 0
			opaqueStrokeCount := 0
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i+0] != 255 || img.Pix[i+1] != 255 || img.Pix[i+2] != 255 {
					t.Fatalf("%s: expected white RGB under alpha-mask, got (%d,%d,%d)", mode, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
				}
				a := img.Pix[i+3]
				if a == 0 {
					transparentCount++
				}
				if a >= 180 {
					opaqueStrokeCount++
				}
			}
			if transparentCount == 0 || opaqueStrokeCount == 0 {
				t.Fatalf("%s alpha-mask expected transparent background and opaque strokes, got transparent=%d opaque=%d",
					mode, transparentCount, opaqueStrokeCount)
			}
			if rep.SeamlessEdgeDiff > 0.25 {
				t.Fatalf("%s alpha-mask seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexScratchesCountIncreasesCoverage(t *testing.T) {
	modes := []TexScratchesMode{
		TexScratchesMicro,
		TexScratchesGouges,
		TexScratchesDirectional,
		TexScratchesCracks,
	}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			low := DefaultTexScratchesOptions()
			low.Width = 96
			low.Height = 96
			low.Mode = mode
			low.Count = 20

			high := low
			high.Count = 200

			_, repLow, err := GenerateTexScratches(low)
			if err != nil {
				t.Fatalf("low count: %v", err)
			}
			_, repHigh, err := GenerateTexScratches(high)
			if err != nil {
				t.Fatalf("high count: %v", err)
			}
			if repHigh.CoverageFraction <= repLow.CoverageFraction+0.05 {
				t.Fatalf("%s: expected higher count to increase CoverageFraction, got low=%f high=%f",
					mode, repLow.CoverageFraction, repHigh.CoverageFraction)
			}
		})
	}
}

func TestTexScratchesDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexScratchesOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Count = 60
	opts.Seed = 42

	imgA, repA, err := GenerateTexScratches(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexScratches(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexScratches(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	// Explicit Curvature=0 and Spread=0 work when their Set flags are true.
	optsStraight := opts
	optsStraight.Mode = TexScratchesDirectional
	optsStraight.Angle = 45
	optsStraight.Curvature = 0
	optsStraight.CurvatureSet = true
	optsStraight.Spread = 0
	optsStraight.SpreadSet = true
	imgStraight, _, err := GenerateTexScratches(optsStraight)
	if err != nil {
		t.Fatalf("straight directional: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgStraight.Pix) {
		t.Fatalf("expected directional straight scratches to differ from micro scratches")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "scratches.png")
	fileRep, err := GenerateTexScratchesFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexScratchesFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexScratchesInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexScratchesOptions)
	}{
		{"unknown-mode", func(o *TexScratchesOptions) { o.Mode = "splatter" }},
		{"width-small", func(o *TexScratchesOptions) { o.Width = 8 }},
		{"width-large", func(o *TexScratchesOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexScratchesOptions) { o.Height = 4 }},
		{"height-large", func(o *TexScratchesOptions) { o.Height = 5000 }},
		{"count-neg", func(o *TexScratchesOptions) { o.Count = -5 }},
		{"count-large", func(o *TexScratchesOptions) { o.Count = 6000 }},
		{"min-len-neg", func(o *TexScratchesOptions) { o.MinLength = -0.1 }},
		{"min-len-large", func(o *TexScratchesOptions) { o.MinLength = 1.5 }},
		{"min-len-nan", func(o *TexScratchesOptions) { o.MinLength = math.NaN() }},
		{"max-len-neg", func(o *TexScratchesOptions) { o.MaxLength = -0.2 }},
		{"max-len-large", func(o *TexScratchesOptions) { o.MaxLength = 1.2 }},
		{"min-gt-max", func(o *TexScratchesOptions) { o.MinLength = 0.5; o.MaxLength = 0.2 }},
		{"line-width-small", func(o *TexScratchesOptions) { o.LineWidth = 0.1 }},
		{"line-width-large", func(o *TexScratchesOptions) { o.LineWidth = 30.0 }},
		{"line-width-inf", func(o *TexScratchesOptions) { o.LineWidth = math.Inf(1) }},
		{"curvature-neg", func(o *TexScratchesOptions) { o.Curvature = -0.1; o.CurvatureSet = true }},
		{"curvature-large", func(o *TexScratchesOptions) { o.Curvature = 2.5; o.CurvatureSet = true }},
		{"angle-nan", func(o *TexScratchesOptions) { o.Angle = math.NaN() }},
		{"angle-inf", func(o *TexScratchesOptions) { o.Angle = math.Inf(-1) }},
		{"spread-neg", func(o *TexScratchesOptions) { o.Spread = -1.0; o.SpreadSet = true }},
		{"spread-large", func(o *TexScratchesOptions) { o.Spread = 200.0; o.SpreadSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexScratchesOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexScratches(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexScratchesFile("", DefaultTexScratchesOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
