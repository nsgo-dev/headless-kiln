package texd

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

func TestTexRedClayAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]trdclReport, len(trdclStyles))

	for _, style := range trdclStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "dirt",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc trdclResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness < 0.50 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, p := range expectedFiles {
				wantPath := filepath.Join(outDir, name)
				if p != wantPath {
					t.Fatalf("style %s: %s path=%q, want %q", style, name, p, wantPath)
				}
				img := trdclReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v, want 64x64", style, name, img.Bounds())
				}
				switch name {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: normal map Z/B=%d < 128", style, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)",
								style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.trdclReport
		})
	}

	// Verify distinct visual character across the 3 styles.
	if reports["terracotta"].MeanLuminance <= reports["laterite"].MeanLuminance {
		t.Fatalf("expected sun-baked terracotta (luma=%.4f) brighter than deep iron-rich laterite (luma=%.4f)",
			reports["terracotta"].MeanLuminance, reports["laterite"].MeanLuminance)
	}
	if reports["canyon"].ContrastStdDev <= 0.02 {
		t.Fatalf("expected eroded canyon clay to have clear ridge/alkali contrast, got %.4f",
			reports["canyon"].ContrastStdDev)
	}
}

func TestTexRedClayTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "terracotta_txt")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "dirt",
		"-o", outDir,
		"-style", "terracotta",
		"-size", "32",
		"-repeat", "3",
		"-wear", "0.25",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outDir) || !strings.Contains(out, "style=terracotta") || !strings.Contains(out, "repeat=3") {
		t.Fatalf("unexpected text output: %q", out)
	}
}

func TestTexRedClayDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "55"},
		{dirB, "55"},
		{dirC, "56"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "dirt",
			"-o", tc.out,
			"-style", "canyon",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s exit=%d stderr=%s", tc.seed, code, stderr.String())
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
			t.Fatalf("%s is not byte-identical for identical seeds", name)
		}
		if bytes.Equal(aBytes, cBytes) {
			t.Fatalf("%s did not change for different seeds", name)
		}
	}

	// Verify seamless toroidal continuity on all 3 styles.
	for _, style := range trdclStyles {
		maps, err := trdclSynthesize(trdclOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 2,
			Wear:   0.4,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("trdclSynthesize(%s): %v", style, err)
		}
		lrDiff := trdclMeanColDiff(maps.height, 0, 127)
		intLR := trdclMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrDiff-intLR) > 6.0 {
			t.Fatalf("style %s: horizontal seam discontinuity edge=%.2f interior=%.2f", style, lrDiff, intLR)
		}
		tbDiff := trdclMeanRowDiff(maps.height, 0, 127)
		intTB := trdclMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbDiff-intTB) > 6.0 {
			t.Fatalf("style %s: vertical seam discontinuity edge=%.2f interior=%.2f", style, tbDiff, intTB)
		}
		if maps.report.SeamDiff > 0.08 {
			t.Fatalf("style %s: albedo SeamDiff=%.4f exceeds 0.08", style, maps.report.SeamDiff)
		}
	}
}

func TestTexRedClayWearAndTintVariations(t *testing.T) {
	// Wear variation: higher wear deepens cracks/dust and alters height, AO, and albedo.
	lowWear, err := trdclSynthesize(trdclOptions{
		Style:  "laterite",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := trdclSynthesize(trdclOptions{
		Style:  "laterite",
		Width:  64,
		Height: 64,
		Repeat: 2,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatal("expected -wear variation to change albedo")
	}
	if highWear.report.MeanAO >= lowWear.report.MeanAO {
		t.Fatalf("expected high wear AO (%.4f) < low wear AO (%.4f) due to stronger desiccation cracks",
			highWear.report.MeanAO, lowWear.report.MeanAO)
	}

	// Tint variation: blue-slate tint should clearly increase B relative to default red clay.
	base, err := trdclSynthesize(trdclOptions{
		Style:  "terracotta",
		Width:  48,
		Height: 48,
		Repeat: 2,
		Wear:   0.3,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	tinted, err := trdclSynthesize(trdclOptions{
		Style:  "terracotta",
		Width:  48,
		Height: 48,
		Repeat: 2,
		Tint:   "#2E5FA8",
		Wear:   0.3,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	baseB := trdclMeanChannel(base.albedo, 2)
	tintedB := trdclMeanChannel(tinted.albedo, 2)
	if tintedB <= baseB+25.0 {
		t.Fatalf("expected blue -tint to raise mean B channel (base=%.1f tinted=%.1f)", baseB, tintedB)
	}
}

func TestTexRedClayCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "invalid")
	cases := [][]string{
		{"gen", "tex", "dirt", "-style", "laterite"},
		{"gen", "tex", "dirt", "-style", "laterite", "extra-arg", "-o", outDir},
		{"gen", "tex", "dirt", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-size", "8"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-tint", "not-hex"},
		{"gen", "tex", "dirt", "-style", "laterite", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func trdclReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x, y, img.At(x, y))
		}
	}
	return dst
}

func trdclMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func trdclMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func trdclMeanChannel(img *image.NRGBA, ch int) float64 {
	var sum float64
	n := len(img.Pix) / 4
	for i := ch; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i])
	}
	return sum / float64(n)
}
