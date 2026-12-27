package texr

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

func TestTexTerracottaRoofAllStylesAndCLI(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(ttrcrStyles))

	for _, style := range ttrcrStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "roof_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "roof",
				"-o", outDir,
				"-mode", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.4",
				"-seed", "73",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc ttrcrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 73 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of range", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.02 {
				t.Fatalf("style %s: contrastStdDev=%.4f unexpectedly flat", style, doc.ContrastStdDev)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanRoughByStyle[style] = doc.MeanRoughness

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, gotPath := range expectedFiles {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("%s path = %q, want %q", name, gotPath, wantPath)
				}
				img := ttrcrReadPNG(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
				switch name {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("%s: inverted tangent-space normal Z=%d", name, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}
		})
	}

	// Glazed imperial-barrel tiles must be significantly glossier (lower roughness) than porous clay styles.
	if meanRoughByStyle["imperial-barrel"] >= meanRoughByStyle["spanish-barrel"]-0.30 {
		t.Fatalf("expected imperial-barrel roughness (%.4f) < spanish-barrel (%.4f) - 0.30",
			meanRoughByStyle["imperial-barrel"], meanRoughByStyle["spanish-barrel"])
	}
	if meanRoughByStyle["tuscan-barrel"] <= meanRoughByStyle["spanish-barrel"]+0.02 {
		t.Fatalf("expected weathered tuscan-barrel roughness (%.4f) > spanish-barrel (%.4f) + 0.02",
			meanRoughByStyle["tuscan-barrel"], meanRoughByStyle["spanish-barrel"])
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "roof",
		"-o", textDir,
		"-mode", "tuscan-barrel",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "mode=tuscan") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexTerracottaRoofDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "101"},
		{dirB, "101"},
		{dirC, "102"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "roof",
			"-o", tc.out,
			"-mode", "tuscan-barrel",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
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
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not byte-identical for same seed", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("expected different seeds to produce distinct albedo maps")
	}

	// Verify seamless horizontal and vertical wrap continuity across all styles.
	for _, style := range ttrcrStyles {
		maps, err := ttrcrSynthesize(ttrcrOptions{
			Width:  96,
			Height: 96,
			Style:  style,
			Repeat: 3,
			Wear:   0.35,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("ttrcrSynthesize(%s): %v", style, err)
		}
		lrDiff := ttrcrMeanColDiff(maps.Height, 0, 95)
		interiorLR := ttrcrMeanColDiff(maps.Height, 0, 1)
		if math.Abs(lrDiff-interiorLR) > 8.0 {
			t.Fatalf("style %s: horizontal height seam discontinuity edge=%.2f interior=%.2f", style, lrDiff, interiorLR)
		}
		tbDiff := ttrcrMeanRowDiff(maps.Height, 0, 95)
		interiorTB := ttrcrMeanRowDiff(maps.Height, 0, 1)
		if math.Abs(tbDiff-interiorTB) > 8.0 {
			t.Fatalf("style %s: vertical height seam discontinuity edge=%.2f interior=%.2f", style, tbDiff, interiorTB)
		}
		if seam := ttrcrSeamlessEdgeDiff(maps.Normal); seam > 0.12 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, seam)
		}
	}
}

func TestTexTerracottaRoofWearAndTint(t *testing.T) {
	lowWear, err := ttrcrSynthesize(ttrcrOptions{
		Width:  64,
		Height: 64,
		Style:  "tuscan-barrel",
		Repeat: 2,
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("lowWear: %v", err)
	}
	highWear, err := ttrcrSynthesize(ttrcrOptions{
		Width:  64,
		Height: 64,
		Style:  "tuscan-barrel",
		Repeat: 2,
		Wear:   1.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("highWear: %v", err)
	}
	if highWear.MeanRoughness <= lowWear.MeanRoughness+0.05 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear (%.4f) + 0.05",
			highWear.MeanRoughness, lowWear.MeanRoughness)
	}
	if bytes.Equal(lowWear.Albedo.Pix, highWear.Albedo.Pix) {
		t.Fatal("expected wear=1.0 to visibly alter albedo relative to wear=0.0")
	}

	// Jade-ceramic tint override on imperial tiles should shift green above red and blue.
	jade, err := ttrcrSynthesize(ttrcrOptions{
		Width:  64,
		Height: 64,
		Style:  "imperial-barrel",
		Repeat: 2,
		Tint:   "#2E8B6E",
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("jade tint: %v", err)
	}
	var sumR, sumG, sumB float64
	for i := 0; i < len(jade.Albedo.Pix); i += 4 {
		sumR += float64(jade.Albedo.Pix[i])
		sumG += float64(jade.Albedo.Pix[i+1])
		sumB += float64(jade.Albedo.Pix[i+2])
	}
	if sumG <= sumR*1.25 || sumG <= sumB*1.05 {
		t.Fatalf("expected jade tint #2E8B6E to elevate green channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}
}

func TestTexTerracottaRoofCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "roof", "-mode", "spanish-barrel"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "extra", "-o", outDir},
		{"gen", "tex", "roof", "-o", outDir, "-mode", "unknown"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-size", "8"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-tint", "not-hex"},
		{"gen", "tex", "roof", "-mode", "spanish-barrel", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func ttrcrReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	raw, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if img, ok := raw.(*image.NRGBA); ok {
		return img
	}
	b := raw.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, raw.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func ttrcrMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func ttrcrMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}
