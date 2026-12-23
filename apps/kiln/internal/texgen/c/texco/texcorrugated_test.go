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

func TestTexCorrugatedCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "galv_albedo.png")
	outNormal := filepath.Join(dir, "galv_normal.png")
	outRoughness := filepath.Join(dir, "galv_roughness.png")
	outMetallic := filepath.Join(dir, "galv_metallic.png")
	outAO := filepath.Join(dir, "galv_ao.png")
	outHeight := filepath.Join(dir, "galv_height.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "corrugated",
		"-width", "96",
		"-height", "64",
		"-style", "galvanized",
		"-mode", "albedo",
		"-ribs", "6",
		"-depth", "1.1",
		"-wear", "0.3",
		"-seams", "2",
		"-seed", "19",
		"-o", outAlbedo,
		"-out-normal", outNormal,
		"-out-roughness", outRoughness,
		"-out-metallic", outMetallic,
		"-out-ao", outAO,
		"-out-height", outHeight,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex corrugated exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc txcrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "galvanized" || doc.Mode != "albedo" ||
		doc.Width != 96 || doc.Height != 64 ||
		doc.Ribs != 6 || doc.Depth != 1.1 || doc.Wear != 0.3 || doc.Seams != 2 || doc.Seed != 19 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.NormalOutput != outNormal ||
		doc.RoughnessOutput != outRoughness || doc.MetallicOutput != outMetallic ||
		doc.AOOutput != outAO || doc.HeightOutput != outHeight {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MeanHeight <= 0 ||
		doc.MeanRoughness <= 0 || doc.MeanMetallic <= 0 || doc.MeanAO <= 0 {
		t.Fatalf("expected positive PBR metrics, got %+v", doc)
	}

	albedo := clikittest.ReadNRGBA(t, outAlbedo)
	if albedo.Bounds().Dx() != 96 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := clikittest.ReadNRGBA(t, outNormal)
	if normal.Bounds().Dx() != 96 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, p := range []string{outRoughness, outMetallic, outAO, outHeight} {
		img := clikittest.ReadNRGBA(t, p)
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected size: %v", p, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with container style and metallic primary mode.
	containerOut := filepath.Join(dir, "container_metal.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "corrugated",
		"-size", "64",
		"-style", "container",
		"-mode", "metallic",
		"-color", "#8B2635",
		"-o", containerOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex corrugated text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), containerOut) ||
		!strings.Contains(stdout.String(), "style=container") ||
		!strings.Contains(stdout.String(), "mode=metallic") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexCorrugatedAllStylesAndPhysicalContrast(t *testing.T) {
	styles := []string{"galvanized", "container", "rusted", "painted"}
	reports := make(map[string]txcrReport, len(styles))

	for _, style := range styles {
		maps, err := txcrSynthesize(txcrOptions{
			Width:  64,
			Height: 64,
			Style:  style,
			Mode:   "albedo",
			Ribs:   8,
			Depth:  1.0,
			Wear:   0.5,
			Seams:  2,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("txcrSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.report
		if maps.report.ContrastStdDev <= 0.005 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
	}

	// Galvanized zinc should be much more metallic than painted container or heavily rusted iron.
	if reports["galvanized"].MeanMetallic <= reports["container"].MeanMetallic+0.25 {
		t.Fatalf("expected galvanized metallic (%.4f) > container (%.4f) + 0.25",
			reports["galvanized"].MeanMetallic, reports["container"].MeanMetallic)
	}
	if reports["galvanized"].MeanMetallic <= reports["rusted"].MeanMetallic+0.25 {
		t.Fatalf("expected galvanized metallic (%.4f) > rusted (%.4f) + 0.25",
			reports["galvanized"].MeanMetallic, reports["rusted"].MeanMetallic)
	}
	// Heavily rusted iron should have higher roughness and rust fraction than galvanized.
	if reports["rusted"].MeanRoughness <= reports["galvanized"].MeanRoughness+0.15 {
		t.Fatalf("expected rusted roughness (%.4f) > galvanized (%.4f) + 0.15",
			reports["rusted"].MeanRoughness, reports["galvanized"].MeanRoughness)
	}
	if reports["rusted"].RustFraction <= reports["galvanized"].RustFraction+0.30 {
		t.Fatalf("expected rusted fraction (%.4f) > galvanized (%.4f) + 0.30",
			reports["rusted"].RustFraction, reports["galvanized"].RustFraction)
	}
}

func TestTexCorrugatedDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.png")
	outB := filepath.Join(dir, "b.png")
	outC := filepath.Join(dir, "c.png")

	for _, tc := range []struct {
		path string
		seed string
	}{
		{outA, "77"},
		{outB, "77"},
		{outC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "corrugated",
			"-size", "64",
			"-style", "rusted",
			"-wear", "0.65",
			"-seed", tc.seed,
			"-o", tc.path,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read %s: %v", outC, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical output for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct output for different seeds")
	}

	// Verify seamless periodicity across left/right and top/bottom boundaries.
	maps, err := txcrSynthesize(txcrOptions{
		Width:  64,
		Height: 64,
		Style:  "galvanized",
		Mode:   "albedo",
		Ribs:   8,
		Depth:  1.0,
		Wear:   0.35,
		Seams:  0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("txcrSynthesize: %v", err)
	}
	lrDiff := txcrMeanColDiff(maps.heightImg, 0, 63)
	interiorLRDiff := txcrMeanColDiff(maps.heightImg, 0, 1)
	if math.Abs(lrDiff-interiorLRDiff) > 6.0 {
		t.Fatalf("expected seamless horizontal wrap continuity, got edgeDiff=%.2f interiorDiff=%.2f", lrDiff, interiorLRDiff)
	}
	tbDiff := txcrMeanRowDiff(maps.heightImg, 0, 63)
	interiorTBDiff := txcrMeanRowDiff(maps.heightImg, 0, 1)
	if math.Abs(tbDiff-interiorTBDiff) > 6.0 {
		t.Fatalf("expected seamless vertical wrap continuity, got edgeDiff=%.2f interiorDiff=%.2f", tbDiff, interiorTBDiff)
	}
}

func TestTexCorrugatedCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "corrugated"},
		{"gen", "tex", "corrugated", "extra-arg", "-o", outPath},
		{"gen", "tex", "corrugated", "-style", "unknown", "-o", outPath},
		{"gen", "tex", "corrugated", "-mode", "unknown", "-o", outPath},
		{"gen", "tex", "corrugated", "-size", "8", "-o", outPath},
		{"gen", "tex", "corrugated", "-size", "8192", "-o", outPath},
		{"gen", "tex", "corrugated", "-width", "4", "-o", outPath},
		{"gen", "tex", "corrugated", "-height", "8192", "-o", outPath},
		{"gen", "tex", "corrugated", "-ribs", "1", "-o", outPath},
		{"gen", "tex", "corrugated", "-ribs", "128", "-o", outPath},
		{"gen", "tex", "corrugated", "-depth", "0.0", "-o", outPath},
		{"gen", "tex", "corrugated", "-depth", "3.0", "-o", outPath},
		{"gen", "tex", "corrugated", "-wear", "-0.1", "-o", outPath},
		{"gen", "tex", "corrugated", "-wear", "1.5", "-o", outPath},
		{"gen", "tex", "corrugated", "-seams", "-1", "-o", outPath},
		{"gen", "tex", "corrugated", "-seams", "12", "-o", outPath},
		{"gen", "tex", "corrugated", "-color", "not-hex", "-o", outPath},
		{"gen", "tex", "corrugated", "-color", "#12345", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func txcrMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func txcrMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}
