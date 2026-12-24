package texce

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

func TestTexCeramicMosaicCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "zellige_set")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "ceramicmosaic",
		"-o", outDir,
		"-style", "zellige",
		"-size", "96",
		"-repeat", "3",
		"-wear", "0.3",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex ceramicmosaic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrmcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.OutDir != outDir || doc.Style != "zellige" ||
		doc.Size != 96 || doc.Repeat != 3 || doc.Wear != 0.3 || doc.Seed != 17 {
		t.Fatalf("unexpected json result: %+v", doc)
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
		t.Fatalf("unexpected map paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MeanHeight <= 0 || doc.GroutFraction <= 0 {
		t.Fatalf("expected positive PBR metrics, got %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, doc.Albedo)
	if albedo.Bounds().Dx() != 96 || albedo.Bounds().Dy() != 96 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, doc.Normal)
	if normal.Bounds().Dx() != 96 || normal.Bounds().Dy() != 96 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("%s unexpected size: %v", p, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text output mode with roman style.
	romanDir := filepath.Join(dir, "roman_set")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "ceramicmosaic",
		"-o", romanDir,
		"-style", "roman",
		"-size", "64",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex ceramicmosaic text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), romanDir) || !strings.Contains(stdout.String(), "style=roman") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCeramicMosaicAllStylesAndPhysicalContrast(t *testing.T) {
	styles := []string{"zellige", "roman", "pool"}
	results := make(map[string]*tcrmcMaps, len(styles))

	for _, style := range styles {
		maps, err := tcrmcSynthesize(tcrmcOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.2,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tcrmcSynthesize(%s): %v", style, err)
		}
		results[style] = maps

		if maps.groutFraction <= 0.02 || maps.groutFraction >= 0.65 {
			t.Fatalf("style %s unexpected grout fraction: %.4f", style, maps.groutFraction)
		}
		if maps.meanAO <= 0.4 || maps.meanAO >= 0.995 {
			t.Fatalf("style %s unexpected mean AO: %.4f", style, maps.meanAO)
		}
		if tcrmcChannelStdDev(maps.height) < 0.03 {
			t.Fatalf("style %s heightmap is unexpectedly flat", style)
		}
	}

	// Glossy pool glass mosaic should have lower mean roughness than zellige, and both lower than matte Roman stone.
	if results["pool"].meanRoughness >= results["zellige"].meanRoughness {
		t.Fatalf("expected pool roughness (%.4f) < zellige roughness (%.4f)",
			results["pool"].meanRoughness, results["zellige"].meanRoughness)
	}
	if results["zellige"].meanRoughness >= results["roman"].meanRoughness-0.20 {
		t.Fatalf("expected zellige roughness (%.4f) + 0.20 < roman roughness (%.4f)",
			results["zellige"].meanRoughness, results["roman"].meanRoughness)
	}
}

func TestTexCeramicMosaicDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "ceramicmosaic",
			"-o", tc.out,
			"-style", "pool",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.25",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		cBytes, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s: expected byte-identical output for identical seed", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("%s: expected distinct output for different seeds", name)
		}
	}

	// Verify seamless periodic wrap continuity across all 3 styles.
	for _, style := range []string{"zellige", "roman", "pool"} {
		maps, err := tcrmcSynthesize(tcrmcOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 2,
			Wear:   0.25,
			Seed:   13,
		})
		if err != nil {
			t.Fatalf("tcrmcSynthesize(%s): %v", style, err)
		}
		lrDiff := tcrmcMeanColDiff(maps.height, 0, 127)
		interiorLR := tcrmcMeanColDiff(maps.height, 0, 1)
		if lrDiff > interiorLR+8.0 {
			t.Fatalf("style %s: horizontal seam discontinuity edge=%.2f interior=%.2f", style, lrDiff, interiorLR)
		}
		tbDiff := tcrmcMeanRowDiff(maps.height, 0, 127)
		interiorTB := tcrmcMeanRowDiff(maps.height, 0, 1)
		if tbDiff > interiorTB+8.0 {
			t.Fatalf("style %s: vertical seam discontinuity edge=%.2f interior=%.2f", style, tbDiff, interiorTB)
		}
	}
}

func TestTexCeramicMosaicWearAndTintVariations(t *testing.T) {
	clean, err := tcrmcSynthesize(tcrmcOptions{
		Style:  "zellige",
		Width:  96,
		Height: 96,
		Repeat: 3,
		Wear:   0.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("clean zellige: %v", err)
	}
	worn, err := tcrmcSynthesize(tcrmcOptions{
		Style:  "zellige",
		Width:  96,
		Height: 96,
		Repeat: 3,
		Wear:   0.95,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("worn zellige: %v", err)
	}
	if worn.meanRoughness <= clean.meanRoughness+0.05 {
		t.Fatalf("expected worn roughness (%.4f) > clean roughness (%.4f) + 0.05",
			worn.meanRoughness, clean.meanRoughness)
	}

	basePool, err := tcrmcSynthesize(tcrmcOptions{
		Style:  "pool",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.1,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("base pool: %v", err)
	}
	redTintedPool, err := tcrmcSynthesize(tcrmcOptions{
		Style:  "pool",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Tint:   "#D83A3A",
		Wear:   0.1,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("tinted pool: %v", err)
	}
	baseR, _, baseB := tcrmcMeanRGB(basePool.albedo)
	tintR, _, tintB := tcrmcMeanRGB(redTintedPool.albedo)
	if tintR <= baseR+0.15 || tintB >= baseB-0.15 {
		t.Fatalf("expected #D83A3A tint to shift pool albedo redder (base R=%.3f B=%.3f, tint R=%.3f B=%.3f)",
			baseR, baseB, tintR, tintB)
	}
}

func TestTexCeramicMosaicCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "ceramicmosaic"},
		{"gen", "tex", "ceramicmosaic", "extra-arg", "-o", outDir},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-size", "8"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-tint", "not-hex"},
		{"gen", "tex", "ceramicmosaic", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcrmcMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tcrmcMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tcrmcChannelStdDev(img *image.NRGBA) float64 {
	n := img.Bounds().Dx() * img.Bounds().Dy()
	if n == 0 {
		return 0
	}
	var sum, sumSq float64
	for i := 0; i < len(img.Pix); i += 4 {
		v := float64(img.Pix[i]) / 255.0
		sum += v
		sumSq += v * v
	}
	mean := sum / float64(n)
	variance := sumSq/float64(n) - mean*mean
	if variance < 0 {
		return 0
	}
	return math.Sqrt(variance)
}

func tcrmcMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return r / n, g / n, b / n
}
