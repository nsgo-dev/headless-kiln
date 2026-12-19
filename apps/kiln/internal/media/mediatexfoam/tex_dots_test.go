package mediatexfoam

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestTexDotsAllPatternsAndSeamless(t *testing.T) {
	patterns := []TexDotsPattern{
		TexDotsHexDots,
		TexDotsGridDots,
		TexDotsRings,
		TexDotsStuds,
		TexDotsScatter,
	}

	for _, pat := range patterns {
		t.Run(string(pat), func(t *testing.T) {
			img, rep, err := GenerateTexDots(TexDotsOptions{
				Width:   128,
				Height:  128,
				Pattern: pat,
				Cols:    8,
				Rows:    8,
				Radius:  0.32,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("GenerateTexDots(%s): %v", pat, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Pattern != string(pat) || rep.Width != 128 || rep.Height != 128 || rep.Cols != 8 || rep.Rows != 8 {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.DotCoverage <= 0.02 || rep.DotCoverage >= 0.95 {
				t.Fatalf("%s unexpected dotCoverage: %f", pat, rep.DotCoverage)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s seamlessEdgeDiff too high: %f", pat, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexDotsOddRowsHexSeamless(t *testing.T) {
	for _, pat := range []TexDotsPattern{TexDotsHexDots, TexDotsStuds} {
		_, rep, err := GenerateTexDots(TexDotsOptions{
			Width:   128,
			Height:  128,
			Pattern: pat,
			Cols:    6,
			Rows:    7,
			Radius:  0.32,
		})
		if err != nil {
			t.Fatalf("GenerateTexDots(%s, rows=7): %v", pat, err)
		}
		if rep.Rows != 8 {
			t.Fatalf("%s expected odd rows=7 to normalize to 8 for seamless hex tiling, got %d", pat, rep.Rows)
		}
		if rep.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("%s odd-row seamlessEdgeDiff too high: %f", pat, rep.SeamlessEdgeDiff)
		}
	}
}

func TestTexDotsRadiusChangesCoverage(t *testing.T) {
	_, smallRep, err := GenerateTexDots(TexDotsOptions{
		Width:   128,
		Height:  128,
		Pattern: TexDotsHexDots,
		Cols:    8,
		Rows:    8,
		Radius:  0.14,
	})
	if err != nil {
		t.Fatalf("small radius: %v", err)
	}
	_, largeRep, err := GenerateTexDots(TexDotsOptions{
		Width:   128,
		Height:  128,
		Pattern: TexDotsHexDots,
		Cols:    8,
		Rows:    8,
		Radius:  0.42,
	})
	if err != nil {
		t.Fatalf("large radius: %v", err)
	}
	if largeRep.DotCoverage <= smallRep.DotCoverage*2.0 {
		t.Fatalf("expected larger radius to substantially increase coverage: small=%f large=%f", smallRep.DotCoverage, largeRep.DotCoverage)
	}
}

func TestTexDotsTransparentAlpha(t *testing.T) {
	img, rep, err := GenerateTexDots(TexDotsOptions{
		Width:       96,
		Height:      96,
		Pattern:     TexDotsGridDots,
		Cols:        6,
		Rows:        6,
		Radius:      0.30,
		Transparent: true,
	})
	if err != nil {
		t.Fatalf("transparent: %v", err)
	}
	if rep.SeamlessEdgeDiff > 0.12 {
		t.Fatalf("transparent seamlessEdgeDiff too high: %f", rep.SeamlessEdgeDiff)
	}

	transparentPx := 0
	opaquePx := 0
	for i := 0; i < len(img.Pix); i += 4 {
		a := img.Pix[i+3]
		if a == 0 {
			transparentPx++
		} else if a == 255 {
			opaquePx++
		}
	}
	if transparentPx == 0 || opaquePx == 0 {
		t.Fatalf("expected both transparent background and opaque dot pixels, got transparent=%d opaque=%d", transparentPx, opaquePx)
	}
}

func TestTexDotsHeightMapGrayscale(t *testing.T) {
	for _, pat := range []TexDotsPattern{TexDotsHexDots, TexDotsRings, TexDotsStuds, TexDotsScatter} {
		img, rep, err := GenerateTexDots(TexDotsOptions{
			Width:     96,
			Height:    96,
			Pattern:   pat,
			Cols:      6,
			Rows:      6,
			Radius:    0.34,
			HeightMap: true,
			Seed:      7,
		})
		if err != nil {
			t.Fatalf("heightmap %s: %v", pat, err)
		}
		if !rep.HeightMap {
			t.Fatalf("%s expected report.HeightMap=true", pat)
		}
		var minV uint8 = 255
		var maxV uint8 = 0
		for i := 0; i < len(img.Pix); i += 4 {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b {
				t.Fatalf("%s heightmap pixel not grayscale: (%d,%d,%d)", pat, r, g, b)
			}
			if a != 255 {
				t.Fatalf("%s heightmap alpha must be 255, got %d", pat, a)
			}
			if r < minV {
				minV = r
			}
			if r > maxV {
				maxV = r
			}
		}
		if minV != 0 || maxV < 180 {
			t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", pat, minV, maxV)
		}
	}
}

func TestTexDotsDeterminismAndSeedVariation(t *testing.T) {
	optsA := TexDotsOptions{
		Width:   96,
		Height:  96,
		Pattern: TexDotsScatter,
		Cols:    6,
		Rows:    6,
		Radius:  0.30,
		Seed:    101,
	}
	img1, _, err := GenerateTexDots(optsA)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, _, err := GenerateTexDots(optsA)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected identical pixels for identical options and seed")
	}

	optsB := optsA
	optsB.Seed = 202
	img3, _, err := GenerateTexDots(optsB)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seeds")
	}
}

func TestTexDotsFileAndInvalidOptions(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "dots.png")
	rep, err := GenerateTexDotsFile(outPath, DefaultTexDotsOptions())
	if err != nil {
		t.Fatalf("GenerateTexDotsFile: %v", err)
	}
	if rep.Output != outPath || rep.Width != DefaultTexDotsWidth || rep.Height != DefaultTexDotsHeight {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, err := GenerateTexDotsFile("", DefaultTexDotsOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	invalidCases := []struct {
		name string
		opts TexDotsOptions
	}{
		{"bad pattern", TexDotsOptions{Pattern: "polka"}},
		{"small width", TexDotsOptions{Width: 8}},
		{"large width", TexDotsOptions{Width: 8192}},
		{"small height", TexDotsOptions{Height: 4}},
		{"small cols", TexDotsOptions{Cols: 1}},
		{"large cols", TexDotsOptions{Cols: 200}},
		{"small rows", TexDotsOptions{Rows: 1}},
		{"large rows", TexDotsOptions{Rows: 256}},
		{"small radius", TexDotsOptions{Radius: 0.01}},
		{"large radius", TexDotsOptions{Radius: 0.60}},
		{"negative softness", TexDotsOptions{Softness: -0.1, SoftnessSet: true}},
		{"large softness", TexDotsOptions{Softness: 0.9, SoftnessSet: true}},
		{"bad dot color", TexDotsOptions{DotColor: "#GGGGGG"}},
		{"bad bg color", TexDotsOptions{BgColor: "not-a-color"}},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := GenerateTexDots(tc.opts); err == nil {
				t.Fatalf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
