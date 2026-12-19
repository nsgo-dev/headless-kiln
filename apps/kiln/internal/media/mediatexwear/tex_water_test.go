package mediatexwear

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexWaterModesAndSeamlessTiling(t *testing.T) {
	modes := []TexWaterMode{TexWaterOcean, TexWaterPond, TexWaterToon, TexWaterRapids}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexWaterOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6
			opts.Phase = 0.25

			img, rep, err := GenerateTexWater(opts)
			if err != nil {
				t.Fatalf("GenerateTexWater(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Scale != 6 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.NormalMap || rep.HeightMap {
				t.Fatalf("expected albedo report flags false, got %+v", rep)
			}
			if rep.FoamFraction < 0 || rep.FoamFraction > 1 {
				t.Fatalf("expected FoamFraction in [0,1], got %f", rep.FoamFraction)
			}

			// Verify non-trivial image variance.
			var minLuma, maxLuma float64 = 1.0, 0.0
			for i := 0; i < len(img.Pix); i += 4 {
				luma := (0.2126*float64(img.Pix[i+0]) + 0.7152*float64(img.Pix[i+1]) + 0.0722*float64(img.Pix[i+2])) / 255.0
				if luma < minLuma {
					minLuma = luma
				}
				if luma > maxLuma {
					maxLuma = luma
				}
			}
			if maxLuma-minLuma < 0.05 {
				t.Fatalf("%s: expected non-trivial water shading variation, got min=%f max=%f", mode, minLuma, maxLuma)
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := twtrSeamMAE(img)
			if hDiff > 0.12 || vDiff > 0.12 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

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

func TestTexWaterPeriodicPhaseContinuity(t *testing.T) {
	modes := []TexWaterMode{TexWaterOcean, TexWaterPond, TexWaterToon, TexWaterRapids}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts0 := DefaultTexWaterOptions()
			opts0.Width = 64
			opts0.Height = 64
			opts0.Mode = mode
			opts0.Phase = 0.0

			opts1 := opts0
			opts1.Phase = 1.0

			optsMid := opts0
			optsMid.Phase = 0.5

			img0, _, err := GenerateTexWater(opts0)
			if err != nil {
				t.Fatalf("phase 0: %v", err)
			}
			img1, _, err := GenerateTexWater(opts1)
			if err != nil {
				t.Fatalf("phase 1: %v", err)
			}
			imgMid, _, err := GenerateTexWater(optsMid)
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

func TestTexWaterNormalMapAndHeightMap(t *testing.T) {
	// Tangent-space normal map check across modes.
	for _, mode := range []TexWaterMode{TexWaterOcean, TexWaterPond, TexWaterToon, TexWaterRapids} {
		t.Run("normal-"+string(mode), func(t *testing.T) {
			opts := DefaultTexWaterOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Mode = mode
			opts.NormalMap = true

			img, rep, err := GenerateTexWater(opts)
			if err != nil {
				t.Fatalf("GenerateTexWater normal map (%s): %v", mode, err)
			}
			if !rep.NormalMap || rep.HeightMap {
				t.Fatalf("unexpected normal map report flags: %+v", rep)
			}

			var nonFlat int
			for i := 0; i < len(img.Pix); i += 4 {
				r := img.Pix[i+0]
				g := img.Pix[i+1]
				b := img.Pix[i+2]
				if b <= 128 {
					t.Fatalf("%s: expected positive tangent-space Z (B > 128), got RGB=(%d,%d,%d)", mode, r, g, b)
				}
				nx := (float64(r)/255.0)*2.0 - 1.0
				ny := (float64(g)/255.0)*2.0 - 1.0
				nz := (float64(b)/255.0)*2.0 - 1.0
				length := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if math.Abs(length-1.0) > 0.04 {
					t.Fatalf("%s: expected unit-length normal, got len=%f for RGB=(%d,%d,%d)", mode, length, r, g, b)
				}
				if r != 128 || g != 128 {
					nonFlat++
				}
			}
			if nonFlat == 0 {
				t.Fatalf("%s: expected non-flat normal map", mode)
			}

			// Normal map must also wrap seamlessly.
			hDiff, vDiff := twtrSeamMAE(img)
			if hDiff > 0.12 || vDiff > 0.12 {
				t.Fatalf("%s normal map seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
		})
	}

	// Heightmap grayscale invariant check.
	opts := DefaultTexWaterOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexWaterOcean
	opts.HeightMap = true

	img, rep, err := GenerateTexWater(opts)
	if err != nil {
		t.Fatalf("GenerateTexWater heightmap: %v", err)
	}
	if !rep.HeightMap || rep.NormalMap {
		t.Fatalf("unexpected heightmap report flags: %+v", rep)
	}
	var minV, maxV uint8 = 255, 0
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if r != g || g != b {
			t.Fatalf("expected grayscale heightmap R==G==B, got (%d,%d,%d)", r, g, b)
		}
		if a != 255 {
			t.Fatalf("expected opaque alpha 255, got %d", a)
		}
		if r < minV {
			minV = r
		}
		if r > maxV {
			maxV = r
		}
	}
	if maxV-minV < 20 {
		t.Fatalf("expected dynamic range in heightmap, got min=%d max=%d", minV, maxV)
	}
}

func TestTexWaterDeterminismAndFileOutput(t *testing.T) {
	opts := DefaultTexWaterOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexWater(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexWater(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexWater(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	// Explicit Foam=0 produces zero foam fraction.
	optsNoFoam := opts
	optsNoFoam.Foam = 0
	optsNoFoam.FoamSet = true
	_, repNoFoam, err := GenerateTexWater(optsNoFoam)
	if err != nil {
		t.Fatalf("no foam: %v", err)
	}
	if repNoFoam.FoamFraction != 0 {
		t.Fatalf("expected FoamFraction=0 when Foam=0, got %f", repNoFoam.FoamFraction)
	}

	outPath := filepath.Join(t.TempDir(), "sub", "water.png")
	fileRep, err := GenerateTexWaterFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexWaterFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexWaterInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexWaterOptions)
	}{
		{"unknown-mode", func(o *TexWaterOptions) { o.Mode = "lava" }},
		{"width-small", func(o *TexWaterOptions) { o.Width = 8 }},
		{"width-large", func(o *TexWaterOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexWaterOptions) { o.Height = 4 }},
		{"height-large", func(o *TexWaterOptions) { o.Height = 5000 }},
		{"scale-small", func(o *TexWaterOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexWaterOptions) { o.Scale = 64 }},
		{"phase-nan", func(o *TexWaterOptions) { o.Phase = math.NaN() }},
		{"phase-inf", func(o *TexWaterOptions) { o.Phase = math.Inf(1) }},
		{"choppiness-neg", func(o *TexWaterOptions) { o.Choppiness = -0.1; o.ChoppinessSet = true }},
		{"choppiness-high", func(o *TexWaterOptions) { o.Choppiness = 1.5; o.ChoppinessSet = true }},
		{"foam-neg", func(o *TexWaterOptions) { o.Foam = -0.1; o.FoamSet = true }},
		{"foam-high", func(o *TexWaterOptions) { o.Foam = 1.2; o.FoamSet = true }},
		{"normal-and-height", func(o *TexWaterOptions) { o.NormalMap = true; o.HeightMap = true }},
		{"bad-deep-color", func(o *TexWaterOptions) { o.DeepColor = "#GGGGGG" }},
		{"bad-shallow-color", func(o *TexWaterOptions) { o.ShallowColor = "nope" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWaterOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexWater(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexWaterFile("", DefaultTexWaterOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
