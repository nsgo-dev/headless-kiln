package texca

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

func TestTexCarbonFiberWeaveCLIAndStyles(t *testing.T) {
	dir := t.TempDir()
	meanLumaByStyle := make(map[string]float64, 3)
	meanRoughByStyle := make(map[string]float64, 3)

	for _, style := range tcbwvListStyles() {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "cw_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "carbonfiber", "-style", "scuffed-twill",
				"-o", prefix,
				"-style", tcbwvPresetFor(style),
				"-size", "64",
				"-cells", "4",
				"-wear", "0.15",
				"-seed", "73",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tcbwvResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 73 || doc.Tint != "none" {
				t.Fatalf("unexpected report metadata: %+v", doc)
			}
			if doc.MeanLuminance <= 0.01 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.02 || doc.MeanRoughness >= 0.90 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanHeight >= 0.98 {
				t.Fatalf("style %s: implausible meanHeight=%.4f", style, doc.MeanHeight)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}

			meanLumaByStyle[style] = doc.MeanLuminance
			meanRoughByStyle[style] = doc.MeanRoughness

			allPaths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range allPaths {
				img := tcbwvReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tcbwvHasPixelVariance(img) {
					t.Fatalf("%s appears flat/constant", p)
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tcbwvReadPNG(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s expected opaque grayscale pixel, got (%d,%d,%d,%d)",
							p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map has +Z blue channel >= 128.
			normImg := tcbwvReadPNG(t, doc.Normal)
			for i := 0; i < len(normImg.Pix); i += 4 {
				if normImg.Pix[i+2] < 128 {
					t.Fatalf("normal map %s expected B >= 128, got %d", doc.Normal, normImg.Pix[i+2])
				}
			}
		})
	}

	if meanLumaByStyle["kevlar"] <= meanLumaByStyle["twill"]+0.08 {
		t.Fatalf("expected kevlar hybrid luminance (%.4f) to be clearly brighter than twill (%.4f)",
			meanLumaByStyle["kevlar"], meanLumaByStyle["twill"])
	}
	if meanRoughByStyle["twill"] >= 0.30 {
		t.Fatalf("expected glossy twill roughness < 0.30, got %.4f", meanRoughByStyle["twill"])
	}

	// Verify directory output mode and text stdout.
	outDir := filepath.Join(dir, "dir_out") + string(os.PathSeparator)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "carbonfiber", "-style", "scuffed-twill",
		"-o", outDir,
		"-style", tcbwvPresetFor("twill"),
		"-size", "32",
		"-cells", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("directory output mode failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "albedo.png") || !strings.Contains(stdout.String(), "style=twill") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in output directory: %v", name, err)
		}
	}
}

