package texa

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

func TestTexAnodizedAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanRough := make(map[string]float64, len(tandzStyles))
	meanLuma := make(map[string]float64, len(tandzStyles))
	meanRGB := make(map[string][3]float64, len(tandzStyles))

	for _, style := range tandzStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "anodized_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "anodized",
				"-o", outDir,
				"-style", style,
				"-size", "96",
				"-repeat", "3",
				"-wear", "0.4",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style=%s exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tandzResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 96 || doc.Style != style || doc.Repeat != 3 || doc.Wear != 0.4 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.OutDir != outDir ||
				doc.Albedo != filepath.Join(outDir, "albedo.png") ||
				doc.Normal != filepath.Join(outDir, "normal.png") ||
				doc.Roughness != filepath.Join(outDir, "roughness.png") ||
				doc.AO != filepath.Join(outDir, "ao.png") ||
				doc.Height != filepath.Join(outDir, "height.png") {
				t.Fatalf("unexpected output paths: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style=%s implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanHeight <= 0.1 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style=%s implausible meanHeight=%.4f", style, doc.MeanHeight)
			}
			if doc.MeanRoughness <= 0.1 || doc.MeanRoughness >= 0.90 {
				t.Fatalf("style=%s implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.5 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanRough[style] = doc.MeanRoughness
			meanLuma[style] = doc.MeanLuminance

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := tandzReadNRGBA(t, p)
				if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
					t.Fatalf("%s bounds = %v, want 96x96", p, img.Bounds())
				}
			}

			// Grayscale maps must have R == G == B.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tandzReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			// Tangent-space normal map must point outward (Z > 0, so B > 128).
			normImg := tandzReadNRGBA(t, doc.Normal)
			for i := 0; i < len(normImg.Pix); i += 4 {
				if normImg.Pix[i+2] <= 128 {
					t.Fatalf("style=%s expected normal B > 128, got %d at offset %d", style, normImg.Pix[i+2], i)
				}
			}

			meanRGB[style] = tandzMeanRGB(tandzReadNRGBA(t, doc.Albedo))
		})
	}

	// Verify distinct material signatures across styles.
	if meanRough[tandzStyleTitanium] <= meanRough[tandzStyleCobalt]+0.12 {
		t.Fatalf("expected bead-blasted titanium roughness (%.4f) > satin cobalt (%.4f) + 0.12",
			meanRough[tandzStyleTitanium], meanRough[tandzStyleCobalt])
	}
	if meanLuma[tandzStyleGunmetal] >= meanLuma[tandzStyleTitanium]-0.10 {
		t.Fatalf("expected gunmetal luminance (%.4f) darker than titanium (%.4f)",
			meanLuma[tandzStyleGunmetal], meanLuma[tandzStyleTitanium])
	}
	cobaltRGB := meanRGB[tandzStyleCobalt]
	if cobaltRGB[2] <= cobaltRGB[0]*1.8 || cobaltRGB[2] <= cobaltRGB[1]*1.25 {
		t.Fatalf("expected royal-cobalt blue channel to dominate, got RGB=%v", cobaltRGB)
	}

	// Verify plain text output mode.
	textDir := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "anodized",
		"-o", textDir,
		"-style", "titanium",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "32x32") ||
		!strings.Contains(stdout.String(), "style=titanium") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexAnodizedSeamlessAndDeterministic(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical PNG files across all 5 maps.
	dirA := filepath.Join(dir, "run_a")
	dirB := filepath.Join(dir, "run_b")
	dirC := filepath.Join(dir, "run_c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "123"},
		{dirB, "123"},
		{dirC, "999"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "anodized",
			"-o", tc.out,
			"-style", "gunmetal",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %d stderr=%s", tc.out, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		rawA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A %s: %v", name, err)
		}
		rawB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B %s: %v", name, err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("%s is not byte-identical for identical options", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatalf("expected different seed to produce different albedo.png")
	}

	// Exact mathematical periodicity across tile boundaries (u=0 vs u=1, v=0 vs v=1).
	for _, style := range tandzStyles {
		opts := tandzOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Repeat: 3,
			Wear:   0.45,
			Seed:   42,
		}
		for i := 0; i < 16; i++ {
			tCoord := float64(i) / 16.0
			sL := tandzEvalPixel(0.0, tCoord, opts)
			sR := tandzEvalPixel(1.0, tCoord, opts)
			sT := tandzEvalPixel(tCoord, 0.0, opts)
			sB := tandzEvalPixel(tCoord, 1.0, opts)
			if !tandzSampleNear(sL, sR, 1e-12) {
				t.Fatalf("style=%s horizontal boundary discontinuity at v=%.3f: %+v vs %+v", style, tCoord, sL, sR)
			}
			if !tandzSampleNear(sT, sB, 1e-12) {
				t.Fatalf("style=%s vertical boundary discontinuity at u=%.3f: %+v vs %+v", style, tCoord, sT, sB)
			}
		}

		maps := tandzSynthesize(opts)
		if maps.seamlessEdgeDiff > 0.06 {
			t.Fatalf("style=%s albedo seamlessEdgeDiff=%.4f > 0.06", style, maps.seamlessEdgeDiff)
		}
		if normalSeam := tandzSeamlessEdgeDiff(maps.normal); normalSeam > 0.12 {
			t.Fatalf("style=%s normal seamlessEdgeDiff=%.4f > 0.12", style, normalSeam)
		}
	}
}

