package texr

import (
	"bytes"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func TestTexRoofSlateShinglesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "welsh-slate")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "roof",
		"-o", outDir,
		"-mode", "welsh-slate",
		"-size", "64",
		"-repeat", "4",
		"-wear", "0.35",
		"-seed", "19",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex roof -mode welsh-slate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc TsltrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.Style != "rectangular" || doc.Size != 64 || doc.Repeat != 4 ||
		doc.Wear != 0.35 || doc.Seed != 19 || doc.OutDir != outDir {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	wantPaths := map[string]string{
		"albedo":    filepath.Join(outDir, "albedo.png"),
		"normal":    filepath.Join(outDir, "normal.png"),
		"roughness": filepath.Join(outDir, "roughness.png"),
		"ao":        filepath.Join(outDir, "ao.png"),
		"height":    filepath.Join(outDir, "height.png"),
	}
	if doc.Albedo != wantPaths["albedo"] ||
		doc.Normal != wantPaths["normal"] ||
		doc.Roughness != wantPaths["roughness"] ||
		doc.AO != wantPaths["ao"] ||
		doc.Height != wantPaths["height"] {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MeanHeight <= 0 ||
		doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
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

	// Text mode with scalloped style and tint override.
	scallopedDir := filepath.Join(dir, "scalloped")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "roof",
		"-o", scallopedDir,
		"-mode", "scalloped-slate",
		"-size", "64",
		"-repeat", "3",
		"-tint", "#4A3C58",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texslateroof text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), scallopedDir) ||
		!strings.Contains(stdout.String(), "style=scalloped") ||
		!strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(scallopedDir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestTexRoofSlateShinglesAllStylesAndVariations(t *testing.T) {
	styles := []string{"rectangular", "scalloped", "mossy"}
	reports := make(map[string]TsltrReport, len(styles))
	albedos := make(map[string]*image.NRGBA, len(styles))

	for _, style := range styles {
		maps, err := TsltrSynthesize(TsltrOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.5,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tsltrSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.Report
		albedos[style] = maps.Albedo
		if maps.Report.ContrastStdDev <= 0.01 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.Report.ContrastStdDev)
		}
	}

	// Mossy style must exhibit substantial moss coverage and higher roughness than rectangular/scalloped.
	if reports["mossy"].MossFraction <= 0.10 {
		t.Fatalf("expected mossy MossFraction > 0.10, got %.4f", reports["mossy"].MossFraction)
	}
	if reports["rectangular"].MossFraction != 0 {
		t.Fatalf("expected rectangular MossFraction == 0, got %.4f", reports["rectangular"].MossFraction)
	}
	if reports["mossy"].MeanRoughness <= reports["scalloped"].MeanRoughness+0.04 {
		t.Fatalf("expected mossy roughness (%.4f) > scalloped (%.4f) + 0.04",
			reports["mossy"].MeanRoughness, reports["scalloped"].MeanRoughness)
	}
	if bytes.Equal(albedos["rectangular"].Pix, albedos["scalloped"].Pix) {
		t.Fatalf("expected rectangular and scalloped styles to produce distinct albedos")
	}

	// Verify -wear variation affects mossy moss coverage and roughness.
	lowWear, err := TsltrSynthesize(TsltrOptions{
		Style:  "mossy",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("low wear synthesize: %v", err)
	}
	highWear, err := TsltrSynthesize(TsltrOptions{
		Style:  "mossy",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("high wear synthesize: %v", err)
	}
	if highWear.Report.MossFraction <= lowWear.Report.MossFraction+0.05 {
		t.Fatalf("expected higher wear to increase moss coverage: low=%.4f high=%.4f",
			lowWear.Report.MossFraction, highWear.Report.MossFraction)
	}

	// Verify -tint variation shifts mean RGB chromaticity toward the requested hex color.
	baseSlate, err := TsltrSynthesize(TsltrOptions{
		Style:  "rectangular",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base slate synthesize: %v", err)
	}
	warmTint, err := TsltrSynthesize(TsltrOptions{
		Style:  "rectangular",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#9E4234",
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted slate synthesize: %v", err)
	}
	baseR, _, baseB := tsltrMeanRGB(baseSlate.Albedo)
	tintR, _, tintB := tsltrMeanRGB(warmTint.Albedo)
	if (tintR - tintB) <= (baseR-baseB)+0.06 {
		t.Fatalf("expected warm red tint to increase R-B channel delta: base=(R=%.3f,B=%.3f) tint=(R=%.3f,B=%.3f)",
			baseR, baseB, tintR, tintB)
	}
}

func TestTexRoofSlateShinglesDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "roof",
			"-o", tc.outDir,
			"-mode", "mossy-slate",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.6",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bytesA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bytesB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bytesC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("expected deterministic byte-identical %s for same seed", name)
		}
		if bytes.Equal(bytesA, bytesC) {
			t.Fatalf("expected distinct %s for different seeds", name)
		}
	}

	// Verify seamless periodicity across horizontal and vertical borders for all styles.
	for _, style := range []string{"rectangular", "scalloped", "mossy"} {
		maps, err := TsltrSynthesize(TsltrOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.35,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("tsltrSynthesize(%s): %v", style, err)
		}
		lrDiff := tsltrMeanColDiff(maps.HeightImg, 0, 63)
		interiorLRDiff := tsltrMeanColDiff(maps.HeightImg, 16, 15)
		if math.Abs(lrDiff-interiorLRDiff) > 12.0 {
			t.Fatalf("style %s horizontal wrap discontinuity: edgeDiff=%.2f interiorDiff=%.2f", style, lrDiff, interiorLRDiff)
		}
		tbDiff := tsltrMeanRowDiff(maps.HeightImg, 0, 63)
		interiorTBDiff := tsltrMeanRowDiff(maps.HeightImg, 16, 15)
		if math.Abs(tbDiff-interiorTBDiff) > 12.0 {
			t.Fatalf("style %s vertical wrap discontinuity: edgeDiff=%.2f interiorDiff=%.2f", style, tbDiff, interiorTBDiff)
		}
	}
}

func TestTexRoofSlateShinglesCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "roof", "-mode", "welsh-slate"},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "extra-arg", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-cols", "4", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-preset", "english-slate", "-o", outDir},
		{"gen", "tex", "roof", "-repeat", "4", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-size", "8", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-size", "8192", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "roof", "-mode", "welsh-slate", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestTexRoofSlateShinglesWxH(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "roof", "-mode", "mossy-slate", "-size", "32x16", "-o", outDir}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if b := clikittest.ReadNRGBA(t, filepath.Join(outDir, name)).Bounds(); b.Dx() != 32 || b.Dy() != 16 {
			t.Errorf("%s is %dx%d, want 32x16", name, b.Dx(), b.Dy())
		}
	}
}

func tsltrMeanRGB(img *image.NRGBA) (r, g, b float64) {
	bnds := img.Bounds()
	n := float64(bnds.Dx() * bnds.Dy())
	for y := bnds.Min.Y; y < bnds.Max.Y; y++ {
		for x := bnds.Min.X; x < bnds.Max.X; x++ {
			off := img.PixOffset(x, y)
			r += float64(img.Pix[off]) / 255.0
			g += float64(img.Pix[off+1]) / 255.0
			b += float64(img.Pix[off+2]) / 255.0
		}
	}
	return r / n, g / n, b / n
}

func tsltrMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tsltrMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}
