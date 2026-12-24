package texco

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

func TestTexCourtMapleAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tcrtmReport, len(tcrtmStyles))

	for _, style := range tcrtmStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "court_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "courtmaple",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.35",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tcrtmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: unexpectedly flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.PaintFraction <= 0.005 {
				t.Fatalf("style %s: expected painted court lines (paintFraction=%.4f)", style, doc.PaintFraction)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}

			expectedPaths := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, gotPath := range expectedPaths {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("style %s: %s path=%q, want %q", style, name, gotPath, wantPath)
				}
				img := clikittest.ReadNRGBA(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v, want 64x64", style, name, img.Bounds())
				}
				switch name {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: expected positive tangent-space normal Z, got B=%d", style, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)", style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.tcrtmReport
		})
	}

	// Verify physical PBR progression: pro (mirror-glossy) < gym (satin) < vintage (scuffed worn).
	if reports["pro"].MeanRoughness >= reports["gym"].MeanRoughness-0.05 {
		t.Fatalf("expected pro roughness (%.4f) clearly below gym (%.4f)",
			reports["pro"].MeanRoughness, reports["gym"].MeanRoughness)
	}
	if reports["gym"].MeanRoughness >= reports["vintage"].MeanRoughness-0.05 {
		t.Fatalf("expected gym roughness (%.4f) clearly below vintage (%.4f)",
			reports["gym"].MeanRoughness, reports["vintage"].MeanRoughness)
	}
	// Pro northern blonde maple should be brighter than aged warm-amber vintage floor.
	if reports["pro"].MeanLuminance <= reports["vintage"].MeanLuminance+0.10 {
		t.Fatalf("expected pro luminance (%.4f) > vintage (%.4f) + 0.10",
			reports["pro"].MeanLuminance, reports["vintage"].MeanLuminance)
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(dir, "text_mode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "courtmaple",
		"-o", textDir,
		"-style", "gym",
		"-size", "32",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, textDir) || !strings.Contains(outStr, "style=gym") || !strings.Contains(outStr, "32x32") {
		t.Fatalf("unexpected text output: %q", outStr)
	}
}

func TestTexCourtMapleDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "101"},
		{dirB, "101"},
		{dirC, "102"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "courtmaple",
			"-o", tc.outDir,
			"-style", "gym",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not byte-identical for identical seed", name)
		}
	}

	aAlbedo, err := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	if err != nil {
		t.Fatalf("read A/albedo.png: %v", err)
	}
	cAlbedo, err := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if err != nil {
		t.Fatalf("read C/albedo.png: %v", err)
	}
	if bytes.Equal(aAlbedo, cAlbedo) {
		t.Fatal("expected different seed to produce distinct albedo")
	}

	// Verify seamless wrap continuity on heightmap across all 3 styles.
	for _, style := range tcrtmStyles {
		maps, err := tcrtmSynthesize(tcrtmOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 2,
			Wear:   0.35,
			Seed:   17,
		})
		if err != nil {
			t.Fatalf("tcrtmSynthesize(%s): %v", style, err)
		}
		lrEdge := tcrtmMeanColDiff(maps.height, 0, 63)
		lrInner := tcrtmMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrEdge-lrInner) > 8.0 {
			t.Fatalf("style %s: horizontal wrap discontinuity edge=%.2f inner=%.2f", style, lrEdge, lrInner)
		}
		tbEdge := tcrtmMeanRowDiff(maps.height, 0, 63)
		tbInner := tcrtmMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbEdge-tbInner) > 8.0 {
			t.Fatalf("style %s: vertical wrap discontinuity edge=%.2f inner=%.2f", style, tbEdge, tbInner)
		}
	}
}

func TestTexCourtMapleWearAndTintVariations(t *testing.T) {
	lowWear, err := tcrtmSynthesize(tcrtmOptions{
		Style:  "vintage",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("low wear: %v", err)
	}
	highWear, err := tcrtmSynthesize(tcrtmOptions{
		Style:  "vintage",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   1.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("high wear: %v", err)
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.08 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear (%.4f) + 0.08",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}

	untinted, err := tcrtmSynthesize(tcrtmOptions{
		Style:  "pro",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.2,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("untinted: %v", err)
	}
	blueTinted, err := tcrtmSynthesize(tcrtmOptions{
		Style:  "pro",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "#3B6EA5",
		Wear:   0.2,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	if bytes.Equal(untinted.albedo.Pix, blueTinted.albedo.Pix) {
		t.Fatal("expected -tint to alter albedo pixels")
	}
	uR, _, uB := tcrtmMeanRGB(untinted.albedo)
	tR, _, tB := tcrtmMeanRGB(blueTinted.albedo)
	if (tB - tR) <= (uB - uR) {
		t.Fatalf("expected cool blue tint to raise B-R delta: untinted=(R=%.3f,B=%.3f) tinted=(R=%.3f,B=%.3f)", uR, uB, tR, tB)
	}
}

func TestTexCourtMapleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "courtmaple"},
		{"gen", "tex", "courtmaple", "extra-arg", "-o", outDir},
		{"gen", "tex", "courtmaple", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-size", "8"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "courtmaple", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcrtmMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(x0, y)
		c1 := img.NRGBAAt(x1, y)
		sum += math.Abs(float64(c0.R) - float64(c1.R))
	}
	return sum / float64(h)
}

func tcrtmMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, y0)
		c1 := img.NRGBAAt(x, y1)
		sum += math.Abs(float64(c0.R) - float64(c1.R))
	}
	return sum / float64(w)
}

func tcrtmMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var r, g, b float64
	n := float64(len(img.Pix) / 4)
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return r / n, g / n, b / n
}