func TestTexAnodizedWearAndTintVariations(t *testing.T) {
	// Wear variation: higher wear exposes more bright bare silver on gunmetal, raising luminance and lowering roughness.
	clean := tandzSynthesize(tandzOptions{
		Width:  64,
		Height: 64,
		Style:  tandzStyleGunmetal,
		Repeat: 3,
		Wear:   0.0,
		Seed:   42,
	})
	worn := tandzSynthesize(tandzOptions{
		Width:  64,
		Height: 64,
		Style:  tandzStyleGunmetal,
		Repeat: 3,
		Wear:   1.0,
		Seed:   42,
	})
	if worn.meanLuminance <= clean.meanLuminance+0.015 {
		t.Fatalf("expected worn gunmetal luminance (%.4f) > clean (%.4f) + 0.015", worn.meanLuminance, clean.meanLuminance)
	}
	if worn.meanRoughness >= clean.meanRoughness-0.005 {
		t.Fatalf("expected worn gunmetal roughness (%.4f) < clean (%.4f) - 0.005", worn.meanRoughness, clean.meanRoughness)
	}

	// Tint variation: crimson hex override on cobalt should shift dominant channel from blue to red.
	dir := t.TempDir()
	outDir := filepath.Join(dir, "crimson")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "anodized",
		"-o", outDir,
		"-style", "cobalt",
		"-size", "64",
		"-repeat", "3",
		"-tint", "#B81D33",
		"-wear", "0.25",
		"-seed", "42",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("crimson tint exit=%d stderr=%s", code, stderr.String())
	}
	var doc tandzResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal crimson json: %v", err)
	}
	if doc.Tint != "#B81D33" {
		t.Fatalf("expected normalized tint #B81D33, got %q", doc.Tint)
	}
	rgb := tandzMeanRGB(tandzReadNRGBA(t, doc.Albedo))
	if rgb[0] <= rgb[1]*1.8 || rgb[0] <= rgb[2]*1.5 {
		t.Fatalf("expected crimson tint red channel to dominate, got RGB=%v", rgb)
	}
}

func TestTexAnodizedCLIUsageErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := [][]string{
		{"gen", "tex", "anodized"},
		{"gen", "tex", "anodized", "extra-arg", "-o", outDir},
		{"gen", "tex", "anodized", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "anodized", "-o", outDir, "-size", "8"},
		{"gen", "tex", "anodized", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "anodized", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "anodized", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "anodized", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "anodized", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "anodized", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "anodized", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args=%v exit=%d, want %d; stdout=%s stderr=%s", args, code, ExitUsage, stdout.String(), stderr.String())
		}
	}
}

func tandzReadNRGBA(t *testing.T, path string) *image.NRGBA {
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

func tandzMeanRGB(img *image.NRGBA) [3]float64 {
	var sum [3]float64
	n := float64(len(img.Pix) / 4)
	for i := 0; i < len(img.Pix); i += 4 {
		sum[0] += float64(img.Pix[i]) / 255.0
		sum[1] += float64(img.Pix[i+1]) / 255.0
		sum[2] += float64(img.Pix[i+2]) / 255.0
	}
	return [3]float64{sum[0] / n, sum[1] / n, sum[2] / n}
}

func tandzSampleNear(a, b tandzSample, eps float64) bool {
	return math.Abs(a.albedo.r-b.albedo.r) <= eps &&
		math.Abs(a.albedo.g-b.albedo.g) <= eps &&
		math.Abs(a.albedo.b-b.albedo.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.crevice-b.crevice) <= eps
}
