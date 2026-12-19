package mediatexmagic

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexLavaModesAndSeamlessTiling(t *testing.T) {
	modes := []TexLavaMode{
		TexLavaModeCracked,
		TexLavaModeFlowing,
		TexLavaModeEmbers,
		TexLavaModePlasma,
	}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexLavaOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 5 // odd scale verifies exact integer periodicity

			img, rep, err := GenerateTexLava(opts)
			if err != nil {
				t.Fatalf("GenerateTexLava(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Scale != 5 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MoltenFraction <= 0.02 || rep.MoltenFraction >= 0.98 {
				t.Fatalf("expected balanced molten fraction for %s, got %f", mode, rep.MoltenFraction)
			}

			// Verify exact mathematical periodicity at wrap boundaries u=0 vs u=1 and v=0 vs v=1.
			p, err := tlvaResolve(opts)
			if err != nil {
				t.Fatalf("tlvaResolve(%s): %v", mode, err)
			}
			for i := range 32 {
				tCoord := (float64(i) + 0.5) / 32.0
				m0, h0, d0 := tlvaSample(0.0, tCoord, p)
				m1, h1, d1 := tlvaSample(1.0, tCoord, p)
				if math.Abs(m0-m1) > 1e-12 || math.Abs(h0-h1) > 1e-12 || math.Abs(d0-d1) > 1e-12 {
					t.Fatalf("%s horizontal periodicity mismatch at v=%f: (%f,%f,%f) vs (%f,%f,%f)", mode, tCoord, m0, h0, d0, m1, h1, d1)
				}
				m0, h0, d0 = tlvaSample(tCoord, 0.0, p)
				m1, h1, d1 = tlvaSample(tCoord, 1.0, p)
				if math.Abs(m0-m1) > 1e-12 || math.Abs(h0-h1) > 1e-12 || math.Abs(d0-d1) > 1e-12 {
					t.Fatalf("%s vertical periodicity mismatch at u=%f: (%f,%f,%f) vs (%f,%f,%f)", mode, tCoord, m0, h0, d0, m1, h1, d1)
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom edges:
			// edge wrap difference should be comparable to the mean adjacent interior column/row difference.
			hDiff, vDiff := tlvaSeamMAE(img)

			interiorH := 0.0
			for x := range 127 {
				for y := range 128 {
					oA := y*img.Stride + x*4
					oB := y*img.Stride + (x+1)*4
					interiorH += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
					interiorH += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
					interiorH += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
				}
			}
			interiorH /= 3.0 * 255.0 * 128.0 * 127.0

			interiorV := 0.0
			for y := range 127 {
				for x := range 128 {
					oA := y*img.Stride + x*4
					oB := (y+1)*img.Stride + x*4
					interiorV += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
					interiorV += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
					interiorV += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
				}
			}
			interiorV /= 3.0 * 255.0 * 128.0 * 127.0
			t.Logf("%s seam: hDiff=%.4f (meanInteriorH=%.4f) vDiff=%.4f (meanInteriorV=%.4f) report=%.4f molten=%.4f",
				mode, hDiff, interiorH, vDiff, interiorV, rep.SeamlessEdgeDiff, rep.MoltenFraction)

			if hDiff > interiorH*3.0+0.02 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}
			if vDiff > interiorV*3.0+0.02 {
				t.Fatalf("%s vertical seam discontinuity: edge=%f interior=%f", mode, vDiff, interiorV)
			}
			if hDiff > 0.20 || vDiff > 0.20 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.20 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexLavaEmissiveOnly(t *testing.T) {
	for _, mode := range []TexLavaMode{TexLavaModeCracked, TexLavaModeFlowing, TexLavaModeEmbers, TexLavaModePlasma} {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexLavaOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.EmissiveOnly = true

			img, rep, err := GenerateTexLava(opts)
			if err != nil {
				t.Fatalf("GenerateTexLava emissive (%s): %v", mode, err)
			}
			if !rep.EmissiveOnly || rep.HeightMap {
				t.Fatalf("unexpected flags in report: %+v", rep)
			}

			blackPixels := 0
			glowPixels := 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b := img.Pix[i+0], img.Pix[i+1], img.Pix[i+2]
				if r == 0 && g == 0 && b == 0 {
					blackPixels++
				} else if r > 120 || g > 120 || b > 120 {
					glowPixels++
				}
			}
			if blackPixels == 0 {
				t.Fatalf("%s emissive: expected pure black (#000000) cooled crust pixels", mode)
			}
			if glowPixels == 0 {
				t.Fatalf("%s emissive: expected bright glowing fissure pixels", mode)
			}
		})
	}
}