func TestTexCarbonFiberWeaveSeamlessAndDeterminism(t *testing.T) {
	// Exact toroidal periodicity at u=0 vs u=1 and v=0 vs v=1 for all styles.
	for _, style := range []tcbwvStyle{tcbwvStyleTwill, tcbwvStyleKevlar, tcbwvStyleForged} {
		opts := tcbwvOptions{
			Width:      64,
			Height:     64,
			Repeat:     4,
			Style:      style,
			TintName:   "blue",
			TintRGB:    tcbwvRGB{0.12, 0.34, 0.82},
			TintActive: true,
			Wear:       0.35,
			Seed:       42,
		}
		for i := 0; i < 16; i++ {
			coord := float64(i) / 16.0
			sx0 := tcbwvEvalPixel(0.0, coord, opts)
			sx1 := tcbwvEvalPixel(1.0, coord, opts)
			if !tcbwvSamplesClose(sx0, sx1, 1e-9) {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: %+v vs %+v", style, coord, sx0, sx1)
			}
			sy0 := tcbwvEvalPixel(coord, 0.0, opts)
			sy1 := tcbwvEvalPixel(coord, 1.0, opts)
			if !tcbwvSamplesClose(sy0, sy1, 1e-9) {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: %+v vs %+v", style, coord, sy0, sy1)
			}
		}
	}

	// Deterministic output for identical seed and variation for different seeds.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	tcbwvRunOK(t, []string{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outA, "-style", tcbwvPresetFor("forged"), "-size", "64", "-cells", "4", "-seed", "99"})
	tcbwvRunOK(t, []string{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outB, "-style", tcbwvPresetFor("forged"), "-size", "64", "-cells", "4", "-seed", "99"})
	tcbwvRunOK(t, []string{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outC, "-style", tcbwvPresetFor("forged"), "-size", "64", "-cells", "4", "-seed", "100"})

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

func TestTexCarbonFiberWeaveTintAndWearEffects(t *testing.T) {
	// Hex tint shifts channel balance cleanly.
	_, hexRGB, active, err := tcbwvParseTint("#18cc44")
	if err != nil || !active {
		t.Fatalf("parse hex tint failed: active=%v err=%v", active, err)
	}
	greenMaps := tcbwvSynthesize(tcbwvOptions{
		Width: 48, Height: 48, Repeat: 4, Style: tcbwvStyleTwill,
		TintName: "#18cc44", TintRGB: hexRGB, TintActive: true,
		Wear: 0.0, Seed: 42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(greenMaps.albedo.Pix); i += 4 {
		sumR += float64(greenMaps.albedo.Pix[i])
		sumG += float64(greenMaps.albedo.Pix[i+1])
		sumB += float64(greenMaps.albedo.Pix[i+2])
	}
	if sumG <= sumR*1.4 || sumG <= sumB*1.3 {
		t.Fatalf("expected green hex tint to dominate G channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	// Higher wear increases mean roughness.
	cleanMaps := tcbwvSynthesize(tcbwvOptions{
		Width: 48, Height: 48, Repeat: 4, Style: tcbwvStyleTwill, TintName: "none", Wear: 0.0, Seed: 42,
	})
	wornMaps := tcbwvSynthesize(tcbwvOptions{
		Width: 48, Height: 48, Repeat: 4, Style: tcbwvStyleTwill, TintName: "none", Wear: 0.85, Seed: 42,
	})
	if wornMaps.meanRoughness <= cleanMaps.meanRoughness+0.05 {
		t.Fatalf("expected wear=0.85 roughness (%.4f) > wear=0 roughness (%.4f)",
			wornMaps.meanRoughness, cleanMaps.meanRoughness)
	}
}

func TestTexCarbonFiberWeaveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPrefix := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "extra-arg", "-o", outPrefix},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-style", tcbwvPresetFor("unknown")},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-size", "8"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-size", "8192"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-cells", "0"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-cells", "128"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-tint", "magenta-invalid"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-wear", "-0.1"},
		{"gen", "tex", "carbonfiber", "-style", "scuffed-twill", "-o", outPrefix, "-wear", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcbwvRunOK(t *testing.T, args []string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("args %v failed with exit %d, stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
}

func tcbwvReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tcbwvHasPixelVariance(img *image.NRGBA) bool {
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

func tcbwvSamplesClose(a, b tcbwvSample, eps float64) bool {
	return math.Abs(a.albedo.r-b.albedo.r) <= eps &&
		math.Abs(a.albedo.g-b.albedo.g) <= eps &&
		math.Abs(a.albedo.b-b.albedo.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.ao-b.ao) <= eps &&
		math.Abs(a.slopeX-b.slopeX) <= eps &&
		math.Abs(a.slopeY-b.slopeY) <= eps
}

// tcbwvPresetFor returns the gen tex carbonfiber -style that draws kiln gen tex carbonweave's -style style, or style itself when there is none.
func tcbwvPresetFor(style string) string {
	for preset, s := range txcfWeavePresets {
		if string(s) == style {
			return preset
		}
	}
	return style
}

func TestTexCarbonFiberWeaveFlags(t *testing.T) {
	out := filepath.Join(t.TempDir(), "cf")
	for _, args := range [][]string{
		{"gen", "tex", "carbonfiber", "-o", out, "-style", "twill", "-wear", "0.5"},
		{"gen", "tex", "carbonfiber", "-o", out, "-style", "scuffed-forged", "-gloss", "0.5"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
