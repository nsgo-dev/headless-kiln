package texpa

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

func TestTexPaintChipCLIOperationsAndMaps(t *testing.T) {
	for _, style := range []string{"industrial", "wood", "military"} {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)

			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "tex", "paintchip",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.5",
				"-seed", "17",
				"-json",
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen tex paintchip (%s) exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tpntcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" ||
				doc.Style != style || doc.Size != 64 || doc.Repeat != 3 ||
				doc.Wear != 0.5 || doc.Seed != 17 || doc.OutDir != outDir {
				t.Fatalf("unexpected doc: %+v", doc)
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
				t.Fatalf("unexpected output paths: %+v", doc)
			}
			if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0.01 ||
				doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MeanHeight <= 0 {
				t.Fatalf("expected non-degenerate PBR metrics for %s, got %+v", style, doc)
			}

			albedo := clikittest.ReadNRGBA(t, expectedPaths["albedo"])
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo unexpected bounds: %v", albedo.Bounds())
			}

			normal := clikittest.ReadNRGBA(t, expectedPaths["normal"])
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal unexpected bounds: %v", normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("%s expected positive tangent-space normal Z, got B=%d", style, normal.Pix[i+2])
				}
			}

			for _, key := range []string{"roughness", "ao", "height"} {
				img := clikittest.ReadNRGBA(t, expectedPaths[key])
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected bounds: %v", key, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", key, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}
		})
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(t.TempDir(), "textmode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "paintchip",
		"-o", textDir,
		"-style", "military",
		"-size", "64",
		"-repeat", "2",
		"-wear", "0.4",
		"-seed", "9",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "style=military") ||
		!strings.Contains(stdout.String(), "repeat=2") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexPaintChipDeterminismAndSeamlessness(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "101"},
		{dirB, "101"},
		{dirC, "102"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "paintchip",
			"-o", tc.dir,
			"-style", "industrial",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.55",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s A: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s B: %v", name, err)
		}
		bC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s C: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s expected deterministic byte-identical output for same seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s expected distinct output for different seeds", name)
		}
	}

	// Verify seamless periodicity across left/right and top/bottom boundaries for all styles.
	for _, style := range []string{"industrial", "wood", "military"} {
		maps, err := tpntcSynthesize(tpntcOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.5,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tpntcSynthesize(%s): %v", style, err)
		}
		lrEdge := tpntcMeanColDiff(maps.height, 0, 63)
		lrMean := tpntcMeanAdjacentColDiff(maps.height)
		if lrEdge > lrMean+8.0 {
			t.Fatalf("%s horizontal seam discontinuity: edge=%.2f meanAdj=%.2f", style, lrEdge, lrMean)
		}
		tbEdge := tpntcMeanRowDiff(maps.height, 0, 63)
		tbMean := tpntcMeanAdjacentRowDiff(maps.height)
		if tbEdge > tbMean+8.0 {
			t.Fatalf("%s vertical seam discontinuity: edge=%.2f meanAdj=%.2f", style, tbEdge, tbMean)
		}
		if maps.report.SeamlessEdgeDiff > 0.12 {
			t.Fatalf("%s expected low albedo seamless edge diff, got %.4f", style, maps.report.SeamlessEdgeDiff)
		}
	}
}

func TestTexPaintChipWearAndTintVariations(t *testing.T) {
	for _, style := range []string{"industrial", "wood", "military"} {
		lowWear, err := tpntcSynthesize(tpntcOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.1,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("lowWear(%s): %v", style, err)
		}
		highWear, err := tpntcSynthesize(tpntcOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.85,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("highWear(%s): %v", style, err)
		}
		if highWear.report.ExposedFraction <= lowWear.report.ExposedFraction+0.15 {
			t.Fatalf("%s expected higher wear to expose more substrate: low=%.4f high=%.4f",
				style, lowWear.report.ExposedFraction, highWear.report.ExposedFraction)
		}
	}

	// Industrial enamel is glossier than corroded steel/rust, so heavy wear raises mean roughness.
	indLow, err := tpntcSynthesize(tpntcOptions{Style: "industrial", Width: 64, Height: 64, Repeat: 3, Wear: 0.05, Seed: 7})
	if err != nil {
		t.Fatalf("indLow: %v", err)
	}
	indHigh, err := tpntcSynthesize(tpntcOptions{Style: "industrial", Width: 64, Height: 64, Repeat: 3, Wear: 0.90, Seed: 7})
	if err != nil {
		t.Fatalf("indHigh: %v", err)
	}
	if indHigh.report.MeanRoughness <= indLow.report.MeanRoughness+0.10 {
		t.Fatalf("expected industrial high-wear roughness (%.4f) > low-wear (%.4f) + 0.10",
			indHigh.report.MeanRoughness, indLow.report.MeanRoughness)
	}

	// Verify -tint meaningfully changes the topcoat albedo color.
	baseMaps, err := tpntcSynthesize(tpntcOptions{Style: "industrial", Width: 64, Height: 64, Repeat: 3, Wear: 0.2, Seed: 42})
	if err != nil {
		t.Fatalf("baseMaps: %v", err)
	}
	redMaps, err := tpntcSynthesize(tpntcOptions{Style: "industrial", Width: 64, Height: 64, Repeat: 3, Tint: "#C82828", Wear: 0.2, Seed: 42})
	if err != nil {
		t.Fatalf("redMaps: %v", err)
	}
	baseR, _, baseB := tpntcMeanRGB(baseMaps.albedo)
	redR, _, redB := tpntcMeanRGB(redMaps.albedo)
	if redR <= baseR+40 || redB >= baseB-20 {
		t.Fatalf("expected red tint to shift R up and B down: base=(R=%.1f,B=%.1f) red=(R=%.1f,B=%.1f)",
			baseR, baseB, redR, redB)
	}
}

func TestTexPaintChipCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")

	cases := [][]string{
		{"gen", "tex", "paintchip"},
		{"gen", "tex", "paintchip", "extra-arg", "-o", outDir},
		{"gen", "tex", "paintchip", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "paintchip", "-o", outDir, "-size", "8"},
		{"gen", "tex", "paintchip", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "paintchip", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "paintchip", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "paintchip", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "paintchip", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "paintchip", "-o", outDir, "-tint", "not-hex"},
		{"gen", "tex", "paintchip", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tpntcMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tpntcMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tpntcMeanAdjacentColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tpntcMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tpntcMeanAdjacentRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tpntcMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}

func tpntcMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sr, sg, sb float64
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i])
		sg += float64(img.Pix[i+1])
		sb += float64(img.Pix[i+2])
	}
	fn := float64(n)
	return sr / fn, sg / fn, sb / fn
}
