package texba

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

func TestTexBarkPineCLIAllMapsAndJSON(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "pine_pbr")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "bark",
		"-o", outDir,
		"-species", "ponderosa",
		"-size", "64",
		"-repeat", "3",
		"-wear", "0.4",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex bark exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbrkpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "ponderosa" || doc.Size != 64 || doc.Repeat != 3 ||
		doc.Wear != 0.4 || doc.Seed != 17 || doc.OutDir != outDir {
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
		doc.MeanHeight <= 0 || doc.MeanRoughness <= 0.5 || doc.MeanAO <= 0.2 {
		t.Fatalf("unexpected PBR metrics: %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, doc.Albedo)
	if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected bounds: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, doc.Normal)
	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected bounds: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected tangent-space normal Z >= 128, got B=%d", normal.Pix[i+2])
		}
	}

	for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected bounds: %v", p, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode smoke test.
	textDir := filepath.Join(t.TempDir(), "redwood_text")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "bark",
		"-o", textDir,
		"-species", "giant-redwood",
		"-size", "48",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex bark text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "species=giant-redwood") ||
		!strings.Contains(stdout.String(), "48x48") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexBarkPineAllStylesDistinct(t *testing.T) {
	styles := []string{"ponderosa", "giant-redwood", "mossy-spruce"}
	means := make(map[string][3]float64, len(styles))

	for _, style := range styles {
		maps, err := tbrkpSynthesize(tbrkpOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.5,
			Seed:   23,
		})
		if err != nil {
			t.Fatalf("tbrkpSynthesize(%s): %v", style, err)
		}
		if maps.report.ContrastStdDev <= 0.015 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
		means[style] = tbrkpMeanRGB(maps.albedo)
	}

	// Redwood should have strong warm reddish bias (R noticeably greater than G and B).
	rw := means["giant-redwood"]
	if rw[0] <= rw[1]+0.05 || rw[0] <= rw[2]+0.08 {
		t.Fatalf("expected giant-redwood reddish-mahogany palette, got mean RGB=%v", rw)
	}

	// Ponderosa should be warm cinnamon/brown (R > B).
	pn := means["ponderosa"]
	if pn[0] <= pn[2]+0.04 {
		t.Fatalf("expected ponderosa warm cinnamon-brown palette, got mean RGB=%v", pn)
	}

	// Mossy boreal spruce should have higher green-to-red ratio than redwood.
	ms := means["mossy-spruce"]
	if ms[1]/math.Max(ms[0], 1e-4) <= rw[1]/math.Max(rw[0], 1e-4)+0.25 {
		t.Fatalf("expected mossy-spruce green/red ratio (%.3f) > giant-redwood (%.3f) + 0.25",
			ms[1]/ms[0], rw[1]/rw[0])
	}
}

func TestTexBarkPineDeterministicAndSeamless(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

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
			"gen", "tex", "bark",
			"-o", tc.dir,
			"-species", "mossy-spruce",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.55",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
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
		cBytes, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read C/%s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("expected byte-identical deterministic %s for same seed", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("expected distinct %s for different seeds", name)
		}
	}

	// Verify seamless wrap continuity across horizontal and vertical edges for all 3 styles.
	for _, style := range tbrkpStyles {
		maps, err := tbrkpSynthesize(tbrkpOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.35,
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("tbrkpSynthesize(%s): %v", style, err)
		}
		lrEdge := tbrkpMeanColDiff(maps.height, 0, 63)
		lrInterior := tbrkpMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrEdge-lrInterior) > 10.0 {
			t.Fatalf("style %s horizontal wrap discontinuity: edge=%.2f interior=%.2f", style, lrEdge, lrInterior)
		}
		tbEdge := tbrkpMeanRowDiff(maps.height, 0, 63)
		tbInterior := tbrkpMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbEdge-tbInterior) > 10.0 {
			t.Fatalf("style %s vertical wrap discontinuity: edge=%.2f interior=%.2f", style, tbEdge, tbInterior)
		}
	}
}

func TestTexBarkPineWearAndTintVariations(t *testing.T) {
	// Higher wear in mossy style should increase moss coverage (green channel and roughness).
	lowWear, err := tbrkpSynthesize(tbrkpOptions{
		Style:  "mossy-spruce",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tbrkpSynthesize(tbrkpOptions{
		Style:  "mossy-spruce",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	lowRGB := tbrkpMeanRGB(lowWear.albedo)
	highRGB := tbrkpMeanRGB(highWear.albedo)
	if highRGB[1] <= lowRGB[1]+0.02 {
		t.Fatalf("expected higher wear to increase mossy-spruce green channel: low=%.4f high=%.4f", lowRGB[1], highRGB[1])
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.02 {
		t.Fatalf("expected higher wear to increase mossy-spruce roughness: low=%.4f high=%.4f",
			lowWear.report.MeanRoughness, highWear.report.MeanRoughness)
	}

	// Tint override should shift albedo toward the target hue.
	base, err := tbrkpSynthesize(tbrkpOptions{
		Style:  "ponderosa",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.3,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	tinted, err := tbrkpSynthesize(tbrkpOptions{
		Style:  "ponderosa",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.3,
		Tint:   "#3B6EA5",
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	baseRGB := tbrkpMeanRGB(base.albedo)
	tintedRGB := tbrkpMeanRGB(tinted.albedo)
	if tintedRGB[2] <= baseRGB[2]+0.04 {
		t.Fatalf("expected blue tint to raise blue channel: base=%.4f tinted=%.4f", baseRGB[2], tintedRGB[2])
	}
}

func TestTexBarkPineCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "val")

	cases := [][]string{
		{"gen", "tex", "bark", "-species", "ponderosa"},
		{"gen", "tex", "bark", "-species", "ponderosa", "extra-arg", "-o", outDir},
		{"gen", "tex", "bark", "-o", outDir, "-species", "unknown"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-size", "8"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "bark", "-species", "ponderosa", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}

func tbrkpMeanRGB(img *image.NRGBA) [3]float64 {
	var r, g, b float64
	bnds := img.Bounds()
	count := float64(bnds.Dx() * bnds.Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return [3]float64{r / count, g / count, b / count}
}

func tbrkpMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(x0, y).R
		c1 := img.NRGBAAt(x1, y).R
		sum += math.Abs(float64(c0) - float64(c1))
	}
	return sum / float64(h)
}

func tbrkpMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, y0).R
		c1 := img.NRGBAAt(x, y1).R
		sum += math.Abs(float64(c0) - float64(c1))
	}
	return sum / float64(w)
}