func TestTexLavaHeightMapGrayscale(t *testing.T) {
	for _, mode := range []TexLavaMode{TexLavaModeCracked, TexLavaModeFlowing, TexLavaModeEmbers, TexLavaModePlasma} {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexLavaOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexLava(opts)
			if err != nil {
				t.Fatalf("GenerateTexLava heightmap (%s): %v", mode, err)
			}
			if !rep.HeightMap || rep.EmissiveOnly {
				t.Fatalf("unexpected flags in report: %+v", rep)
			}

			minVal := uint8(255)
			maxVal := uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b := img.Pix[i+0], img.Pix[i+1], img.Pix[i+2]
				if r != g || g != b {
					t.Fatalf("%s heightmap: non-grayscale pixel (%d, %d, %d)", mode, r, g, b)
				}
				if r < minVal {
					minVal = r
				}
				if r > maxVal {
					maxVal = r
				}
			}
			if int(maxVal)-int(minVal) < 60 {
				t.Fatalf("%s heightmap: expected meaningful height dynamic range, got [%d, %d]", mode, minVal, maxVal)
			}
		})
	}
}

func TestTexLavaHeatIncreasesMoltenFraction(t *testing.T) {
	for _, mode := range []TexLavaMode{TexLavaModeCracked, TexLavaModeFlowing, TexLavaModeEmbers, TexLavaModePlasma} {
		t.Run(string(mode), func(t *testing.T) {
			low := DefaultTexLavaOptions()
			low.Width = 96
			low.Height = 96
			low.Mode = mode
			low.Heat = 0.2

			high := low
			high.Heat = 0.9

			_, repLow, err := GenerateTexLava(low)
			if err != nil {
				t.Fatalf("low heat: %v", err)
			}
			_, repHigh, err := GenerateTexLava(high)
			if err != nil {
				t.Fatalf("high heat: %v", err)
			}
			if repHigh.MoltenFraction <= repLow.MoltenFraction {
				t.Fatalf("%s: expected higher heat to increase MoltenFraction (low=%f, high=%f)",
					mode, repLow.MoltenFraction, repHigh.MoltenFraction)
			}
		})
	}
}

func TestTexLavaDeterminismAndFileOutput(t *testing.T) {
	opts := DefaultTexLavaOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexLava(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexLava(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	imgC, _, err := GenerateTexLava(optsDiff)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "lava.png")
	fileRep, err := GenerateTexLavaFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexLavaFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexLavaInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexLavaOptions)
	}{
		{"unknown-mode", func(o *TexLavaOptions) { o.Mode = "magma-invalid" }},
		{"width-small", func(o *TexLavaOptions) { o.Width = 8 }},
		{"width-large", func(o *TexLavaOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexLavaOptions) { o.Height = 4 }},
		{"height-large", func(o *TexLavaOptions) { o.Height = 5000 }},
		{"scale-small", func(o *TexLavaOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexLavaOptions) { o.Scale = 64 }},
		{"heat-low", func(o *TexLavaOptions) { o.Heat = 0.01 }},
		{"heat-high", func(o *TexLavaOptions) { o.Heat = 1.5 }},
		{"heat-nan", func(o *TexLavaOptions) { o.Heat = math.NaN() }},
		{"warp-neg", func(o *TexLavaOptions) { o.Warp = -0.1; o.WarpSet = true }},
		{"warp-high", func(o *TexLavaOptions) { o.Warp = 8.0; o.WarpSet = true }},
		{"crust-low", func(o *TexLavaOptions) { o.CrustWidth = 0.01 }},
		{"crust-high", func(o *TexLavaOptions) { o.CrustWidth = 0.99 }},
		{"emissive-and-heightmap", func(o *TexLavaOptions) { o.EmissiveOnly = true; o.HeightMap = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexLavaOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexLava(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexLavaFile("", DefaultTexLavaOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
