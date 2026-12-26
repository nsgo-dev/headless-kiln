package texcr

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

func TestTexMudCrackCLIOperations(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "mud_baked")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "crackedmud",
		"-o", outDir,
		"-style", "baked",
		"-size", "64",
		"-repeat", "4",
		"-wear", "0.45",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex crackedmud exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmdckResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.OutDir != outDir || doc.Style != "baked" ||
		doc.Size != 64 || doc.Repeat != 4 || doc.Wear != 0.45 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	wantFiles := map[string]string{
		"albedo.png":    doc.Albedo,
		"normal.png":    doc.Normal,
		"roughness.png": doc.Roughness,
		"ao.png":        doc.AO,
		"height.png":    doc.Height,
	}
	for name, gotPath := range wantFiles {
		wantPath := filepath.Join(outDir, name)
		if gotPath != wantPath {
			t.Fatalf("%s path = %q, want %q", name, gotPath, wantPath)
		}
		if _, err := os.Stat(wantPath); err != nil {
			t.Fatalf("expected %s to exist: %v", wantPath, err)
		}
	}

	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 ||
		doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
		t.Fatalf("expected positive PBR metrics, got %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, doc.Albedo)
	if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, doc.Normal)
	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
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

	// Text mode with damp style.
	dampDir := filepath.Join(t.TempDir(), "mud_damp")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "crackedmud",
		"-o", dampDir,
		"-style", "damp",
		"-size", "32",
		"-repeat", "3",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex crackedmud text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), dampDir) ||
		!strings.Contains(stdout.String(), "style=damp") ||
		!strings.Contains(stdout.String(), "32x32") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexMudCrackAllStylesAndPhysicalContrast(t *testing.T) {
	reports := make(map[string]tmdckReport, len(tmdckStyles))
	mapsByStyle := make(map[string]*tmdckMaps, len(tmdckStyles))

	for _, style := range tmdckStyles {
		maps, err := tmdckSynthesize(tmdckOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.4,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tmdckSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.report
		mapsByStyle[style] = maps
		if maps.report.ContrastStdDev <= 0.01 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
	}

	// Alkali salt-flat crust should be substantially brighter than sun-baked clay, which in turn is brighter than damp river silt.
	if reports["saltflat"].MeanLuminance <= reports["baked"].MeanLuminance+0.15 {
		t.Fatalf("expected saltflat luminance (%.4f) > baked (%.4f) + 0.15",
			reports["saltflat"].MeanLuminance, reports["baked"].MeanLuminance)
	}
	if reports["baked"].MeanLuminance <= reports["damp"].MeanLuminance+0.15 {
		t.Fatalf("expected baked luminance (%.4f) > damp (%.4f) + 0.15",
			reports["baked"].MeanLuminance, reports["damp"].MeanLuminance)
	}

	// Damp river silt has wet glossy fissure bottoms, giving lower mean roughness than dry baked clay.
	if reports["damp"].MeanRoughness >= reports["baked"].MeanRoughness-0.12 {
		t.Fatalf("expected damp roughness (%.4f) < baked (%.4f) - 0.12",
			reports["damp"].MeanRoughness, reports["baked"].MeanRoughness)
	}

	// Damp roughness map must span both glossy wet fissures (< 90) and matte drying plate centers (> 165).
	minR, maxR := tmdckGrayRange(mapsByStyle["damp"].roughness)
	if minR >= 90 || maxR <= 165 {
		t.Fatalf("expected damp roughness span from glossy wet cracks to matte centers, got min=%d max=%d", minR, maxR)
	}
}

func TestTexMudCrackDeterministicAndSeamless(t *testing.T) {
	base := t.TempDir()
	dirA := filepath.Join(base, "a")
	dirB := filepath.Join(base, "b")
	dirC := filepath.Join(base, "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "crackedmud",
			"-o", tc.dir,
			"-style", "saltflat",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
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
			t.Fatalf("%s: expected deterministic byte-identical output for same seed", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("%s: expected distinct output for different seeds", name)
		}
	}

	// Verify seamless periodicity across left/right and top/bottom borders for all styles.
	for _, style := range tmdckStyles {
		maps, err := tmdckSynthesize(tmdckOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.35,
			Seed:   13,
		})
		if err != nil {
			t.Fatalf("tmdckSynthesize(%s): %v", style, err)
		}
		lrEdge := tmdckMeanColDiff(maps.height, 0, 63)
		lrInterior := tmdckMeanInteriorColDiff(maps.height)
		if lrEdge > lrInterior*1.6+4.0 {
			t.Fatalf("%s horizontal seam discontinuity: edgeDiff=%.2f avgInteriorDiff=%.2f", style, lrEdge, lrInterior)
		}
		tbEdge := tmdckMeanRowDiff(maps.height, 0, 63)
		tbInterior := tmdckMeanInteriorRowDiff(maps.height)
		if tbEdge > tbInterior*1.6+4.0 {
			t.Fatalf("%s vertical seam discontinuity: edgeDiff=%.2f avgInteriorDiff=%.2f", style, tbEdge, tbInterior)
		}
	}
}

func TestTexMudCrackWearAndTintVariations(t *testing.T) {
	lowWear, err := tmdckSynthesize(tmdckOptions{
		Style:  "baked",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.0,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tmdckSynthesize(tmdckOptions{
		Style:  "baked",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.95,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if highWear.report.CrackFraction <= lowWear.report.CrackFraction+0.05 {
		t.Fatalf("expected high wear crack fraction (%.4f) > low wear (%.4f) + 0.05",
			highWear.report.CrackFraction, lowWear.report.CrackFraction)
	}

	tinted, err := tmdckSynthesize(tmdckOptions{
		Style:  "baked",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#2E6F9E",
		Wear:   0.35,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	baseMeanR, _, baseMeanB := tmdckMeanRGB(lowWear.albedo)
	tintMeanR, _, tintMeanB := tmdckMeanRGB(tinted.albedo)
	if tintMeanB <= baseMeanB+15 || tintMeanB <= tintMeanR {
		t.Fatalf("expected blue tint to shift albedo toward blue: base=(R=%.1f,B=%.1f) tinted=(R=%.1f,B=%.1f)",
			baseMeanR, baseMeanB, tintMeanR, tintMeanB)
	}
}

func TestTexMudCrackCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "val")

	cases := [][]string{
		{"gen", "tex", "crackedmud"},
		{"gen", "tex", "crackedmud", "extra-arg", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "unknown", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-size", "8", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-size", "8192", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "crackedmud", "-style", "baked", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tmdckGrayRange(img *image.NRGBA) (uint8, uint8) {
	minV := uint8(255)
	maxV := uint8(0)
	for i := 0; i < len(img.Pix); i += 4 {
		v := img.Pix[i]
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	return minV, maxV
}

func tmdckMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sr, sg, sb float64
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i+0])
		sg += float64(img.Pix[i+1])
		sb += float64(img.Pix[i+2])
	}
	return sr / n, sg / n, sb / n
}

func tmdckMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tmdckMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tmdckMeanInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tmdckMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tmdckMeanInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tmdckMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}
