package mediaexr

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexCausticModesAndSeamlessTiling(t *testing.T) {
	modes := []TexCausticMode{TexCausticWater, TexCausticPrism, TexCausticRipples}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexCausticOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Cells = 6
			opts.Phase = 0.25

			img, rep, err := GenerateTexCaustic(opts)
			if err != nil {
				t.Fatalf("GenerateTexCaustic(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Cells != 6 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanIntensity <= 0.01 || rep.MeanIntensity >= 0.99 {
				t.Fatalf("expected non-trivial caustic intensity for %s, got mean=%f peak=%f", mode, rep.MeanIntensity, rep.PeakIntensity)
			}
			if rep.PeakIntensity <= rep.MeanIntensity {
				t.Fatalf("expected peak > mean for %s, got peak=%f mean=%f", mode, rep.PeakIntensity, rep.MeanIntensity)
			}

			// Verify seamless wrap continuity at left/right and top/bottom edges:
			// edge wrap difference should be small and comparable to adjacent interior column/row differences.
			hDiff, vDiff := tcstSeamMAE(img)
			if hDiff > 0.12 || vDiff > 0.12 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Compare seam MAE against interior adjacent pixel MAE (should be on the same order of magnitude).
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

func TestTexCausticPeriodicPhaseContinuity(t *testing.T) {
	modes := []TexCausticMode{TexCausticWater, TexCausticPrism, TexCausticRipples}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts0 := DefaultTexCausticOptions()
			opts0.Width = 64
			opts0.Height = 64
			opts0.Mode = mode
			opts0.Phase = 0.0

			opts1 := opts0
			opts1.Phase = 1.0

			optsMid := opts0
			optsMid.Phase = 0.5

			img0, _, err := GenerateTexCaustic(opts0)
			if err != nil {
				t.Fatalf("phase 0: %v", err)
			}
			img1, _, err := GenerateTexCaustic(opts1)
			if err != nil {
				t.Fatalf("phase 1: %v", err)
			}
			imgMid, _, err := GenerateTexCaustic(optsMid)
			if err != nil {
				t.Fatalf("phase 0.5: %v", err)
			}

			if !bytes.Equal(img0.Pix, img1.Pix) {
				t.Fatalf("%s: expected phase=0.0 and phase=1.0 to be pixel-identical", mode)
			}
			if bytes.Equal(img0.Pix, imgMid.Pix) {
				t.Fatalf("%s: expected phase=0.5 to differ from phase=0.0", mode)
			}
		})
	}
}

func TestTexCausticPrismChromaticDispersion(t *testing.T) {
	opts := DefaultTexCausticOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Mode = TexCausticPrism
	opts.Color = "#FFFFFF"
	opts.BgColor = "#000000"
	opts.Dispersion = 0.025
	opts.DispersionSet = true

	img, _, err := GenerateTexCaustic(opts)
	if err != nil {
		t.Fatalf("prism generate: %v", err)
	}

	rbDiffSum := 0.0
	for i := 0; i < len(img.Pix); i += 4 {
		rbDiffSum += math.Abs(float64(img.Pix[i+0]) - float64(img.Pix[i+2]))
	}
	meanRBDiff := rbDiffSum / (255.0 * float64(96*96))
	if meanRBDiff < 0.005 {
		t.Fatalf("expected non-zero R/B chromatic dispersion in prism mode, got meanRBDiff=%f", meanRBDiff)
	}

	// With dispersion=0 and white color, R and B channels should match identically.
	optsZero := opts
	optsZero.Dispersion = 0.0
	optsZero.DispersionSet = true
	imgZero, _, err := GenerateTexCaustic(optsZero)
	if err != nil {
		t.Fatalf("prism dispersion=0: %v", err)
	}
	for i := 0; i < len(imgZero.Pix); i += 4 {
		if imgZero.Pix[i+0] != imgZero.Pix[i+2] {
			t.Fatalf("expected R==B when dispersion=0 and color=#FFFFFF, got R=%d B=%d", imgZero.Pix[i+0], imgZero.Pix[i+2])
		}
	}
}

func TestTexCausticDeterminismAndFileOutput(t *testing.T) {
	opts := DefaultTexCausticOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexCaustic(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexCaustic(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexCaustic(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "caustic.png")
	fileRep, err := GenerateTexCausticFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexCausticFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexCausticInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexCausticOptions)
	}{
		{"unknown-mode", func(o *TexCausticOptions) { o.Mode = "plasma" }},
		{"width-small", func(o *TexCausticOptions) { o.Width = 8 }},
		{"width-large", func(o *TexCausticOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexCausticOptions) { o.Height = 4 }},
		{"height-large", func(o *TexCausticOptions) { o.Height = 5000 }},
		{"cells-small", func(o *TexCausticOptions) { o.Cells = 1 }},
		{"cells-large", func(o *TexCausticOptions) { o.Cells = 128 }},
		{"phase-nan", func(o *TexCausticOptions) { o.Phase = math.NaN() }},
		{"phase-inf", func(o *TexCausticOptions) { o.Phase = math.Inf(1) }},
		{"sharpness-low", func(o *TexCausticOptions) { o.Sharpness = 0.1 }},
		{"sharpness-high", func(o *TexCausticOptions) { o.Sharpness = 32.0 }},
		{"dispersion-neg", func(o *TexCausticOptions) { o.Dispersion = -0.01; o.DispersionSet = true }},
		{"dispersion-high", func(o *TexCausticOptions) { o.Dispersion = 0.5; o.DispersionSet = true }},
		{"brightness-low", func(o *TexCausticOptions) { o.Brightness = 0.05 }},
		{"brightness-high", func(o *TexCausticOptions) { o.Brightness = 10.0 }},
		{"bad-color", func(o *TexCausticOptions) { o.Color = "#GGGGGG" }},
		{"bad-bg", func(o *TexCausticOptions) { o.BgColor = "nope" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexCausticOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexCaustic(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexCausticFile("", DefaultTexCausticOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
