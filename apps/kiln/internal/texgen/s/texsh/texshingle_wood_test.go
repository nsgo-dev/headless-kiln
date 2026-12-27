package texsh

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

func TestTexWoodShinglesAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	albedos := make(map[string]*image.NRGBA, len(twdshStyles))
	reports := make(map[string]twdshReport, len(twdshStyles))

	for _, style := range twdshStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "shingle",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc twdshResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.02 {
				t.Fatalf("style %s: flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness < 0.45 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, p := range expectedFiles {
				wantPath := filepath.Join(outDir, name)
				if p != wantPath {
					t.Fatalf("style %s: %s path=%q, want %q", style, name, p, wantPath)
				}
				img := twdshReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v, want 64x64", style, name, img.Bounds())
				}
				switch name {
				case "albedo.png":
					albedos[style] = img
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: normal map Z/B=%d < 128", style, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)",
								style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.twdshReport
		})
	}

	// Verify distinct visual character across the 3 styles:
	// Warm honey red-cedar must be noticeably warmer (R - B) than silver-grey weathered shakes.
	cedarWarmth := twdshMeanChannel(albedos["tapered-cedar"], 0) - twdshMeanChannel(albedos["tapered-cedar"], 2)
	weatheredWarmth := twdshMeanChannel(albedos["weathered"], 0) - twdshMeanChannel(albedos["weathered"], 2)
	if cedarWarmth <= weatheredWarmth+25.0 {
		t.Fatalf("expected tapered-cedar (R-B=%.1f) noticeably warmer than weathered silver-grey (R-B=%.1f)",
			cedarWarmth, weatheredWarmth)
	}
	// Weathered shakes should be rougher than satin-matte red cedar shingles.
	if reports["weathered"].MeanRoughness <= reports["tapered-cedar"].MeanRoughness {
		t.Fatalf("expected weathered shakes (rough=%.4f) rougher than milled tapered-cedar (rough=%.4f)",
			reports["weathered"].MeanRoughness, reports["tapered-cedar"].MeanRoughness)
	}
	// Scalloped moss-crested shingles should have clear contrast from overlapping arcs and moss.
	if reports["scalloped"].ContrastStdDev <= 0.03 {
		t.Fatalf("expected scalloped shingles to have strong relief/moss contrast, got %.4f",
			reports["scalloped"].ContrastStdDev)
	}
}

func TestTexWoodShinglesTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "cedar_txt")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "shingle",
		"-o", outDir,
		"-style", "tapered-cedar",
		"-size", "32",
		"-repeat", "3",
		"-wear", "0.25",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outDir) || !strings.Contains(out, "style=tapered-cedar") || !strings.Contains(out, "repeat=3") {
		t.Fatalf("unexpected text output: %q", out)
	}
}

func TestTexWoodShinglesDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "55"},
		{dirB, "55"},
		{dirC, "56"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "shingle",
			"-o", tc.out,
			"-style", "scalloped",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A %s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B %s: %v", name, err)
		}
		cBytes, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read C %s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not byte-identical for identical seeds", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("%s did not change for different seeds", name)
		}
	}

	// Verify seamless toroidal continuity on all 3 styles.
	for _, style := range twdshStyles {
		maps, err := twdshSynthesize(twdshOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Wear:   0.4,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("twdshSynthesize(%s): %v", style, err)
		}
		lrDiff := twdshMeanColDiff(maps.height, 0, 127)
		intLR := twdshMeanAdjacentColDiff(maps.height)
		if lrDiff > intLR+8.0 {
			t.Fatalf("style %s: horizontal seam discontinuity edge=%.2f interior=%.2f", style, lrDiff, intLR)
		}
		tbDiff := twdshMeanRowDiff(maps.height, 0, 127)
		intTB := twdshMeanAdjacentRowDiff(maps.height)
		if tbDiff > intTB+8.0 {
			t.Fatalf("style %s: vertical seam discontinuity edge=%.2f interior=%.2f", style, tbDiff, intTB)
		}
		if maps.report.SeamDiff > 0.08 {
			t.Fatalf("style %s: albedo SeamDiff=%.4f exceeds 0.08", style, maps.report.SeamDiff)
		}
	}
}

func TestTexWoodShinglesWearAndTintVariations(t *testing.T) {
	// Wear variation on weathered shakes: higher wear widens gaps/splits and lowers AO.
	lowWear, err := twdshSynthesize(twdshOptions{
		Style:  "weathered",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := twdshSynthesize(twdshOptions{
		Style:  "weathered",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatal("expected -wear variation to change albedo")
	}
	if highWear.report.MeanAO >= lowWear.report.MeanAO {
		t.Fatalf("expected high wear AO (%.4f) < low wear AO (%.4f) due to wider gaps and splits",
			highWear.report.MeanAO, lowWear.report.MeanAO)
	}

	// Wear variation on scalloped shingles: higher wear adds more green moss.
	lowMoss, err := twdshSynthesize(twdshOptions{
		Style:  "scalloped",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowMoss: %v", err)
	}
	highMoss, err := twdshSynthesize(twdshOptions{
		Style:  "scalloped",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highMoss: %v", err)
	}
	lowGreen := twdshMeanChannel(lowMoss.albedo, 1) - twdshMeanChannel(lowMoss.albedo, 0)
	highGreen := twdshMeanChannel(highMoss.albedo, 1) - twdshMeanChannel(highMoss.albedo, 0)
	if highGreen <= lowGreen+4.0 {
		t.Fatalf("expected higher wear on scalloped to increase moss greenness (low G-R=%.2f high G-R=%.2f)",
			lowGreen, highGreen)
	}

	// Tint variation: slate-blue tint should raise B relative to default warm cedar.
	base, err := twdshSynthesize(twdshOptions{
		Style:  "tapered-cedar",
		Width:  48,
		Height: 48,
		Repeat: 4,
		Wear:   0.3,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	tinted, err := twdshSynthesize(twdshOptions{
		Style:  "tapered-cedar",
		Width:  48,
		Height: 48,
		Repeat: 4,
		Tint:   "#2E5FA8",
		Wear:   0.3,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	baseB := twdshMeanChannel(base.albedo, 2)
	tintedB := twdshMeanChannel(tinted.albedo, 2)
	if tintedB <= baseB+25.0 {
		t.Fatalf("expected blue -tint to raise mean B channel (base=%.1f tinted=%.1f)", baseB, tintedB)
	}
}

func TestTexWoodShinglesCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "invalid")
	cases := [][]string{
		{"gen", "tex", "shingle", "-style", "weathered"},
		{"gen", "tex", "shingle", "-style", "weathered", "extra-arg", "-o", outDir},
		{"gen", "tex", "shingle", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-size", "8"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-tint", "not-hex"},
		{"gen", "tex", "shingle", "-style", "weathered", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func twdshReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x, y, img.At(x, y))
		}
	}
	return dst
}

func twdshMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func twdshMeanAdjacentColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += twdshMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func twdshMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func twdshMeanAdjacentRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += twdshMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}

func twdshMeanChannel(img *image.NRGBA, ch int) float64 {
	var sum float64
	n := len(img.Pix) / 4
	for i := ch; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i])
	}
	return sum / float64(n)
}
