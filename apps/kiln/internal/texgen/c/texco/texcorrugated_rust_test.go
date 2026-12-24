package texco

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

func TestTexCorrugatedRustStylesAllStylesAndMetrics(t *testing.T) {
	reports := make(map[string]tcrgrReport, len(tcrgrStyleNames))

	for _, style := range tcrgrStyleNames {
		t.Run(style, func(t *testing.T) {
			maps, err := tcrgrSynthesize(tcrgrConfig{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 4,
				Wear:   0.6,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("tcrgrSynthesize(%s): %v", style, err)
			}

			if maps.albedo.Bounds().Dx() != 64 || maps.albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo unexpected bounds: %v", maps.albedo.Bounds())
			}
			if maps.normal.Bounds().Dx() != 64 || maps.roughness.Bounds().Dx() != 64 ||
				maps.ao.Bounds().Dx() != 64 || maps.height.Bounds().Dx() != 64 {
				t.Fatalf("missing or mis-sized PBR maps for style %s", style)
			}

			// Verify tangent-space normals always point outward (+Z -> B >= 128).
			for i := 0; i < len(maps.normal.Pix); i += 4 {
				if maps.normal.Pix[i+2] < 128 {
					t.Fatalf("style %s expected positive normal Z, got B=%d", style, maps.normal.Pix[i+2])
				}
			}

			// Verify height map has substantial corrugation relief.
			var minH, maxH uint8 = 255, 0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					v := maps.height.GrayAt(x, y).Y
					if v < minH {
						minH = v
					}
					if v > maxH {
						maxH = v
					}
				}
			}
			if maxH-minH < 80 {
				t.Fatalf("style %s height map too flat: min=%d max=%d", style, minH, maxH)
			}

			if maps.report.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style %s seamlessEdgeDiff=%.4f exceeds 0.14", style, maps.report.SeamlessEdgeDiff)
			}
			if maps.report.MeanLuminance <= 0.05 || maps.report.MeanLuminance >= 0.95 {
				t.Fatalf("style %s meanLuminance=%.4f out of plausible range", style, maps.report.MeanLuminance)
			}
			if maps.report.MeanAO <= 0.25 || maps.report.MeanAO >= 0.99 {
				t.Fatalf("style %s meanAO=%.4f out of plausible range", style, maps.report.MeanAO)
			}

			reports[style] = maps.report
		})
	}

	// Heavily rusted sheets should have higher rust coverage and roughness than weathered galvanized barn tin.
	if reports["rust"].RustFraction <= reports["barn"].RustFraction+0.20 {
		t.Fatalf("expected rust fraction (%.4f) > barn (%.4f) + 0.20",
			reports["rust"].RustFraction, reports["barn"].RustFraction)
	}
	if reports["barn"].MeanLuminance <= reports["rust"].MeanLuminance+0.08 {
		t.Fatalf("expected galvanized barn luminance (%.4f) > rust (%.4f) + 0.08",
			reports["barn"].MeanLuminance, reports["rust"].MeanLuminance)
	}
	if reports["rust"].MeanRoughness <= reports["barn"].MeanRoughness {
		t.Fatalf("expected rust roughness (%.4f) > barn roughness (%.4f)",
			reports["rust"].MeanRoughness, reports["barn"].MeanRoughness)
	}
}

func TestTexCorrugatedRustStylesCLI5MapsAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "corrugated_rust")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "corrugated", "-style", "rusted-iron",
		"-o", outDir,
		"-style", "shanty",
		"-size", "64",
		"-repeat", "3",
		"-wear", "0.65",
		"-color", "#3A7D7C",
		"-seed", "77",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s stdout=%s", code, ExitOK, stderr.String(), stdout.String())
	}

	var doc tcrgrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected JSON envelope: %+v", doc)
	}
	if doc.Style != "shanty" || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 77 || doc.Tint != "#3A7D7C" {
		t.Fatalf("unexpected report fields: %+v", doc)
	}

	expectedFiles := []string{
		filepath.Join(outDir, "albedo.png"),
		filepath.Join(outDir, "normal.png"),
		filepath.Join(outDir, "roughness.png"),
		filepath.Join(outDir, "ao.png"),
		filepath.Join(outDir, "height.png"),
	}
	gotFiles := []string{
		doc.Maps.Albedo,
		doc.Maps.Normal,
		doc.Maps.Roughness,
		doc.Maps.AO,
		doc.Maps.Height,
	}
	for i := range expectedFiles {
		if gotFiles[i] != expectedFiles[i] {
			t.Fatalf("map[%d] path = %q, want %q", i, gotFiles[i], expectedFiles[i])
		}
		f, err := os.Open(gotFiles[i])
		if err != nil {
			t.Fatalf("open %s: %v", gotFiles[i], err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode PNG %s: %v", gotFiles[i], err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s bounds = %v, want 64x64", gotFiles[i], img.Bounds())
		}
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(t.TempDir(), "barn_text")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "corrugated", "-style", "rusted-iron",
		"-o", textDir,
		"-style", "barn",
		"-size", "32",
		"-repeat", "2",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=barn") || !strings.Contains(stdout.String(), textDir) {
		t.Fatalf("unexpected text summary: %q", stdout.String())
	}
}

