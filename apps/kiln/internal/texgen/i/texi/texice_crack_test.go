package texi

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexIceCrackCLIOutputsAndJSON(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "glacier_set")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "ice",
		"-o", outDir,
		"-style", "cracked-glacier",
		"-size", "64",
		"-repeat", "3",
		"-wear", "0.4",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex ice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc ticrkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.OutDir != outDir || doc.Style != "cracked-glacier" ||
		doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.4 || doc.Seed != 17 {
		t.Fatalf("unexpected json result: %+v", doc)
	}

	expectedFiles := map[string]string{
		"albedo":    filepath.Join(outDir, "albedo.png"),
		"normal":    filepath.Join(outDir, "normal.png"),
		"roughness": filepath.Join(outDir, "roughness.png"),
		"ao":        filepath.Join(outDir, "ao.png"),
		"height":    filepath.Join(outDir, "height.png"),
	}
	if doc.Albedo != expectedFiles["albedo"] ||
		doc.Normal != expectedFiles["normal"] ||
		doc.Roughness != expectedFiles["roughness"] ||
		doc.AO != expectedFiles["ao"] ||
		doc.Height != expectedFiles["height"] {
		t.Fatalf("unexpected output paths in json: %+v", doc)
	}

	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0.01 ||
		doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 ||
		doc.MeanAO <= 0 || doc.CrackFraction <= 0 {
		t.Fatalf("expected positive PBR metrics, got %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, expectedFiles["albedo"])
	if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, expectedFiles["normal"])
	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, name := range []string{"roughness", "ao", "height"} {
		img := clikittest.ReadNRGBA(t, expectedFiles[name])
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected size: %v", name, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text output mode with lake style.
	lakeDir := filepath.Join(dir, "lake_set")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "ice",
		"-o", lakeDir,
		"-style", "pressure-lake",
		"-size", "48",
		"-repeat", "4",
		"-seed", "9",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex ice text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), lakeDir) ||
		!strings.Contains(stdout.String(), "style=pressure-lake") ||
		!strings.Contains(stdout.String(), "48x48") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexIceCrackAllStylesPhysicalContrast(t *testing.T) {
	reports := make(map[string]ticrkReport, len(ticrkStyles))

	for _, style := range ticrkStyles {
		maps, err := ticrkSynthesize(ticrkOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.35,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("ticrkSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.report
		if maps.report.ContrastStdDev <= 0.02 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
		if maps.report.CrackFraction <= 0.01 {
			t.Fatalf("style %s has unexpectedly low crack fraction: %.4f", style, maps.report.CrackFraction)
		}
	}

	// Frosted permafrost ice must be noticeably rougher than mirror-smooth frozen lake ice.
	if reports["permafrost"].MeanRoughness <= reports["pressure-lake"].MeanRoughness+0.25 {
		t.Fatalf("expected frosted roughness (%.4f) > lake roughness (%.4f) + 0.25",
			reports["permafrost"].MeanRoughness, reports["pressure-lake"].MeanRoughness)
	}
	// Frosted ice must also be rougher than glossy glacial ice.
	if reports["permafrost"].MeanRoughness <= reports["cracked-glacier"].MeanRoughness+0.15 {
		t.Fatalf("expected frosted roughness (%.4f) > glacier roughness (%.4f) + 0.15",
			reports["permafrost"].MeanRoughness, reports["cracked-glacier"].MeanRoughness)
	}
	// Black-ice lake sheet should be darker overall than bright cyan glacier or frosted ice.
	if reports["pressure-lake"].MeanLuminance >= reports["cracked-glacier"].MeanLuminance-0.10 {
		t.Fatalf("expected lake luminance (%.4f) < glacier luminance (%.4f) - 0.10",
			reports["pressure-lake"].MeanLuminance, reports["cracked-glacier"].MeanLuminance)
	}
	if reports["pressure-lake"].MeanLuminance >= reports["permafrost"].MeanLuminance-0.15 {
		t.Fatalf("expected lake luminance (%.4f) < frosted luminance (%.4f) - 0.15",
			reports["pressure-lake"].MeanLuminance, reports["permafrost"].MeanLuminance)
	}
}

func TestTexIceCrackDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "123"},
		{dirB, "123"},
		{dirC, "124"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "ice",
			"-o", tc.out,
			"-style", "permafrost",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, fname := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(dirA, fname))
		if err != nil {
			t.Fatalf("read A/%s: %v", fname, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, fname))
		if err != nil {
			t.Fatalf("read B/%s: %v", fname, err)
		}
		bC, err := os.ReadFile(filepath.Join(dirC, fname))
		if err != nil {
			t.Fatalf("read C/%s: %v", fname, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s: expected byte-identical output for same seed", fname)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s: expected distinct output for different seeds", fname)
		}
	}

	// Verify seamless periodicity across left/right and top/bottom boundaries for all styles.
	for _, style := range ticrkStyles {
		maps, err := ticrkSynthesize(ticrkOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.45,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("ticrkSynthesize(%s): %v", style, err)
		}
		lrEdge := ticrkMeanColDiff(maps.height, 0, 63)
		lrInterior := ticrkMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrEdge-lrInterior) > 6.5 {
			t.Fatalf("style %s: horizontal wrap mismatch edge=%.2f interior=%.2f", style, lrEdge, lrInterior)
		}
		tbEdge := ticrkMeanRowDiff(maps.height, 0, 63)
		tbInterior := ticrkMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbEdge-tbInterior) > 6.5 {
			t.Fatalf("style %s: vertical wrap mismatch edge=%.2f interior=%.2f", style, tbEdge, tbInterior)
		}
	}
}

