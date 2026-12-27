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

func TestTexCrackedAsphaltCLIAndStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, 3)
	meanRoughByStyle := make(map[string]float64, 3)

	for _, style := range tcrkaListStyles() {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "ca_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "asphalt",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.35",
				"-seed", "73",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tcrkaResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 73 || doc.Tint != "none" {
				t.Fatalf("unexpected report metadata: %+v", doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.04 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanHeight >= 0.98 {
				t.Fatalf("style %s: implausible meanHeight=%.4f", style, doc.MeanHeight)
			}
			if doc.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.14", style, doc.SeamlessEdgeDiff)
			}

			meanLumaByStyle[style] = doc.MeanLuminance
			meanRoughByStyle[style] = doc.MeanRoughness

			allPaths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range allPaths {
				img := tcrkaReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tcrkaHasPixelVariance(img) {
					t.Fatalf("%s appears flat/constant", p)
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tcrkaReadPNG(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s expected opaque grayscale pixel, got (%d,%d,%d,%d)",
							p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map has +Z blue channel >= 128.
			normImg := tcrkaReadPNG(t, doc.Normal)
			for i := 0; i < len(normImg.Pix); i += 4 {
				if normImg.Pix[i+2] < 128 {
					t.Fatalf("normal map %s expected B >= 128, got %d", doc.Normal, normImg.Pix[i+2])
				}
			}
		})
	}

	// Sun-bleached highway asphalt should be brighter and rougher than rain-dampened wet tarmac.
	if meanLumaByStyle["tarseal"] <= meanLumaByStyle["rain-damp"]+0.08 {
		t.Fatalf("expected sun-bleached tarseal luminance (%.4f) > rain-damp tarmac (%.4f)",
			meanLumaByStyle["tarseal"], meanLumaByStyle["rain-damp"])
	}
	if meanRoughByStyle["rain-damp"] >= meanRoughByStyle["tarseal"]-0.20 {
		t.Fatalf("expected rain-damp tarmac roughness (%.4f) much smoother than tarseal (%.4f)",
			meanRoughByStyle["rain-damp"], meanRoughByStyle["tarseal"])
	}

	// Verify directory output mode and text stdout.
	outDir := filepath.Join(dir, "dir_out") + string(os.PathSeparator)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "asphalt",
		"-o", outDir,
		"-style", "tarseal",
		"-size", "32",
		"-repeat", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("directory output mode failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") || !strings.Contains(stdout.String(), "style=tarseal") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in output directory: %v", name, err)
		}
	}
}

func TestTexCrackedAsphaltSeamlessAndDeterminism(t *testing.T) {
	// Exact toroidal periodicity at u=0 vs u=1 and v=0 vs v=1 for all styles.
	for _, style := range []tcrkaStyle{tcrkaStyleTarSeal, tcrkaStylePatched, tcrkaStyleWet} {
		opts := tcrkaOptions{
			Width:      64,
			Height:     64,
			Repeat:     4,
			Style:      style,
			TintName:   "slate",
			TintRGB:    tcrkaRGB{0.36, 0.42, 0.48},
			TintActive: true,
			Wear:       0.45,
			Seed:       42,
		}
		for i := 0; i < 16; i++ {
			coord := float64(i) / 16.0
			sx0 := tcrkaEvalPixel(0.0, coord, opts)
			sx1 := tcrkaEvalPixel(1.0, coord, opts)
			if !tcrkaSamplesClose(sx0, sx1, 1e-9) {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: %+v vs %+v", style, coord, sx0, sx1)
			}
			sy0 := tcrkaEvalPixel(coord, 0.0, opts)
			sy1 := tcrkaEvalPixel(coord, 1.0, opts)
			if !tcrkaSamplesClose(sy0, sy1, 1e-9) {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: %+v vs %+v", style, coord, sy0, sy1)
			}
		}
	}

	// Deterministic output for identical seed and variation for different seeds.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	tcrkaRunOK(t, []string{"gen", "tex", "asphalt", "-o", outA, "-style", "patched", "-size", "64", "-repeat", "4", "-seed", "99"})
	tcrkaRunOK(t, []string{"gen", "tex", "asphalt", "-o", outB, "-style", "patched", "-size", "64", "-repeat", "4", "-seed", "99"})
	tcrkaRunOK(t, []string{"gen", "tex", "asphalt", "-o", outC, "-style", "patched", "-size", "64", "-repeat", "4", "-seed", "100"})

	for _, suffix := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(outA, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(outA, suffix), err)
		}
		bBytes, err := os.ReadFile(filepath.Join(outB, suffix))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(outB, suffix), err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("expected byte-identical %s for identical seed", suffix)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(outA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatalf("expected different albedo for different seeds")
	}
}

