package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexBarkParsers(t *testing.T) {
	species := ListTexBarkSpecies()
	if len(species) != 5 {
		t.Fatalf("expected 5 species, got %d: %v", len(species), species)
	}
	for _, name := range species {
		parsed, err := ParseTexBarkSpecies("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexBarkSpecies(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexBarkSpecies(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexBarkSpecies("maple"); err == nil {
		t.Fatalf("expected error for unknown species")
	}
}

func TestTexBarkAllSpecies(t *testing.T) {
	lumaBySpecies := make(map[string]float64, 5)
	var prevPix []byte

	for _, name := range ListTexBarkSpecies() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexBarkOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Species = TexBarkSpecies(name)
			opts.Scale = 6
			opts.Depth = 0.75
			opts.Seed = 11

			img, report, err := GenerateTexBark(opts)
			if err != nil {
				t.Fatalf("GenerateTexBark(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image bounds: %v", img.Bounds())
			}
			if report.Species != name || report.Scale != 6 || report.HeightMap || report.Moss != 0 {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MeanLuminance <= 0.03 || report.MeanLuminance >= 0.96 {
				t.Fatalf("%s unexpected mean luminance: %.4f", name, report.MeanLuminance)
			}
			if prevPix != nil && bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("species %s produced identical pixels to previous species", name)
			}
			prevPix = append(prevPix[:0], img.Pix...)
			lumaBySpecies[name] = report.MeanLuminance

			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i+3] != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, img.Pix[i+3])
				}
			}
		})
	}

	if !(lumaBySpecies["birch"] > lumaBySpecies["oak"] && lumaBySpecies["oak"] > lumaBySpecies["charred"]) {
		t.Fatalf("unexpected species luminance ordering: %+v", lumaBySpecies)
	}
}

func TestTexBarkSeamlessTiling(t *testing.T) {
	for _, name := range ListTexBarkSpecies() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexBarkOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Species = TexBarkSpecies(name)
			opts.Scale = 6
			opts.Moss = 0.35
			opts.Seed = 23

			p, err := tbarkResolveParams(opts)
			if err != nil {
				t.Fatalf("tbarkResolveParams(%s) failed: %v", name, err)
			}

			// Exact analytical periodicity check on [0, 1)^2 wrap boundaries.
			for i := range 32 {
				s := (float64(i) + 0.5) / 32.0
				c0, h0, _ := tbarkEvalSpecies(p, 0.0, s)
				c1, h1, _ := tbarkEvalSpecies(p, 1.0, s)
				if math.Abs(h0-h1) > 1e-12 || math.Abs(c0[0]-c1[0]) > 1e-12 || math.Abs(c0[1]-c1[1]) > 1e-12 || math.Abs(c0[2]-c1[2]) > 1e-12 {
					t.Fatalf("%s horizontal wrap mismatch at v=%.3f: %v/%.6f vs %v/%.6f", name, s, c0, h0, c1, h1)
				}
				c0, h0, _ = tbarkEvalSpecies(p, s, 0.0)
				c1, h1, _ = tbarkEvalSpecies(p, s, 1.0)
				if math.Abs(h0-h1) > 1e-12 || math.Abs(c0[0]-c1[0]) > 1e-12 || math.Abs(c0[1]-c1[1]) > 1e-12 || math.Abs(c0[2]-c1[2]) > 1e-12 {
					t.Fatalf("%s vertical wrap mismatch at u=%.3f: %v/%.6f vs %v/%.6f", name, s, c0, h0, c1, h1)
				}
			}

			img, report, err := GenerateTexBark(opts)
			if err != nil {
				t.Fatalf("GenerateTexBark(%s) failed: %v", name, err)
			}
			if report.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("%s seamless edge diff too high: %.4f", name, report.SeamlessEdgeDiff)
			}
			hDiff, vDiff := tbarkSeamMAE(img)
			if hDiff > 0.10 || vDiff > 0.10 {
				t.Fatalf("%s seam MAE too high: horiz=%.4f vert=%.4f", name, hDiff, vDiff)
			}
		})
	}
}

func TestTexBarkHeightMapGrayscale(t *testing.T) {
	for _, name := range ListTexBarkSpecies() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexBarkOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Species = TexBarkSpecies(name)
			opts.HeightMap = true
			opts.Seed = 5

			img, report, err := GenerateTexBark(opts)
			if err != nil {
				t.Fatalf("GenerateTexBark(heightmap, %s) failed: %v", name, err)
			}
			if !report.HeightMap {
				t.Fatalf("expected report.HeightMap=true")
			}

			minVal, maxVal := uint8(255), uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s heightmap pixel not grayscale: (%d,%d,%d)", name, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s heightmap pixel alpha not opaque: %d", name, a)
				}
				if r < minVal {
					minVal = r
				}
				if r > maxVal {
					maxVal = r
				}
			}
			if int(maxVal)-int(minVal) < 40 {
				t.Fatalf("%s heightmap has too little dynamic range: min=%d max=%d", name, minVal, maxVal)
			}
		})
	}
}

