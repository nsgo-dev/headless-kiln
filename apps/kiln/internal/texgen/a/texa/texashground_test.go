package texa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexAshGroundAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tashgReport, len(tashgStyles))

	for _, style := range tashgStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "ashground",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tashgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 3 || doc.Wear != 0.45 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: contrastStdDev=%.4f unexpectedly flat", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness < 0.55 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style %s: meanRoughness=%.4f out of expected range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.10 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of expected range", style, doc.MeanAO)
			}

			expectedPaths := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, got := range expectedPaths {
				want := filepath.Join(outDir, name)
				if got != want {
					t.Fatalf("path %s: got %q, want %q", name, got, want)
				}
				img := clikittest.ReadNRGBA(t, got)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", name, img.Bounds())
				}
				switch name {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("%s: expected outward tangent-space normal Z >= 128, got %d", name, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.tashgReport
		})
	}

	if reports["embers"].EmberFraction <= 0.005 {
		t.Fatalf("expected embers style to contain smoldering ember pockets, got emberFraction=%.4f", reports["embers"].EmberFraction)
	}
	if reports["volcanic"].EmberFraction != 0 || reports["wildfire"].EmberFraction != 0 {
		t.Fatalf("expected volcanic and wildfire to have 0 emberFraction, got volcanic=%.4f wildfire=%.4f",
			reports["volcanic"].EmberFraction, reports["wildfire"].EmberFraction)
	}
	if reports["volcanic"].MeanRoughness <= reports["embers"].MeanRoughness {
		t.Fatalf("expected dusty volcanic ash roughness (%.4f) > charcoal embers roughness (%.4f)",
			reports["volcanic"].MeanRoughness, reports["embers"].MeanRoughness)
	}

	// Text output mode check.
	textDir := filepath.Join(dir, "textmode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "ashground",
		"-o", textDir,
		"-style", "wildfire",
		"-size", "32",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=wildfire") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexAshGroundDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{outA, "77"},
		{outB, "77"},
		{outC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "ashground",
			"-o", tc.dir,
			"-style", "embers",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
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
		bC, err := os.ReadFile(filepath.Join(outC, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s: expected deterministic byte-identical output for same seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s: expected distinct output for different seeds", name)
		}
	}

	// Verify seamless toroidal continuity on height and albedo for all styles.
	for _, style := range tashgStyles {
		maps, err := tashgSynthesize(tashgOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.4,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tashgSynthesize(%s): %v", style, err)
		}
		lrDiff := tashgMeanColDiff(maps.height, 0, 127)
		interiorLR := tashgAvgInteriorColDiff(maps.height)
		if lrDiff > interiorLR*1.6+4.0 {
			t.Fatalf("style %s: horizontal height seam discontinuity edge=%.2f avgInterior=%.2f", style, lrDiff, interiorLR)
		}
		tbDiff := tashgMeanRowDiff(maps.height, 0, 127)
		interiorTB := tashgAvgInteriorRowDiff(maps.height)
		if tbDiff > interiorTB*1.6+4.0 {
			t.Fatalf("style %s: vertical height seam discontinuity edge=%.2f avgInterior=%.2f", style, tbDiff, interiorTB)
		}
		if maps.report.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f exceeds 0.12", style, maps.report.SeamlessEdgeDiff)
		}
	}
}

func TestTexAshGroundWearAndTintVariations(t *testing.T) {
	// Wear variation should visibly alter ash/cinder/ember distribution.
	for _, style := range tashgStyles {
		lowWear, err := tashgSynthesize(tashgOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.05, Seed: 15})
		if err != nil {
			t.Fatalf("lowWear %s: %v", style, err)
		}
		highWear, err := tashgSynthesize(tashgOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.95, Seed: 15})
		if err != nil {
			t.Fatalf("highWear %s: %v", style, err)
		}
		if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
			t.Fatalf("style %s: expected -wear to modify albedo output", style)
		}
		if bytes.Equal(lowWear.height.Pix, highWear.height.Pix) {
			t.Fatalf("style %s: expected -wear to modify height output", style)
		}
	}

	// Tint variation should shift channel dominance appropriately.
	redMaps, err := tashgSynthesize(tashgOptions{Style: "volcanic", Width: 64, Height: 64, Repeat: 3, Tint: "#D94436", Wear: 0.3, Seed: 11})
	if err != nil {
		t.Fatalf("red tint: %v", err)
	}
	blueMaps, err := tashgSynthesize(tashgOptions{Style: "volcanic", Width: 64, Height: 64, Repeat: 3, Tint: "#365FD9", Wear: 0.3, Seed: 11})
	if err != nil {
		t.Fatalf("blue tint: %v", err)
	}
	rR, rG, rB := tashgMeanRGB(redMaps.albedo)
	bR, bG, bB := tashgMeanRGB(blueMaps.albedo)
	if rR <= rB*1.15 || rR <= rG*1.10 {
		t.Fatalf("expected red tint to emphasize R channel, got R=%.1f G=%.1f B=%.1f", rR, rG, rB)
	}
	if bB <= bR*1.15 || bB <= bG*1.05 {
		t.Fatalf("expected blue tint to emphasize B channel, got R=%.1f G=%.1f B=%.1f", bR, bG, bB)
	}
}

func TestTexAshGroundCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "ashground"},
		{"gen", "tex", "ashground", "extra-arg", "-o", outDir},
		{"gen", "tex", "ashground", "-style", "unknown", "-o", outDir},
		{"gen", "tex", "ashground", "-size", "8", "-o", outDir},
		{"gen", "tex", "ashground", "-size", "8192", "-o", outDir},
		{"gen", "tex", "ashground", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "ashground", "-repeat", "32", "-o", outDir},
		{"gen", "tex", "ashground", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "ashground", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "ashground", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "ashground", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tashgMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tashgMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tashgAvgInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tashgMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tashgAvgInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tashgMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}

func tashgMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var r, g, b float64
	n := float64(len(img.Pix) / 4)
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i])
		g += float64(img.Pix[i+1])
		b += float64(img.Pix[i+2])
	}
	return r / n, g / n, b / n
}
