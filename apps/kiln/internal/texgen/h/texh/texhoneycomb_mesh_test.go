package texh

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexHexMeshAllStylesAndOutputs(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]thxmsReport, len(thxmsStyles))

	for _, style := range thxmsStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "honeycomb",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.4",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc thxmsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 4 || doc.Wear != 0.4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.10 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.05 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			expectedPaths := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, p := range expectedPaths {
				want := filepath.Join(outDir, name)
				if p != want {
					t.Fatalf("expected %s path %q, got %q", name, want, p)
				}
				img := thxmsReadTestPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify tangent-space normals point outward (B >= 128).
			normalImg := thxmsReadTestPNG(t, doc.Normal)
			for i := 0; i < len(normalImg.Pix); i += 4 {
				if normalImg.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected positive tangent-space normal Z, got B=%d", style, normalImg.Pix[i+2])
				}
			}

			// Verify scalar maps are grayscale.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := thxmsReadTestPNG(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			reports[style] = doc.thxmsReport
		})
	}

	// Sci-fi solid armor plates should have higher mean height and AO than open honeycomb grille.
	if reports["mesh-armor"].MeanHeight <= reports["grille"].MeanHeight+0.20 {
		t.Fatalf("expected mesh-armor meanHeight (%.4f) > grille (%.4f) + 0.20",
			reports["mesh-armor"].MeanHeight, reports["grille"].MeanHeight)
	}
	if reports["mesh-armor"].MeanAO <= reports["grille"].MeanAO+0.20 {
		t.Fatalf("expected mesh-armor meanAO (%.4f) > grille (%.4f) + 0.20",
			reports["mesh-armor"].MeanAO, reports["grille"].MeanAO)
	}
}

func TestTexHexMeshDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{outA, "77"},
		{outB, "77"},
		{outC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "honeycomb",
			"-o", tc.outDir,
			"-style", "grating",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.55",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.outDir) || !strings.Contains(stdout.String(), "style=grating") {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not deterministic for identical options", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(outA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatal("expected different seed to produce different albedo")
	}
}

func TestTexHexMeshWearAndTintVariations(t *testing.T) {
	clean, err := thxmsSynthesize(thxmsOptions{
		Style:  "mesh-armor",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("synthesize clean: %v", err)
	}
	worn, err := thxmsSynthesize(thxmsOptions{
		Style:  "mesh-armor",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.95,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("synthesize worn: %v", err)
	}
	if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
		t.Fatal("expected -wear 0.95 to differ from -wear 0.0")
	}
	if worn.meanRoughness >= clean.meanRoughness {
		t.Fatalf("expected mesh-armor metallic edge wear to lower mean roughness: worn=%.4f clean=%.4f",
			worn.meanRoughness, clean.meanRoughness)
	}

	tinted, err := thxmsSynthesize(thxmsOptions{
		Style:  "grille",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#C84020",
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("synthesize tinted: %v", err)
	}
	var sumR, sumB float64
	for i := 0; i < len(tinted.albedo.Pix); i += 4 {
		sumR += float64(tinted.albedo.Pix[i])
		sumB += float64(tinted.albedo.Pix[i+2])
	}
	if sumR <= sumB*1.25 {
		t.Fatalf("expected warm red-orange tint to boost R over B: sumR=%.0f sumB=%.0f", sumR, sumB)
	}

	// Verify seamless tiling on normal and height maps as well.
	if seam := thxmsSeamlessEdgeDiff(tinted.height); seam > 0.08 {
		t.Fatalf("expected seamless height map, got edgeDiff=%.4f", seam)
	}
	if seam := thxmsSeamlessEdgeDiff(tinted.normal); seam > 0.14 {
		t.Fatalf("expected seamless normal map, got edgeDiff=%.4f", seam)
	}
}

func TestTexHexMeshCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "honeycomb", "-style", "grating"},
		{"gen", "tex", "honeycomb", "-style", "grating", "extra-arg", "-o", outDir},
		{"gen", "tex", "honeycomb", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-size", "8"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "honeycomb", "-style", "grating", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d; stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func thxmsReadTestPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return out
}
