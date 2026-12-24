package texci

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

func TestTexCinderBlockCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "raw_cmu")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "cinderblock",
		"-o", outDir,
		"-style", "raw",
		"-size", "64",
		"-repeat", "4",
		"-wear", "0.4",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cinderblock exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcndbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "raw" || doc.Size != 64 || doc.Repeat != 4 ||
		doc.Wear != 0.4 || doc.Seed != 17 || doc.OutDir != outDir {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	wantAlbedo := filepath.Join(outDir, "albedo.png")
	wantNormal := filepath.Join(outDir, "normal.png")
	wantRough := filepath.Join(outDir, "roughness.png")
	wantAO := filepath.Join(outDir, "ao.png")
	wantHeight := filepath.Join(outDir, "height.png")

	if doc.Albedo != wantAlbedo || doc.Normal != wantNormal ||
		doc.Roughness != wantRough || doc.AO != wantAO || doc.Height != wantHeight {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 ||
		doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
		t.Fatalf("expected positive PBR metrics, got %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, wantAlbedo)
	if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, wantNormal)
	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, p := range []string{wantRough, wantAO, wantHeight} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected size: %v", p, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with painted style and tint.
	paintedDir := filepath.Join(dir, "painted_cmu")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "cinderblock",
		"-o", paintedDir,
		"-style", "painted",
		"-size", "64",
		"-repeat", "3",
		"-tint", "#DCE6DC",
		"-wear", "0.3",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex cinderblock text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), paintedDir) ||
		!strings.Contains(stdout.String(), "style=painted") ||
		!strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCinderBlockAllStylesAndPhysicalContrast(t *testing.T) {
	reports := make(map[string]tcndbReport, len(tcndbStyles))
	albedos := make(map[string]*image.NRGBA, len(tcndbStyles))

	for _, style := range tcndbStyles {
		maps, err := tcndbSynthesize(tcndbOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.5,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tcndbSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.report
		albedos[style] = maps.albedo
		if maps.report.ContrastStdDev <= 0.01 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
	}

	// Semi-gloss painted institutional wall should be brighter and smoother (lower roughness) than raw matte CMU.
	if reports["painted"].MeanLuminance <= reports["raw"].MeanLuminance+0.15 {
		t.Fatalf("expected painted luminance (%.4f) > raw (%.4f) + 0.15",
			reports["painted"].MeanLuminance, reports["raw"].MeanLuminance)
	}
	if reports["raw"].MeanRoughness <= reports["painted"].MeanRoughness+0.25 {
		t.Fatalf("expected raw matte roughness (%.4f) > painted semi-gloss (%.4f) + 0.25",
			reports["raw"].MeanRoughness, reports["painted"].MeanRoughness)
	}

	// Weathered warehouse blocks should be darker than painted and distinct from raw.
	if reports["weathered"].MeanLuminance >= reports["painted"].MeanLuminance-0.20 {
		t.Fatalf("expected weathered luminance (%.4f) < painted (%.4f) - 0.20",
			reports["weathered"].MeanLuminance, reports["painted"].MeanLuminance)
	}
	if bytes.Equal(albedos["raw"].Pix, albedos["weathered"].Pix) {
		t.Fatalf("expected weathered style to differ from raw style")
	}
}

func TestTexCinderBlockDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "cinderblock",
			"-o", tc.out,
			"-style", "weathered",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.6",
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
			t.Fatalf("%s: expected byte-identical deterministic output for same seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s: expected distinct output for different seeds", name)
		}
	}

	// Verify seamless horizontal and vertical wrap continuity across all styles.
	for _, style := range tcndbStyles {
		maps, err := tcndbSynthesize(tcndbOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.45,
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("tcndbSynthesize(%s): %v", style, err)
		}
		lrDiff := tcndbMeanColDiff(maps.heightImg, 0, 63)
		intLR := tcndbMeanColDiff(maps.heightImg, 0, 1)
		if math.Abs(lrDiff-intLR) > 12.0 {
			t.Fatalf("style %s: horizontal wrap discontinuity edgeDiff=%.2f interiorDiff=%.2f", style, lrDiff, intLR)
		}
		tbDiff := tcndbMeanRowDiff(maps.heightImg, 0, 63)
		intTB := tcndbMeanRowDiff(maps.heightImg, 0, 1)
		if math.Abs(tbDiff-intTB) > 12.0 {
			t.Fatalf("style %s: vertical wrap discontinuity edgeDiff=%.2f interiorDiff=%.2f", style, tbDiff, intTB)
		}
	}
}

func TestTexCinderBlockWearAndTintVariations(t *testing.T) {
	// Wear variation on weathered style should visibly increase contrast / alter surface.
	cleanW, err := tcndbSynthesize(tcndbOptions{
		Style:  "weathered",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.0,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("clean weathered: %v", err)
	}
	heavyW, err := tcndbSynthesize(tcndbOptions{
		Style:  "weathered",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   1.0,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("heavy weathered: %v", err)
	}
	if bytes.Equal(cleanW.albedo.Pix, heavyW.albedo.Pix) {
		t.Fatalf("expected -wear 0.0 and -wear 1.0 to produce distinct weathered albedo")
	}
	if heavyW.report.MeanHeight >= cleanW.report.MeanHeight {
		t.Fatalf("expected heavy wear height (%.4f) < clean wear height (%.4f) due to chipping and cracks",
			heavyW.report.MeanHeight, cleanW.report.MeanHeight)
	}

	// Wear variation on painted style should add lower-course scuffs and raise roughness.
	cleanP, err := tcndbSynthesize(tcndbOptions{
		Style:  "painted",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.0,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("clean painted: %v", err)
	}
	scuffedP, err := tcndbSynthesize(tcndbOptions{
		Style:  "painted",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   1.0,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("scuffed painted: %v", err)
	}
	if scuffedP.report.MeanRoughness <= cleanP.report.MeanRoughness {
		t.Fatalf("expected scuffed painted roughness (%.4f) > clean painted (%.4f)",
			scuffedP.report.MeanRoughness, cleanP.report.MeanRoughness)
	}

	// Tint override should shift albedo RGB channels accordingly.
	tinted, err := tcndbSynthesize(tcndbOptions{
		Style:  "painted",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#305890",
		Wear:   0.1,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("tinted painted: %v", err)
	}
	meanR, _, meanB := tcndbMeanRGB(tinted.albedo)
	if meanB <= meanR+0.15 {
		t.Fatalf("expected blue tint to yield meanB (%.3f) > meanR (%.3f) + 0.15", meanB, meanR)
	}
}

func TestTexCinderBlockCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "cinderblock"},
		{"gen", "tex", "cinderblock", "extra-arg", "-o", outDir},
		{"gen", "tex", "cinderblock", "-style", "unknown", "-o", outDir},
		{"gen", "tex", "cinderblock", "-size", "8", "-o", outDir},
		{"gen", "tex", "cinderblock", "-size", "8192", "-o", outDir},
		{"gen", "tex", "cinderblock", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "cinderblock", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "cinderblock", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "cinderblock", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "cinderblock", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "cinderblock", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcndbMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tcndbMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tcndbMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := img.Bounds().Dx() * img.Bounds().Dy()
	if n == 0 {
		return 0, 0, 0
	}
	var sr, sg, sb float64
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i])
		sg += float64(img.Pix[i+1])
		sb += float64(img.Pix[i+2])
	}
	scale := 1.0 / (float64(n) * 255.0)
	return sr * scale, sg * scale, sb * scale
}