func TestTexIceCrackWearAndTintVariations(t *testing.T) {
	lowWear, err := ticrkSynthesize(ticrkOptions{
		Style:  "cracked-glacier",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := ticrkSynthesize(ticrkOptions{
		Style:  "cracked-glacier",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   1.0,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.08 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.08",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}
	if highWear.report.CrackFraction <= lowWear.report.CrackFraction {
		t.Fatalf("expected high wear crack fraction (%.4f) > low wear crack fraction (%.4f)",
			highWear.report.CrackFraction, lowWear.report.CrackFraction)
	}

	tinted, err := ticrkSynthesize(ticrkOptions{
		Style:  "cracked-glacier",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.25,
		Tint:   "#9B30FF",
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	baseMeanR, baseMeanG, _ := ticrkMeanRGB(lowWear.albedo)
	tintMeanR, tintMeanG, _ := ticrkMeanRGB(tinted.albedo)
	if tintMeanR <= baseMeanR+0.10 {
		t.Fatalf("expected purple tint to raise red channel: base=%.4f tinted=%.4f", baseMeanR, tintMeanR)
	}
	if tintMeanG >= baseMeanG-0.05 {
		t.Fatalf("expected purple tint to lower green channel: base=%.4f tinted=%.4f", baseMeanG, tintMeanG)
	}
}

func TestTexIceCrackCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "ice"},
		{"gen", "tex", "ice", "extra-arg", "-o", outDir},
		{"gen", "tex", "ice", "-style", "magma", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-size", "8", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-size", "8192", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-wear", "1.2", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "ice", "-style", "cracked-glacier", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "ice", "-style", "invalid", "-o", outDir, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json invalid style: got exit %d, want ExitUsage", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json doc: %+v", failDoc)
	}
}

func ticrkMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func ticrkMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func ticrkMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	b := img.Bounds()
	n := float64(b.Dx() * b.Dy())
	var sr, sg, sb float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			off := img.PixOffset(x, y)
			sr += float64(img.Pix[off+0]) / 255.0
			sg += float64(img.Pix[off+1]) / 255.0
			sb += float64(img.Pix[off+2]) / 255.0
		}
	}
	return sr / n, sg / n, sb / n
}
