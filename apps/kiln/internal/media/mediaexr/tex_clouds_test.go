package mediaexr

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexCloudsModesAndSeamlessTiling(t *testing.T) {
	modes := []TexCloudsMode{TexCloudsCumulus, TexCloudsCirrus, TexCloudsSmoke, TexCloudsNebula}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexCloudsOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 4
			opts.Octaves = 5

			img, rep, err := GenerateTexClouds(opts)
			if err != nil {
				t.Fatalf("GenerateTexClouds(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Scale != 4 || rep.Octaves != 5 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.AlphaMask {
				t.Fatalf("expected AlphaMask=false by default")
			}
			if rep.MeanDensity <= 0.05 || rep.MeanDensity >= 0.95 {
				t.Fatalf("expected non-trivial cloud density for %s, got meanDensity=%f", mode, rep.MeanDensity)
			}

			// Verify opaque alpha when AlphaMask is false.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255 when AlphaMask=false, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom edges.
			hDiff, vDiff := tcldSeamMAE(img, false)
			if hDiff > 0.12 || vDiff > 0.12 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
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
			if hDiff > interiorH*3.0+0.02 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}
		})
	}
}

func TestTexCloudsAlphaMask(t *testing.T) {
	modes := []TexCloudsMode{TexCloudsCumulus, TexCloudsCirrus, TexCloudsSmoke, TexCloudsNebula}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexCloudsOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.AlphaMask = true

			img, rep, err := GenerateTexClouds(opts)
			if err != nil {
				t.Fatalf("GenerateTexClouds(%s, alphaMask): %v", mode, err)
			}
			if !rep.AlphaMask {
				t.Fatalf("expected AlphaMask=true in report")
			}

			var minA uint8 = 255
			var maxA uint8 = 0
			transparentCount := 0
			opaqueCount := 0
			for i := 3; i < len(img.Pix); i += 4 {
				a := img.Pix[i]
				if a < minA {
					minA = a
				}
				if a > maxA {
					maxA = a
				}
				if a < 32 {
					transparentCount++
				}
				if a > 220 {
					opaqueCount++
				}
			}
			if minA >= 32 || maxA <= 220 || transparentCount == 0 || opaqueCount == 0 {
				t.Fatalf("%s alpha-mask expected transparent & opaque variation, got minA=%d maxA=%d transparent=%d opaque=%d",
					mode, minA, maxA, transparentCount, opaqueCount)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s alpha-mask seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexCloudsCoverageIncreasesMeanDensity(t *testing.T) {
	modes := []TexCloudsMode{TexCloudsCumulus, TexCloudsCirrus, TexCloudsSmoke, TexCloudsNebula}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			low := DefaultTexCloudsOptions()
			low.Width = 64
			low.Height = 64
			low.Mode = mode
			low.Coverage = 0.25

			high := low
			high.Coverage = 0.75

			_, repLow, err := GenerateTexClouds(low)
			if err != nil {
				t.Fatalf("low coverage: %v", err)
			}
			_, repHigh, err := GenerateTexClouds(high)
			if err != nil {
				t.Fatalf("high coverage: %v", err)
			}
			if repHigh.MeanDensity <= repLow.MeanDensity+0.15 {
				t.Fatalf("%s: expected higher coverage to substantially increase MeanDensity, got low=%f high=%f",
					mode, repLow.MeanDensity, repHigh.MeanDensity)
			}
		})
	}
}

func TestTexCloudsDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexCloudsOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexClouds(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexClouds(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexClouds(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	// Explicit Warp=0 works when WarpSet is true.
	optsNoWarp := opts
	optsNoWarp.Warp = 0.0
	optsNoWarp.WarpSet = true
	imgNoWarp, _, err := GenerateTexClouds(optsNoWarp)
	if err != nil {
		t.Fatalf("warp=0: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgNoWarp.Pix) {
		t.Fatalf("expected warp=0 to differ from default warp")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "clouds.png")
	fileRep, err := GenerateTexCloudsFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexCloudsFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexCloudsInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexCloudsOptions)
	}{
		{"unknown-mode", func(o *TexCloudsOptions) { o.Mode = "stratus" }},
		{"width-small", func(o *TexCloudsOptions) { o.Width = 8 }},
		{"width-large", func(o *TexCloudsOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexCloudsOptions) { o.Height = 4 }},
		{"height-large", func(o *TexCloudsOptions) { o.Height = 5000 }},
		{"scale-neg", func(o *TexCloudsOptions) { o.Scale = -1 }},
		{"scale-large", func(o *TexCloudsOptions) { o.Scale = 64 }},
		{"octaves-neg", func(o *TexCloudsOptions) { o.Octaves = -2 }},
		{"octaves-large", func(o *TexCloudsOptions) { o.Octaves = 12 }},
		{"coverage-low", func(o *TexCloudsOptions) { o.Coverage = 0.01 }},
		{"coverage-high", func(o *TexCloudsOptions) { o.Coverage = 0.99 }},
		{"coverage-nan", func(o *TexCloudsOptions) { o.Coverage = math.NaN() }},
		{"softness-low", func(o *TexCloudsOptions) { o.Softness = 0.01 }},
		{"softness-high", func(o *TexCloudsOptions) { o.Softness = 1.5 }},
		{"softness-inf", func(o *TexCloudsOptions) { o.Softness = math.Inf(1) }},
		{"warp-neg", func(o *TexCloudsOptions) { o.Warp = -0.1; o.WarpSet = true }},
		{"warp-high", func(o *TexCloudsOptions) { o.Warp = 5.0; o.WarpSet = true }},
		{"bad-sky", func(o *TexCloudsOptions) { o.SkyColor = "#GGGGGG" }},
		{"bad-cloud", func(o *TexCloudsOptions) { o.CloudColor = "nope" }},
		{"bad-shadow", func(o *TexCloudsOptions) { o.ShadowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCloudsOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexClouds(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexCloudsFile("", DefaultTexCloudsOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