func TestTexBarkMossShiftsGreen(t *testing.T) {
	speciesList := []TexBarkSpecies{TexBarkOak, TexBarkPine, TexBarkRedwood, TexBarkCharred}
	for _, sp := range speciesList {
		t.Run(string(sp), func(t *testing.T) {
			baseOpts := DefaultTexBarkOptions()
			baseOpts.Width = 96
			baseOpts.Height = 96
			baseOpts.Species = sp
			baseOpts.Moss = 0.0
			baseOpts.Seed = 9

			mossOpts := baseOpts
			mossOpts.Moss = 0.75

			imgBase, _, err := GenerateTexBark(baseOpts)
			if err != nil {
				t.Fatalf("base GenerateTexBark(%s) failed: %v", sp, err)
			}
			imgMoss, reportMoss, err := GenerateTexBark(mossOpts)
			if err != nil {
				t.Fatalf("moss GenerateTexBark(%s) failed: %v", sp, err)
			}
			if reportMoss.Moss != 0.75 {
				t.Fatalf("reportMoss.Moss = %v, want 0.75", reportMoss.Moss)
			}

			baseG, baseExcess := tbarkMeanGreenMetrics(imgBase.Pix)
			mossG, mossExcess := tbarkMeanGreenMetrics(imgMoss.Pix)
			if mossG <= baseG+0.02 {
				t.Fatalf("%s expected moss to increase mean green channel: base=%.4f moss=%.4f", sp, baseG, mossG)
			}
			if mossExcess <= baseExcess+0.04 {
				t.Fatalf("%s expected moss to increase green dominance: base=%.4f moss=%.4f", sp, baseExcess, mossExcess)
			}
		})
	}
}

func tbarkMeanGreenMetrics(pix []byte) (meanG, greenExcess float64) {
	n := float64(len(pix) / 4)
	if n == 0 {
		return 0, 0
	}
	var sumG, sumExcess float64
	for i := 0; i < len(pix); i += 4 {
		r := float64(pix[i+0]) / 255.0
		g := float64(pix[i+1]) / 255.0
		b := float64(pix[i+2]) / 255.0
		sumG += g
		sumExcess += g - 0.5*(r+b)
	}
	return sumG / n, sumExcess / n
}

func TestTexBarkDeterminismAndFileOutput(t *testing.T) {
	opts := DefaultTexBarkOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Species = TexBarkPine
	opts.Moss = 0.3
	opts.Seed = 42

	img1, rep1, err := GenerateTexBark(opts)
	if err != nil {
		t.Fatalf("first GenerateTexBark failed: %v", err)
	}
	img2, rep2, err := GenerateTexBark(opts)
	if err != nil {
		t.Fatalf("second GenerateTexBark failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 43
	img3, _, err := GenerateTexBark(optsDiff)
	if err != nil {
		t.Fatalf("different seed GenerateTexBark failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different pixels")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "bark.png")
	repFile, err := GenerateTexBarkFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexBarkFile failed: %v", err)
	}
	if repFile.Output != outPath {
		t.Fatalf("repFile.Output = %q, want %q", repFile.Output, outPath)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output PNG: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 64 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("unexpected decoded PNG bounds: %v", decoded.Bounds())
	}
}

func TestTexBarkInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts TexBarkOptions
	}{
		{"width too small", TexBarkOptions{Width: 8, Height: 64}},
		{"width too large", TexBarkOptions{Width: 8192, Height: 64}},
		{"height too small", TexBarkOptions{Width: 64, Height: 8}},
		{"height too large", TexBarkOptions{Width: 64, Height: 8192}},
		{"unknown species", TexBarkOptions{Width: 64, Height: 64, Species: "bamboo"}},
		{"scale too small", TexBarkOptions{Width: 64, Height: 64, Scale: 1}},
		{"scale too large", TexBarkOptions{Width: 64, Height: 64, Scale: 64}},
		{"depth too small", TexBarkOptions{Width: 64, Height: 64, Depth: 0.05}},
		{"depth too large", TexBarkOptions{Width: 64, Height: 64, Depth: 1.5}},
		{"depth NaN", TexBarkOptions{Width: 64, Height: 64, Depth: math.NaN()}},
		{"moss negative", TexBarkOptions{Width: 64, Height: 64, Moss: -0.1}},
		{"moss too large", TexBarkOptions{Width: 64, Height: 64, Moss: 1.2}},
		{"moss Inf", TexBarkOptions{Width: 64, Height: 64, Moss: math.Inf(1)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexBark(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexBarkFile("", DefaultTexBarkOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
