package texpo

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

func TestTexPoolWaterCLIOperations(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "pool_set")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "poolwater",
		"-o", outDir,
		"-style", "pool",
		"-size", "64",
		"-repeat", "3",
		"-wear", "0.35",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex poolwater exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tplwtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "pool" || doc.Size != 64 ||
		doc.Repeat != 3 || doc.Wear != 0.35 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	wantAlbedo := filepath.Join(outDir, "albedo.png")
	wantNormal := filepath.Join(outDir, "normal.png")
	wantRough := filepath.Join(outDir, "roughness.png")
	wantAO := filepath.Join(outDir, "ao.png")
	wantHeight := filepath.Join(outDir, "height.png")
	if doc.OutDir != outDir || doc.Albedo != wantAlbedo || doc.Normal != wantNormal ||
		doc.Roughness != wantRough || doc.AO != wantAO || doc.Height != wantHeight {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MeanHeight <= 0 ||
		doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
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

	// Text mode with lagoon style.
	lagoonDir := filepath.Join(t.TempDir(), "lagoon_set")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "poolwater",
		"-o", lagoonDir,
		"-style", "lagoon",
		"-size", "64",
		"-repeat", "2",
		"-wear", "0.5",
		"-seed", "9",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex poolwater text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), lagoonDir) || !strings.Contains(stdout.String(), "style=lagoon") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexPoolWaterAllStylesAndPhysicalContrast(t *testing.T) {
	reports := make(map[string]tplwtReport, len(tplwtStyles))
	roughMax := make(map[string]uint8, len(tplwtStyles))

	for _, style := range tplwtStyles {
		maps, err := tplwtSynthesize(tplwtOptions{
			Style:  style,
			Width:  96,
			Height: 96,
			Repeat: 3,
			Wear:   0.45,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tplwtSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.report
		if maps.report.ContrastStdDev <= 0.01 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
		var maxR uint8
		for i := 0; i < len(maps.roughness.Pix); i += 4 {
			if maps.roughness.Pix[i] > maxR {
				maxR = maps.roughness.Pix[i]
			}
		}
		roughMax[style] = maxR
	}

	// Pool water should be luminous sky-cyan (brighter than dark woodland pond) with mirror-smooth low roughness.
	if reports["pool"].MeanLuminance <= reports["pond"].MeanLuminance+0.25 {
		t.Fatalf("expected pool luminance (%.4f) > pond (%.4f) + 0.25",
			reports["pool"].MeanLuminance, reports["pond"].MeanLuminance)
	}
	if reports["pool"].MeanRoughness >= 0.12 {
		t.Fatalf("expected pool mirror-smooth mean roughness < 0.12, got %.4f", reports["pool"].MeanRoughness)
	}

	// Lagoon should be brighter than dark pond and have rougher foam crests than mirror-smooth pool.
	if reports["lagoon"].MeanLuminance <= reports["pond"].MeanLuminance+0.15 {
		t.Fatalf("expected lagoon luminance (%.4f) > pond (%.4f) + 0.15",
			reports["lagoon"].MeanLuminance, reports["pond"].MeanLuminance)
	}
	if roughMax["lagoon"] <= roughMax["pool"]+40 {
		t.Fatalf("expected lagoon foam max roughness (%d) > pool (%d) + 40", roughMax["lagoon"], roughMax["pool"])
	}

	// Pond should have glassy base water contrasted by rougher floating pollen/duckweed specks.
	if roughMax["pond"] <= roughMax["pool"]+40 {
		t.Fatalf("expected pond floating speck max roughness (%d) > pool (%d) + 40", roughMax["pond"], roughMax["pool"])
	}
}

func TestTexPoolWaterDeterministicAndSeamless(t *testing.T) {
	base := t.TempDir()
	dirA := filepath.Join(base, "a")
	dirB := filepath.Join(base, "b")
	dirC := filepath.Join(base, "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "poolwater",
			"-o", tc.dir,
			"-style", "pond",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bytesA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s A: %v", name, err)
		}
		bytesB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s B: %v", name, err)
		}
		bytesC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s C: %v", name, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("%s: expected deterministic byte-identical output for same seed", name)
		}
		if bytes.Equal(bytesA, bytesC) {
			t.Fatalf("%s: expected distinct output for different seeds", name)
		}
	}

	// Verify seamless periodicity across left/right and top/bottom borders for every style.
	for _, style := range tplwtStyles {
		maps, err := tplwtSynthesize(tplwtOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.4,
			Seed:   13,
		})
		if err != nil {
			t.Fatalf("tplwtSynthesize(%s): %v", style, err)
		}
		lrDiff := tplwtMeanColDiff(maps.heightImg, 0, 63)
		interiorLRDiff := tplwtMeanColDiff(maps.heightImg, 0, 1)
		if math.Abs(lrDiff-interiorLRDiff) > 6.0 {
			t.Fatalf("style %s: expected seamless horizontal height wrap, edgeDiff=%.2f interiorDiff=%.2f", style, lrDiff, interiorLRDiff)
		}
		tbDiff := tplwtMeanRowDiff(maps.heightImg, 0, 63)
		interiorTBDiff := tplwtMeanRowDiff(maps.heightImg, 0, 1)
		if math.Abs(tbDiff-interiorTBDiff) > 6.0 {
			t.Fatalf("style %s: expected seamless vertical height wrap, edgeDiff=%.2f interiorDiff=%.2f", style, tbDiff, interiorTBDiff)
		}
	}
}

func TestTexPoolWaterWearAndTintVariations(t *testing.T) {
	calm, err := tplwtSynthesize(tplwtOptions{
		Style:  "lagoon",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("calm lagoon: %v", err)
	}
	choppy, err := tplwtSynthesize(tplwtOptions{
		Style:  "lagoon",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.90,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("choppy lagoon: %v", err)
	}
	if choppy.report.MeanRoughness <= calm.report.MeanRoughness+0.02 {
		t.Fatalf("expected choppy lagoon roughness (%.4f) > calm (%.4f) + 0.02",
			choppy.report.MeanRoughness, calm.report.MeanRoughness)
	}

	untinted, err := tplwtSynthesize(tplwtOptions{
		Style:  "pool",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.35,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("untinted pool: %v", err)
	}
	tinted, err := tplwtSynthesize(tplwtOptions{
		Style:  "pool",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#E04070",
		Wear:   0.35,
		Seed:   21,
	})
	if err != nil {
		t.Fatalf("tinted pool: %v", err)
	}
	if tplwtMeanChannel(tinted.albedo, 0) <= tplwtMeanChannel(untinted.albedo, 0)+25.0 {
		t.Fatalf("expected -tint #E04070 to raise red channel significantly: untinted=%.2f tinted=%.2f",
			tplwtMeanChannel(untinted.albedo, 0), tplwtMeanChannel(tinted.albedo, 0))
	}
}

func TestTexPoolWaterCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")

	cases := [][]string{
		{"gen", "tex", "poolwater"},
		{"gen", "tex", "poolwater", "extra-arg", "-o", outDir},
		{"gen", "tex", "poolwater", "-style", "ocean", "-o", outDir},
		{"gen", "tex", "poolwater", "-size", "8", "-o", outDir},
		{"gen", "tex", "poolwater", "-size", "8192", "-o", outDir},
		{"gen", "tex", "poolwater", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "poolwater", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "poolwater", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "poolwater", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "poolwater", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "poolwater", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tplwtMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tplwtMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tplwtMeanChannel(img *image.NRGBA, ch int) float64 {
	b := img.Bounds()
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			sum += float64(img.Pix[img.PixOffset(x, y)+ch])
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}
