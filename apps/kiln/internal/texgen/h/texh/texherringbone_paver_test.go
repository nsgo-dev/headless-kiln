package texh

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

func TestTexBrickHerringboneAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tbrkhReport, len(tbrkhStyles))

	for _, style := range tbrkhStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "herringbone",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tbrkhResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.92 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness < 0.40 || doc.MeanRoughness > 0.99 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO > 1.0 {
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
				img := tbrkhReadPNG(t, p)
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

			reports[style] = doc.tbrkhReport
		})
	}

	// Verify distinct visual character across the 3 styles.
	if reports["charcoal-brick"].MeanLuminance >= reports["redclay-brick"].MeanLuminance {
		t.Fatalf("expected charcoal clinker (luma=%.4f) darker than redclay (luma=%.4f)",
			reports["charcoal-brick"].MeanLuminance, reports["redclay-brick"].MeanLuminance)
	}
	if reports["terracotta-brick"].MeanLuminance <= reports["redclay-brick"].MeanLuminance {
		t.Fatalf("expected sand-swept terracotta (luma=%.4f) brighter than redclay (luma=%.4f)",
			reports["terracotta-brick"].MeanLuminance, reports["redclay-brick"].MeanLuminance)
	}
	if reports["charcoal-brick"].MeanRoughness >= reports["terracotta-brick"].MeanRoughness {
		t.Fatalf("expected vitrified charcoal clinker (rough=%.4f) smoother than dusty terracotta (rough=%.4f)",
			reports["charcoal-brick"].MeanRoughness, reports["terracotta-brick"].MeanRoughness)
	}
}

func TestTexBrickHerringboneTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "redclay_txt")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "herringbone",
		"-o", outDir,
		"-style", "redclay-brick",
		"-size", "32",
		"-repeat", "3",
		"-wear", "0.25",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outDir) || !strings.Contains(out, "style=redclay-brick") || !strings.Contains(out, "repeat=3") {
		t.Fatalf("unexpected text output: %q", out)
	}
}

func TestTexBrickHerringboneDeterministicAndSeamless(t *testing.T) {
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
			"gen", "tex", "herringbone",
			"-o", tc.out,
			"-style", "charcoal-brick",
			"-size", "64",
			"-repeat", "4",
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

	// Verify exact toroidal periodicity of the 45-degree herringbone cell evaluator.
	for _, rep := range []int{1, 2, 3, 4} {
		for i := 0; i < 16; i++ {
			tVal := float64(i) / 16.0
			c0 := tbrkhEvalHerringbone45(0.0, tVal, rep, 0.055, 0.06, 0.002, 42)
			c1 := tbrkhEvalHerringbone45(1.0, tVal, rep, 0.055, 0.06, 0.002, 42)
			if math.Abs(c0.sdf-c1.sdf) > 1e-9 || c0.tone != c1.tone || c0.orient != c1.orient {
				t.Fatalf("repeat=%d horizontal wrap mismatch at v=%.3f: %+v vs %+v", rep, tVal, c0, c1)
			}
			r0 := tbrkhEvalHerringbone45(tVal, 0.0, rep, 0.055, 0.06, 0.002, 42)
			r1 := tbrkhEvalHerringbone45(tVal, 1.0, rep, 0.055, 0.06, 0.002, 42)
			if math.Abs(r0.sdf-r1.sdf) > 1e-9 || r0.tone != r1.tone || r0.orient != r1.orient {
				t.Fatalf("repeat=%d vertical wrap mismatch at u=%.3f: %+v vs %+v", rep, tVal, r0, r1)
			}
		}
	}

	// Verify seamless toroidal continuity on all 3 styles.
	for _, style := range tbrkhStyles {
		maps, err := tbrkhSynthesize(tbrkhOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Wear:   0.4,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tbrkhSynthesize(%s): %v", style, err)
		}
		lrDiff := tbrkhMeanColDiff(maps.height, 0, 127)
		intLR := tbrkhMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrDiff-intLR) > 8.0 {
			t.Fatalf("style %s: horizontal seam discontinuity edge=%.2f interior=%.2f", style, lrDiff, intLR)
		}
		tbDiff := tbrkhMeanRowDiff(maps.height, 0, 127)
		intTB := tbrkhMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbDiff-intTB) > 8.0 {
			t.Fatalf("style %s: vertical seam discontinuity edge=%.2f interior=%.2f", style, tbDiff, intTB)
		}
		if maps.report.SeamDiff > 0.08 {
			t.Fatalf("style %s: albedo SeamDiff=%.4f exceeds 0.08", style, maps.report.SeamDiff)
		}
	}
}

func TestTexBrickHerringboneWearAndTintVariations(t *testing.T) {
	// Wear variation: higher wear widens joints, chips shoulders, and lowers AO.
	lowWear, err := tbrkhSynthesize(tbrkhOptions{
		Style:  "redclay-brick",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := tbrkhSynthesize(tbrkhOptions{
		Style:  "redclay-brick",
		Width:  64,
		Height: 64,
		Repeat: 4,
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
		t.Fatalf("expected high wear AO (%.4f) < low wear AO (%.4f) due to wider worn joints and edge chipping",
			highWear.report.MeanAO, lowWear.report.MeanAO)
	}

	// Tint variation: cobalt blue tint should clearly raise B channel on terracotta bricks.
	base, err := tbrkhSynthesize(tbrkhOptions{
		Style:  "terracotta-brick",
		Width:  48,
		Height: 48,
		Repeat: 4,
		Wear:   0.3,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	tinted, err := tbrkhSynthesize(tbrkhOptions{
		Style:  "terracotta-brick",
		Width:  48,
		Height: 48,
		Repeat: 4,
		Tint:   "#2E5FA8",
		Wear:   0.3,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("tinted: %v", err)
	}
	baseB := tbrkhMeanChannel(base.albedo, 2)
	tintedB := tbrkhMeanChannel(tinted.albedo, 2)
	if tintedB <= baseB+20.0 {
		t.Fatalf("expected blue -tint to raise mean B channel (base=%.1f tinted=%.1f)", baseB, tintedB)
	}
}

func TestTexBrickHerringboneCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "invalid")
	cases := [][]string{
		{"gen", "tex", "herringbone"},
		{"gen", "tex", "herringbone", "extra-arg", "-o", outDir},
		{"gen", "tex", "herringbone", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-size", "8"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-tint", "not-hex"},
		{"gen", "tex", "herringbone", "-style", "redclay-brick", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tbrkhReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tbrkhMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tbrkhMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tbrkhMeanChannel(img *image.NRGBA, ch int) float64 {
	var sum float64
	n := len(img.Pix) / 4
	for i := ch; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i])
	}
	return sum / float64(n)
}