func TestTexCorrugatedRustStylesDeterminismAndSeamless(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

	cfg := tcrgrConfig{
		Style:  "rust",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.55,
		Seed:   2026,
	}

	rA, err := tcrgrGenerateFiles(dirA, cfg)
	if err != nil {
		t.Fatalf("dirA: %v", err)
	}
	rB, err := tcrgrGenerateFiles(dirB, cfg)
	if err != nil {
		t.Fatalf("dirB: %v", err)
	}

	for _, pair := range [][2]string{
		{rA.Maps.Albedo, rB.Maps.Albedo},
		{rA.Maps.Normal, rB.Maps.Normal},
		{rA.Maps.Roughness, rB.Maps.Roughness},
		{rA.Maps.AO, rB.Maps.AO},
		{rA.Maps.Height, rB.Maps.Height},
	} {
		b1, err := os.ReadFile(pair[0])
		if err != nil {
			t.Fatalf("read %s: %v", pair[0], err)
		}
		b2, err := os.ReadFile(pair[1])
		if err != nil {
			t.Fatalf("read %s: %v", pair[1], err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("expected deterministic byte-identical output between %s and %s", pair[0], pair[1])
		}
	}

	cfg.Seed = 2027
	rC, err := tcrgrGenerateFiles(dirC, cfg)
	if err != nil {
		t.Fatalf("dirC: %v", err)
	}
	bA, _ := os.ReadFile(rA.Maps.Albedo)
	bC, _ := os.ReadFile(rC.Maps.Albedo)
	if bytes.Equal(bA, bC) {
		t.Fatalf("expected different seeds to generate distinct albedo textures")
	}

	// Verify horizontal and vertical seamless continuity on heightmap across tile borders.
	maps, err := tcrgrSynthesize(tcrgrConfig{
		Style:  "barn",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.45,
		Seed:   15,
	})
	if err != nil {
		t.Fatalf("tcrgrSynthesize: %v", err)
	}
	lrEdge := tcrgrMeanGrayColDiff(maps.height, 0, 63)
	lrInner := tcrgrMeanGrayColDiff(maps.height, 0, 1)
	if lrEdge > lrInner+8.0 || lrEdge > 16.0 {
		t.Fatalf("expected seamless horizontal wrap, got edge=%.2f inner=%.2f", lrEdge, lrInner)
	}
	tbEdge := tcrgrMeanGrayRowDiff(maps.height, 0, 63)
	tbInner := tcrgrMeanGrayRowDiff(maps.height, 0, 1)
	if tbEdge > tbInner+8.0 || tbEdge > 16.0 {
		t.Fatalf("expected seamless vertical wrap, got edge=%.2f inner=%.2f", tbEdge, tbInner)
	}
}

func TestTexCorrugatedRustStylesWearAndTintVariations(t *testing.T) {
	lowWear, err := tcrgrSynthesize(tcrgrConfig{
		Style:  "rust",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.1,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("low wear: %v", err)
	}
	highWear, err := tcrgrSynthesize(tcrgrConfig{
		Style:  "rust",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.9,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("high wear: %v", err)
	}
	if highWear.report.RustFraction <= lowWear.report.RustFraction+0.25 {
		t.Fatalf("expected high wear rustFraction (%.4f) > low wear (%.4f) + 0.25",
			highWear.report.RustFraction, lowWear.report.RustFraction)
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.12 {
		t.Fatalf("expected high wear meanRoughness (%.4f) > low wear (%.4f) + 0.12",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}

	// Verify -tint shifts albedo channels noticeably on shanty paint.
	redTint, err := tcrgrSynthesize(tcrgrConfig{
		Style:  "shanty",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#C4302B",
		Wear:   0.25,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("red tint: %v", err)
	}
	blueTint, err := tcrgrSynthesize(tcrgrConfig{
		Style:  "shanty",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#2055A8",
		Wear:   0.25,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("blue tint: %v", err)
	}
	if bytes.Equal(redTint.albedo.Pix, blueTint.albedo.Pix) {
		t.Fatalf("expected distinct -tint values to produce distinct albedo pixels")
	}
	redR, _, redB := tcrgrMeanRGB(redTint.albedo)
	blueR, _, blueB := tcrgrMeanRGB(blueTint.albedo)
	if redR <= blueR+0.10 || blueB <= redB+0.10 {
		t.Fatalf("expected tint to shift RGB channels: red=(%.3f,%.3f) blue=(%.3f,%.3f)", redR, redB, blueR, blueB)
	}
}

func TestTexCorrugatedRustStylesCLIUsageErrors(t *testing.T) {
	tmp := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "corrugated", "-style", "rusted-iron"}},
		{"extra positional", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "extra"}},
		{"unknown style", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-style", "marble"}},
		{"size too small", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-size", "16"}},
		{"size too large", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-size", "8192"}},
		{"repeat zero", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-repeat", "64"}},
		{"wear negative", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-wear", "-0.1"}},
		{"wear over one", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-wear", "1.2"}},
		{"invalid tint", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-color", "not-hex"}},
		{"short tint", []string{"gen", "tex", "corrugated", "-style", "rusted-iron", "-o", tmp, "-color", "#12345"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}

func tcrgrMeanGrayColDiff(img *image.Gray, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.GrayAt(x0, y).Y
		b := img.GrayAt(x1, y).Y
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tcrgrMeanGrayRowDiff(img *image.Gray, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.GrayAt(x, y0).Y
		b := img.GrayAt(x, y1).Y
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tcrgrMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var sr, sg, sb float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := img.PixOffset(x, y)
			sr += float64(img.Pix[off+0]) / 255.0
			sg += float64(img.Pix[off+1]) / 255.0
			sb += float64(img.Pix[off+2]) / 255.0
		}
	}
	inv := 1.0 / float64(w*h)
	return sr * inv, sg * inv, sb * inv
}
