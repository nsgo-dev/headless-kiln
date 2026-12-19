package mediatexsandstone

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexRustModesAndSeamlessTiling(t *testing.T) {
	modes := []TexRustMode{TexRustIronRust, TexRustPeelingPaint, TexRustVerdigris, TexRustRainStreaks}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexRustOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6

			img, rep, err := GenerateTexRust(opts)
			if err != nil {
				t.Fatalf("GenerateTexRust(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.MaskOnly {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.ActualRustFraction <= 0.05 || rep.ActualRustFraction >= 0.98 {
				t.Fatalf("expected non-trivial corrosion fraction for %s, got %f", mode, rep.ActualRustFraction)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := trstSeamMAE(img)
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
		})
	}
}

func TestTexRustMaskOnlyGrayscaleInvariant(t *testing.T) {
	modes := []TexRustMode{TexRustIronRust, TexRustPeelingPaint, TexRustVerdigris, TexRustRainStreaks}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexRustOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.MaskOnly = true

			img, rep, err := GenerateTexRust(opts)
			if err != nil {
				t.Fatalf("GenerateTexRust(%s, maskOnly): %v", mode, err)
			}
			if !rep.MaskOnly {
				t.Fatalf("expected MaskOnly=true in report")
			}

			var minV uint8 = 255
			var maxV uint8 = 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s mask pixel not grayscale: rgb=(%d,%d,%d)", mode, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s mask pixel alpha expected 255, got %d", mode, a)
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			if minV >= 60 || maxV <= 190 {
				t.Fatalf("%s mask expected broad dynamic range, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s mask seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexRustCoverageIncreasesActualRustFraction(t *testing.T) {
	modes := []TexRustMode{TexRustIronRust, TexRustPeelingPaint, TexRustVerdigris, TexRustRainStreaks}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			low := DefaultTexRustOptions()
			low.Width = 64
			low.Height = 64
			low.Mode = mode
			low.Coverage = 0.20

			high := low
			high.Coverage = 0.80

			_, repLow, err := GenerateTexRust(low)
			if err != nil {
				t.Fatalf("low coverage: %v", err)
			}
			_, repHigh, err := GenerateTexRust(high)
			if err != nil {
				t.Fatalf("high coverage: %v", err)
			}
			if repHigh.ActualRustFraction <= repLow.ActualRustFraction+0.15 {
				t.Fatalf("%s: expected higher coverage to substantially increase ActualRustFraction, got low=%f high=%f",
					mode, repLow.ActualRustFraction, repHigh.ActualRustFraction)
			}
		})
	}
}

func TestTexRustCustomHexOverrides(t *testing.T) {
	base := DefaultTexRustOptions()
	base.Width = 64
	base.Height = 64
	base.Mode = TexRustIronRust

	imgDefault, _, err := GenerateTexRust(base)
	if err != nil {
		t.Fatalf("default palette: %v", err)
	}

	custom := base
	custom.BaseColor = "#102040"
	custom.RustColor = "#20D050"
	imgCustom, _, err := GenerateTexRust(custom)
	if err != nil {
		t.Fatalf("custom palette: %v", err)
	}
	if bytes.Equal(imgDefault.Pix, imgCustom.Pix) {
		t.Fatalf("expected custom BaseColor/RustColor to change output pixels")
	}

	// Verify green channel increased substantially due to bright green RustColor override.
	meanG := func(pix []byte) float64 {
		sum := 0.0
		for i := 1; i < len(pix); i += 4 {
			sum += float64(pix[i])
		}
		return sum / float64(len(pix)/4)
	}
	if meanG(imgCustom.Pix) <= meanG(imgDefault.Pix)+20.0 {
		t.Fatalf("expected green RustColor override to shift mean green channel upward: default=%.2f custom=%.2f",
			meanG(imgDefault.Pix), meanG(imgCustom.Pix))
	}
}

func TestTexRustDeterminismSeedDripsAndFileOutput(t *testing.T) {
	opts := DefaultTexRustOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexRust(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexRust(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexRust(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	// Explicit Drips=0 differs from default Drips=0.35 when DripsSet is true.
	optsNoDrips := opts
	optsNoDrips.Drips = 0.0
	optsNoDrips.DripsSet = true
	imgNoDrips, _, err := GenerateTexRust(optsNoDrips)
	if err != nil {
		t.Fatalf("drips=0: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgNoDrips.Pix) {
		t.Fatalf("expected drips=0 to differ from default drips")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "rust.png")
	fileRep, err := GenerateTexRustFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexRustFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexRustInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexRustOptions)
	}{
		{"unknown-mode", func(o *TexRustOptions) { o.Mode = "acid" }},
		{"width-small", func(o *TexRustOptions) { o.Width = 8 }},
		{"width-large", func(o *TexRustOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexRustOptions) { o.Height = 4 }},
		{"height-large", func(o *TexRustOptions) { o.Height = 5000 }},
		{"coverage-low", func(o *TexRustOptions) { o.Coverage = 0.01 }},
		{"coverage-high", func(o *TexRustOptions) { o.Coverage = 0.99 }},
		{"coverage-nan", func(o *TexRustOptions) { o.Coverage = math.NaN() }},
		{"scale-neg", func(o *TexRustOptions) { o.Scale = -1 }},
		{"scale-large", func(o *TexRustOptions) { o.Scale = 64 }},
		{"drips-neg", func(o *TexRustOptions) { o.Drips = -0.1; o.DripsSet = true }},
		{"drips-high", func(o *TexRustOptions) { o.Drips = 1.5; o.DripsSet = true }},
		{"drips-inf", func(o *TexRustOptions) { o.Drips = math.Inf(1); o.DripsSet = true }},
		{"bad-base", func(o *TexRustOptions) { o.BaseColor = "#GGGGGG" }},
		{"bad-rust", func(o *TexRustOptions) { o.RustColor = "nope" }},
		{"short-hex", func(o *TexRustOptions) { o.BaseColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexRustOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexRust(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexRustFile("", DefaultTexRustOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
