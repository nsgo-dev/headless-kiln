package mediatexheight2normal

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexGlassModesAndSeamlessTiling(t *testing.T) {
	modes := []TexGlassMode{TexGlassRaindrops, TexGlassFrosted, TexGlassFluted, TexGlassShattered}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGlassOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 8

			img, rep, err := GenerateTexGlass(opts)
			if err != nil {
				t.Fatalf("GenerateTexGlass(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 128 || rep.Height != 128 || rep.Scale != 8 || rep.NormalMap || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.08 || rep.MeanLuminance >= 0.98 {
				t.Fatalf("expected non-trivial mean luminance for %s, got %f", mode, rep.MeanLuminance)
			}

			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			hDiff, vDiff := tglsSeamMAE(img)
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
			if hDiff > interiorH*3.5+0.03 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}
		})
	}
}

func TestTexGlassPhasePeriodicContinuity(t *testing.T) {
	modes := []TexGlassMode{TexGlassRaindrops, TexGlassFrosted, TexGlassFluted, TexGlassShattered}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			p0 := DefaultTexGlassOptions()
			p0.Width = 64
			p0.Height = 64
			p0.Mode = mode
			p0.Scale = 6
			p0.Phase = 0.0

			p1 := p0
			p1.Phase = 1.0

			img0, rep0, err := GenerateTexGlass(p0)
			if err != nil {
				t.Fatalf("phase 0: %v", err)
			}
			img1, rep1, err := GenerateTexGlass(p1)
			if err != nil {
				t.Fatalf("phase 1: %v", err)
			}
			if !bytes.Equal(img0.Pix, img1.Pix) {
				t.Fatalf("%s: expected phase=0 and phase=1 to be bit-exact identical", mode)
			}
			if rep0.Phase != 0 || rep1.Phase != 0 {
				t.Fatalf("%s: expected wrapped phase 0, got %f and %f", mode, rep0.Phase, rep1.Phase)
			}

			// Mid-cycle phase should scroll the animated pattern.
			pMid := p0
			pMid.Phase = 0.35
			imgMid, repMid, err := GenerateTexGlass(pMid)
			if err != nil {
				t.Fatalf("phase 0.35: %v", err)
			}
			if math.Abs(repMid.Phase-0.35) > 1e-6 {
				t.Fatalf("%s: expected report phase 0.35, got %f", mode, repMid.Phase)
			}
			if bytes.Equal(img0.Pix, imgMid.Pix) {
				t.Fatalf("%s: expected phase=0.35 to differ from phase=0", mode)
			}
		})
	}
}

func TestTexGlassNormalMapUnitPositiveZ(t *testing.T) {
	modes := []TexGlassMode{TexGlassRaindrops, TexGlassFrosted, TexGlassFluted, TexGlassShattered}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGlassOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.Scale = 8
			opts.NormalMap = true

			img, rep, err := GenerateTexGlass(opts)
			if err != nil {
				t.Fatalf("GenerateTexGlass(%s, normalMap): %v", mode, err)
			}
			if !rep.NormalMap || rep.HeightMap {
				t.Fatalf("unexpected normalMap report flags: %+v", rep)
			}

			nonFlat := 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("%s normal map alpha expected 255, got %d", mode, a)
				}
				if b <= 128 {
					t.Fatalf("%s normal map expected B > 128 (positive Z), got rgb=(%d,%d,%d)", mode, r, g, b)
				}
				nx := float64(r)/255.0*2.0 - 1.0
				ny := float64(g)/255.0*2.0 - 1.0
				nz := float64(b)/255.0*2.0 - 1.0
				length := math.Sqrt(nx*nx + ny*ny + nz*nz)
				if math.Abs(length-1.0) > 0.04 {
					t.Fatalf("%s normal map pixel not unit length: rgb=(%d,%d,%d) len=%f", mode, r, g, b, length)
				}
				if math.Abs(nx) > 0.05 || math.Abs(ny) > 0.05 {
					nonFlat++
				}
			}
			if nonFlat < 200 {
				t.Fatalf("%s normal map expected non-flat surface relief, got only %d tilted pixels", mode, nonFlat)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s normal map seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexGlassHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexGlassMode{TexGlassRaindrops, TexGlassFrosted, TexGlassFluted, TexGlassShattered}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGlassOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.Scale = 8
			opts.HeightMap = true

			img, rep, err := GenerateTexGlass(opts)
			if err != nil {
				t.Fatalf("GenerateTexGlass(%s, heightMap): %v", mode, err)
			}
			if !rep.HeightMap || rep.NormalMap {
				t.Fatalf("unexpected heightMap report flags: %+v", rep)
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

func TestTexGlassDeterminismTintAndFileOutput(t *testing.T) {
	opts := DefaultTexGlassOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexGlass(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexGlass(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexGlass(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	optsWarm := opts
	optsWarm.Tint = "#F59E0B"
	imgWarm, _, err := GenerateTexGlass(optsWarm)
	if err != nil {
		t.Fatalf("warm tint: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgWarm.Pix) {
		t.Fatalf("expected custom tint to change output pixels")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "rain_glass.png")
	fileRep, err := GenerateTexGlassFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexGlassFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexGlassInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexGlassOptions)
	}{
		{"unknown-mode", func(o *TexGlassOptions) { o.Mode = "stained" }},
		{"width-small", func(o *TexGlassOptions) { o.Width = 16 }},
		{"width-large", func(o *TexGlassOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexGlassOptions) { o.Height = 16 }},
		{"height-large", func(o *TexGlassOptions) { o.Height = 5000 }},
		{"scale-one", func(o *TexGlassOptions) { o.Scale = 1 }},
		{"scale-neg", func(o *TexGlassOptions) { o.Scale = -2 }},
		{"scale-large", func(o *TexGlassOptions) { o.Scale = 128 }},
		{"density-low", func(o *TexGlassOptions) { o.Density = 0.05 }},
		{"density-neg", func(o *TexGlassOptions) { o.Density = -0.2 }},
		{"density-high", func(o *TexGlassOptions) { o.Density = 1.5 }},
		{"density-nan", func(o *TexGlassOptions) { o.Density = math.NaN() }},
		{"phase-nan", func(o *TexGlassOptions) { o.Phase = math.NaN() }},
		{"phase-inf", func(o *TexGlassOptions) { o.Phase = math.Inf(1) }},
		{"bad-tint", func(o *TexGlassOptions) { o.Tint = "#GGGGGG" }},
		{"short-tint", func(o *TexGlassOptions) { o.Tint = "#12" }},
		{"both-normal-and-height", func(o *TexGlassOptions) { o.NormalMap = true; o.HeightMap = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexGlassOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexGlass(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexGlassFile("", DefaultTexGlassOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
