package mediatexmagic

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexIceModesAndSeamlessTiling(t *testing.T) {
	modes := []TexIceMode{TexIceGlacier, TexIceFrost, TexIceFrozenLake, TexIceSnowCrust}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexIceOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6

			img, rep, err := GenerateTexIce(opts)
			if err != nil {
				t.Fatalf("GenerateTexIce(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Scale != 6 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.99 {
				t.Fatalf("expected non-trivial mean luminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := ticeSeamMAE(img)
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
			if hDiff > interiorH*3.0+0.025 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}
		})
	}
}

func TestTexIceHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexIceMode{TexIceGlacier, TexIceFrost, TexIceFrozenLake, TexIceSnowCrust}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexIceOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexIce(opts)
			if err != nil {
				t.Fatalf("GenerateTexIce(%s, heightMap): %v", mode, err)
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
					t.Fatalf("%s heightmap pixel alpha expected 255, got %d", mode, a)
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			if int(maxV)-int(minV) < 80 {
				t.Fatalf("%s heightmap expected measurable contrast, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexIceFrostIncreasesMeanLuminance(t *testing.T) {
	modes := []TexIceMode{TexIceGlacier, TexIceFrost, TexIceFrozenLake, TexIceSnowCrust}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			low := DefaultTexIceOptions()
			low.Width = 64
			low.Height = 64
			low.Mode = mode
			low.Frost = 0.05
			low.FrostSet = true

			high := low
			high.Frost = 0.90

			_, repLow, err := GenerateTexIce(low)
			if err != nil {
				t.Fatalf("low frost: %v", err)
			}
			_, repHigh, err := GenerateTexIce(high)
			if err != nil {
				t.Fatalf("high frost: %v", err)
			}
			if repHigh.MeanLuminance <= repLow.MeanLuminance+0.04 {
				t.Fatalf("%s: expected higher frost to increase MeanLuminance, got low=%f high=%f",
					mode, repLow.MeanLuminance, repHigh.MeanLuminance)
			}
		})
	}
}

func TestTexIceCustomHexOverrides(t *testing.T) {
	base := DefaultTexIceOptions()
	base.Width = 64
	base.Height = 64
	base.Mode = TexIceGlacier

	imgDefault, _, err := GenerateTexIce(base)
	if err != nil {
		t.Fatalf("default palette: %v", err)
	}

	custom := base
	custom.DepthColor = "#3B0A45"
	custom.SurfaceColor = "#FF60A0"
	imgCustom, _, err := GenerateTexIce(custom)
	if err != nil {
		t.Fatalf("custom palette: %v", err)
	}
	if bytes.Equal(imgDefault.Pix, imgCustom.Pix) {
		t.Fatalf("expected custom DepthColor/SurfaceColor to change output pixels")
	}

	meanR := func(pix []byte) float64 {
		sum := 0.0
		for i := 0; i < len(pix); i += 4 {
			sum += float64(pix[i])
		}
		return sum / float64(len(pix)/4)
	}
	if meanR(imgCustom.Pix) <= meanR(imgDefault.Pix)+20.0 {
		t.Fatalf("expected warm red/pink override to shift mean red channel upward: default=%.2f custom=%.2f",
			meanR(imgDefault.Pix), meanR(imgCustom.Pix))
	}
}

func TestTexIceDeterminismSeedCracksAndFileOutput(t *testing.T) {
	opts := DefaultTexIceOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexIce(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexIce(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexIce(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	// Explicit Cracks=0 differs from default Cracks=0.55 when CracksSet is true.
	optsNoCracks := opts
	optsNoCracks.Cracks = 0.0
	optsNoCracks.CracksSet = true
	imgNoCracks, repNoCracks, err := GenerateTexIce(optsNoCracks)
	if err != nil {
		t.Fatalf("cracks=0: %v", err)
	}
	if repNoCracks.Cracks != 0 {
		t.Fatalf("expected report Cracks=0, got %f", repNoCracks.Cracks)
	}
	if bytes.Equal(imgA.Pix, imgNoCracks.Pix) {
		t.Fatalf("expected cracks=0 to differ from default cracks")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "glacier.png")
	fileRep, err := GenerateTexIceFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexIceFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexIceInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexIceOptions)
	}{
		{"unknown-mode", func(o *TexIceOptions) { o.Mode = "magma" }},
		{"width-small", func(o *TexIceOptions) { o.Width = 8 }},
		{"width-large", func(o *TexIceOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexIceOptions) { o.Height = 4 }},
		{"height-large", func(o *TexIceOptions) { o.Height = 5000 }},
		{"scale-one", func(o *TexIceOptions) { o.Scale = 1 }},
		{"scale-neg", func(o *TexIceOptions) { o.Scale = -2 }},
		{"scale-large", func(o *TexIceOptions) { o.Scale = 64 }},
		{"cracks-neg", func(o *TexIceOptions) { o.Cracks = -0.1; o.CracksSet = true }},
		{"cracks-high", func(o *TexIceOptions) { o.Cracks = 1.5; o.CracksSet = true }},
		{"cracks-nan", func(o *TexIceOptions) { o.Cracks = math.NaN(); o.CracksSet = true }},
		{"frost-neg", func(o *TexIceOptions) { o.Frost = -0.1; o.FrostSet = true }},
		{"frost-high", func(o *TexIceOptions) { o.Frost = 1.2; o.FrostSet = true }},
		{"frost-inf", func(o *TexIceOptions) { o.Frost = math.Inf(1); o.FrostSet = true }},
		{"bad-depth-color", func(o *TexIceOptions) { o.DepthColor = "#GGGGGG" }},
		{"bad-surface-color", func(o *TexIceOptions) { o.SurfaceColor = "nope" }},
		{"short-hex", func(o *TexIceOptions) { o.DepthColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexIceOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexIce(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexIceFile("", DefaultTexIceOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
