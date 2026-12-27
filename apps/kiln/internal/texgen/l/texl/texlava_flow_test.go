package texl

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

func TestTexLavaFlowCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "magma_set")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "lava",
		"-o", outDir,
		"-style", "magma",
		"-size", "64",
		"-repeat", "3",
		"-wear", "0.3",
		"-seed", "17",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex lava exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tlvfvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" ||
		doc.OutDir != outDir || doc.Style != "magma" ||
		doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.3 || doc.Seed != 17 {
		t.Fatalf("unexpected doc: %+v", doc)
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
	if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 || doc.MeanHeight <= 0 ||
		doc.MeanRoughness <= 0 || doc.MeanAO <= 0 || doc.MoltenFraction <= 0 {
		t.Fatalf("expected positive magma metrics, got %+v", doc)
	}

	albedo := tlvfvReadPNG(t, expectedFiles["albedo"])
	if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
		t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
	}

	normal := tlvfvReadPNG(t, expectedFiles["normal"])
	if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
		t.Fatalf("normal unexpected size: %v", normal.Bounds())
	}
	for i := 0; i < len(normal.Pix); i += 4 {
		if normal.Pix[i+2] < 128 {
			t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
		}
	}

	for _, key := range []string{"roughness", "ao", "height"} {
		img := tlvfvReadPNG(t, expectedFiles[key])
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected size: %v", key, img.Bounds())
		}
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
				t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", key, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
			}
		}
	}

	// Text mode with pahoehoe style and tint override.
	textDir := filepath.Join(dir, "pahoehoe_set")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "lava",
		"-o", textDir,
		"-style", "pahoehoe",
		"-size", "48",
		"-repeat", "2",
		"-tint", "#3B4A6B",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex lava text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=pahoehoe") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexLavaFlowAllStylesAndPBRContrast(t *testing.T) {
	styles := []string{"magma", "pahoehoe", "glassy"}
	reports := make(map[string]tlvfvReport, len(styles))

	for _, style := range styles {
		maps, err := tlvfvSynthesize(tlvfvOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.3,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tlvfvSynthesize(%s): %v", style, err)
		}
		reports[style] = maps.report
		if maps.report.ContrastStdDev <= 0.005 {
			t.Fatalf("style %s has unexpectedly flat contrast: %.4f", style, maps.report.ContrastStdDev)
		}
	}

	// Magma has significant glowing molten fissures; obsidian is fully cooled volcanic glass.
	if reports["magma"].MoltenFraction <= 0.05 {
		t.Fatalf("expected magma molten fraction > 0.05, got %.4f", reports["magma"].MoltenFraction)
	}
	if reports["glassy"].MoltenFraction != 0 {
		t.Fatalf("expected glassy molten fraction == 0, got %.4f", reports["glassy"].MoltenFraction)
	}

	// Obsidian vitreous facets should be noticeably glossier (lower roughness) than matte basalt magma crust.
	if reports["glassy"].MeanRoughness >= reports["magma"].MeanRoughness-0.15 {
		t.Fatalf("expected glassy roughness (%.4f) < magma roughness (%.4f) - 0.15",
			reports["glassy"].MeanRoughness, reports["magma"].MeanRoughness)
	}
}

func TestTexLavaFlowDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "lava",
			"-o", tc.outDir,
			"-style", "magma",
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
			t.Fatalf("expected deterministic byte-identical %s for same seed", name)
		}
		if bytes.Equal(bytesA, bytesC) {
			t.Fatalf("expected distinct %s for different seeds", name)
		}
	}

	// Verify exact mathematical periodicity and image wrap continuity for every style.
	seedBase := uint64(0x123456789ABCDEF0)
	for _, style := range tlvfvValidStyles {
		for i := 0; i < 16; i++ {
			tCoord := float64(i) / 16.0
			var h0, h1, v0, v1 float64
			switch style {
			case "magma":
				_, h0, _, _, _ = tlvfvSampleMagma(0, tCoord, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, h1, _, _, _ = tlvfvSampleMagma(1, tCoord, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, v0, _, _, _ = tlvfvSampleMagma(tCoord, 0, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, v1, _, _, _ = tlvfvSampleMagma(tCoord, 1, 3, 0.35, false, tlvfvRGB{}, seedBase)
			case "pahoehoe":
				_, h0, _, _, _ = tlvfvSamplePahoehoe(0, tCoord, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, h1, _, _, _ = tlvfvSamplePahoehoe(1, tCoord, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, v0, _, _, _ = tlvfvSamplePahoehoe(tCoord, 0, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, v1, _, _, _ = tlvfvSamplePahoehoe(tCoord, 1, 3, 0.35, false, tlvfvRGB{}, seedBase)
			case "glassy":
				_, h0, _, _, _ = tlvfvSampleObsidian(0, tCoord, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, h1, _, _, _ = tlvfvSampleObsidian(1, tCoord, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, v0, _, _, _ = tlvfvSampleObsidian(tCoord, 0, 3, 0.35, false, tlvfvRGB{}, seedBase)
				_, v1, _, _, _ = tlvfvSampleObsidian(tCoord, 1, 3, 0.35, false, tlvfvRGB{}, seedBase)
			}
			if math.Abs(h0-h1) > 1e-12 {
				t.Fatalf("style %s not horizontally periodic at v=%.3f: %.12f != %.12f", style, tCoord, h0, h1)
			}
			if math.Abs(v0-v1) > 1e-12 {
				t.Fatalf("style %s not vertically periodic at u=%.3f: %.12f != %.12f", style, tCoord, v0, v1)
			}
		}

		maps, err := tlvfvSynthesize(tlvfvOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.35,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("tlvfvSynthesize(%s): %v", style, err)
		}
		lrDiff := tlvfvMeanColDiff(maps.height, 0, 127)
		interiorLRDiff := tlvfvMeanInteriorColDiff(maps.height)
		if math.Abs(lrDiff-interiorLRDiff) > math.Max(12.0, interiorLRDiff*0.5) {
			t.Fatalf("style %s horizontal seam mismatch: edgeDiff=%.2f interiorDiff=%.2f", style, lrDiff, interiorLRDiff)
		}
		tbDiff := tlvfvMeanRowDiff(maps.height, 0, 127)
		interiorTBDiff := tlvfvMeanInteriorRowDiff(maps.height)
		if math.Abs(tbDiff-interiorTBDiff) > math.Max(12.0, interiorTBDiff*0.5) {
			t.Fatalf("style %s vertical seam mismatch: edgeDiff=%.2f interiorDiff=%.2f", style, tbDiff, interiorTBDiff)
		}
	}
}

func TestTexLavaFlowWearAndTintVariations(t *testing.T) {
	lowWear, err := tlvfvSynthesize(tlvfvOptions{
		Style:  "glassy",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tlvfvSynthesize(tlvfvOptions{
		Style:  "glassy",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   1.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if highWear.report.MeanRoughness <= lowWear.report.MeanRoughness+0.05 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.05",
			highWear.report.MeanRoughness, lowWear.report.MeanRoughness)
	}

	baseMagma, err := tlvfvSynthesize(tlvfvOptions{
		Style:  "magma",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("baseMagma: %v", err)
	}
	tintedMagma, err := tlvfvSynthesize(tlvfvOptions{
		Style:  "magma",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#2080FF",
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tintedMagma: %v", err)
	}
	baseBlue := tlvfvMeanChannel(baseMagma.albedo, 2)
	tintedBlue := tlvfvMeanChannel(tintedMagma.albedo, 2)
	if tintedBlue <= baseBlue+15.0 {
		t.Fatalf("expected blue tint to raise mean blue channel: base=%.2f tinted=%.2f", baseBlue, tintedBlue)
	}
}

func TestTexLavaFlowCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")

	cases := [][]string{
		{"gen", "tex", "lava", "-style", "magma"},
		{"gen", "tex", "lava", "-style", "magma", "extra-arg", "-o", outDir},
		{"gen", "tex", "lava", "-style", "unknown", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-size", "8", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-size", "8192", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-repeat", "32", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "lava", "-style", "magma", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tlvfvReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return dst
}

func tlvfvMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tlvfvMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tlvfvMeanInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += tlvfvMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func tlvfvMeanInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += tlvfvMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}

func tlvfvMeanChannel(img *image.NRGBA, ch int) float64 {
	b := img.Bounds()
	total := b.Dx() * b.Dy()
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			sum += float64(img.Pix[img.PixOffset(x, y)+ch])
		}
	}
	return sum / float64(total)
}
