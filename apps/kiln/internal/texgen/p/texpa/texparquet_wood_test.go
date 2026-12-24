package texpa

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexParquetWoodCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanRough := make(map[string]float64, len(tprqwStyles))
	meanLuma := make(map[string]float64, len(tprqwStyles))

	for _, style := range tprqwPatternNames {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "parquet_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "parquet", "-pattern", "oak-herringbone",
				"-o", outDir,
				"-pattern", style,
				"-size", "64",
				"-scale", "2",
				"-wear", "0.25",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tprqwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != tprqwPatternValues[style] || doc.Repeat != 2 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.005 {
				t.Fatalf("style %s: contrastStdDev=%.4f unexpectedly flat", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.1 || doc.MeanHeight >= 0.99 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			expectedPaths := map[string]string{
				"albedo":    filepath.Join(outDir, "albedo.png"),
				"normal":    filepath.Join(outDir, "normal.png"),
				"roughness": filepath.Join(outDir, "roughness.png"),
				"ao":        filepath.Join(outDir, "ao.png"),
				"height":    filepath.Join(outDir, "height.png"),
			}
			if doc.Albedo != expectedPaths["albedo"] ||
				doc.Normal != expectedPaths["normal"] ||
				doc.Roughness != expectedPaths["roughness"] ||
				doc.AO != expectedPaths["ao"] ||
				doc.Height != expectedPaths["height"] {
				t.Fatalf("unexpected output map paths: %+v", doc)
			}

			albedo := tprqwReadPNG(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo bounds=%v, want 64x64", albedo.Bounds())
			}

			normal := tprqwReadPNG(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal bounds=%v, want 64x64", normal.Bounds())
			}
			var nonFlatNormals int
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("normal map has non-positive Z channel: B=%d", normal.Pix[i+2])
				}
				if normal.Pix[i] != 128 || normal.Pix[i+1] != 128 {
					nonFlatNormals++
				}
			}
			if nonFlatNormals == 0 {
				t.Fatalf("style %s: expected non-flat normal map relief", style)
			}

			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tprqwReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", p, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
					if img.Pix[i+3] != 255 {
						t.Fatalf("%s expected opaque alpha 255, got %d", p, img.Pix[i+3])
					}
				}
			}

			meanRough[tprqwPatternValues[style]] = doc.MeanRoughness
			meanLuma[tprqwPatternValues[style]] = doc.MeanLuminance
		})
	}

	// Physical style differentiation:
	// - chevron walnut lacquer is glossier than satin herringbone oak and aged Versailles
	// - chevron dark walnut is darker than honey-oak herringbone
	// - aged Versailles is rougher than satin herringbone oak
	if meanRough["chevron"] >= meanRough["herringbone"]-0.08 {
		t.Fatalf("expected glossy chevron roughness (%.4f) < herringbone (%.4f) - 0.08",
			meanRough["chevron"], meanRough["herringbone"])
	}
	if meanRough["versailles"] <= meanRough["herringbone"]+0.08 {
		t.Fatalf("expected aged versailles roughness (%.4f) > herringbone (%.4f) + 0.08",
			meanRough["versailles"], meanRough["herringbone"])
	}
	if meanLuma["chevron"] >= meanLuma["herringbone"]-0.12 {
		t.Fatalf("expected dark walnut chevron luminance (%.4f) < honey-oak herringbone (%.4f) - 0.12",
			meanLuma["chevron"], meanLuma["herringbone"])
	}

	// Plain text output mode check.
	textOut := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "parquet", "-pattern", "oak-herringbone",
		"-o", textOut,
		"-pattern", "walnut-chevron",
		"-size", "32",
		"-scale", "1",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOut) || !strings.Contains(stdout.String(), "style=walnut-chevron") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexParquetWoodDeterminismAndSeamlessness(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{outA, "123"},
		{outB, "123"},
		{outC, "124"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "parquet", "-pattern", "oak-herringbone",
			"-o", tc.outDir,
			"-pattern", "oak-herringbone",
			"-size", "64",
			"-scale", "2",
			"-wear", "0.35",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s is not byte-identical for same seed", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(outA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("expected different seeds to produce distinct albedo textures")
	}

	// Verify seamless wrap continuity across all 3 styles.
	for _, style := range tprqwStyles {
		maps, err := tprqwSynthesize(tprqwOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 2,
			Wear:   0.3,
			Seed:   77,
		})
		if err != nil {
			t.Fatalf("tprqwSynthesize(%s): %v", style, err)
		}
		lrDiff := tprqwMeanColDiff(maps.height, 0, 63)
		lrInterior := tprqwMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrDiff-lrInterior) > 12.0 {
			t.Fatalf("style %s: horizontal wrap discontinuity edge=%.2f interior=%.2f", style, lrDiff, lrInterior)
		}
		tbDiff := tprqwMeanRowDiff(maps.height, 0, 63)
		tbInterior := tprqwMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbDiff-tbInterior) > 12.0 {
			t.Fatalf("style %s: vertical wrap discontinuity edge=%.2f interior=%.2f", style, tbDiff, tbInterior)
		}
	}
}

func TestTexParquetWoodWearAndTintVariations(t *testing.T) {
	clean, err := tprqwSynthesize(tprqwOptions{
		Style:  "herringbone",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("clean synthesize: %v", err)
	}
	worn, err := tprqwSynthesize(tprqwOptions{
		Style:  "herringbone",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   1.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("worn synthesize: %v", err)
	}
	if worn.meanRoughness <= clean.meanRoughness+0.05 {
		t.Fatalf("expected worn roughness (%.4f) > clean roughness (%.4f) + 0.05",
			worn.meanRoughness, clean.meanRoughness)
	}
	if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
		t.Fatal("expected wear=1.0 to visibly alter albedo relative to wear=0.0")
	}

	tinted, err := tprqwSynthesize(tprqwOptions{
		Style:  "versailles",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "#2B59A8",
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted synthesize: %v", err)
	}
	var sumR, sumG, sumB float64
	for i := 0; i < len(tinted.albedo.Pix); i += 4 {
		sumR += float64(tinted.albedo.Pix[i])
		sumG += float64(tinted.albedo.Pix[i+1])
		sumB += float64(tinted.albedo.Pix[i+2])
	}
	if sumB <= sumR*1.3 || sumB <= sumG*1.1 {
		t.Fatalf("expected blue hex tint to dominate B channel, got R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}
}

func TestTexParquetWoodNonSquare(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "wood")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-size", "64x32", "-o", outDir}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		img := tprqwReadPNG(t, filepath.Join(outDir, name))
		if b := img.Bounds(); b.Dx() != 64 || b.Dy() != 32 {
			t.Errorf("%s is %dx%d, want 64x32", name, b.Dx(), b.Dy())
		}
	}
}

func TestTexParquetWoodCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone"},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "extra-arg", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-pattern", "unknown", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-size", "8", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-size", "8192", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-scale", "0", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-scale", "32", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-color1", "not-hex", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-color1", "#12345", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-height", "64", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-gloss", "0.5", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "oak-herringbone", "-out-height", outDir + ".png", "-o", outDir},
		{"gen", "tex", "parquet", "-pattern", "chevron", "-wear", "0.5", "-o", outDir + ".png"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tprqwReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tprqwMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tprqwMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}