func TestTexCrackedAsphaltTintAndWearEffects(t *testing.T) {
	// Hex tint shifts channel balance cleanly.
	_, hexRGB, active, err := tcrkaParseTint("#18cc44")
	if err != nil || !active {
		t.Fatalf("parse hex tint failed: active=%v err=%v", active, err)
	}
	greenMaps := tcrkaSynthesize(tcrkaOptions{
		Width: 48, Height: 48, Repeat: 4, Style: tcrkaStyleTarSeal,
		TintName: "#18cc44", TintRGB: hexRGB, TintActive: true,
		Wear: 0.2, Seed: 42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(greenMaps.albedo.Pix); i += 4 {
		sumR += float64(greenMaps.albedo.Pix[i])
		sumG += float64(greenMaps.albedo.Pix[i+1])
		sumB += float64(greenMaps.albedo.Pix[i+2])
	}
	if sumG <= sumR*1.25 || sumG <= sumB*1.20 {
		t.Fatalf("expected green hex tint to dominate G channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	// Higher wear increases crack density & raveling (deepens occlusion and increases roughness).
	cleanMaps := tcrkaSynthesize(tcrkaOptions{
		Width: 48, Height: 48, Repeat: 4, Style: tcrkaStyleTarSeal, TintName: "none", Wear: 0.0, Seed: 42,
	})
	wornMaps := tcrkaSynthesize(tcrkaOptions{
		Width: 48, Height: 48, Repeat: 4, Style: tcrkaStyleTarSeal, TintName: "none", Wear: 0.90, Seed: 42,
	})
	if wornMaps.meanAO >= cleanMaps.meanAO-0.02 {
		t.Fatalf("expected wear=0.90 AO (%.4f) < wear=0 AO (%.4f)",
			wornMaps.meanAO, cleanMaps.meanAO)
	}
	if wornMaps.meanRoughness <= cleanMaps.meanRoughness+0.02 {
		t.Fatalf("expected wear=0.90 roughness (%.4f) > wear=0 roughness (%.4f)",
			wornMaps.meanRoughness, cleanMaps.meanRoughness)
	}
}

func TestTexCrackedAsphaltCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPrefix := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "asphalt", "-style", "tarseal"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "extra-arg", "-o", outPrefix},
		{"gen", "tex", "asphalt", "-o", outPrefix, "-style", "unknown"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-size", "8"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-size", "8192"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-repeat", "0"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-repeat", "128"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-tint", "magenta-invalid"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-wear", "-0.1"},
		{"gen", "tex", "asphalt", "-style", "tarseal", "-o", outPrefix, "-wear", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcrkaRunOK(t *testing.T, args []string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("args %v failed with exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
}

func tcrkaReadPNG(t *testing.T, path string) *image.NRGBA {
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
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tcrkaHasPixelVariance(img *image.NRGBA) bool {
	if len(img.Pix) < 8 {
		return false
	}
	r0, g0, b0 := img.Pix[0], img.Pix[1], img.Pix[2]
	for i := 4; i < len(img.Pix); i += 4 {
		if img.Pix[i] != r0 || img.Pix[i+1] != g0 || img.Pix[i+2] != b0 {
			return true
		}
	}
	return false
}

func tcrkaSamplesClose(a, b tcrkaSample, eps float64) bool {
	return math.Abs(a.albedo.r-b.albedo.r) <= eps &&
		math.Abs(a.albedo.g-b.albedo.g) <= eps &&
		math.Abs(a.albedo.b-b.albedo.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.ao-b.ao) <= eps &&
		math.Abs(a.slopeX-b.slopeX) <= eps &&
		math.Abs(a.slopeY-b.slopeY) <= eps
}
