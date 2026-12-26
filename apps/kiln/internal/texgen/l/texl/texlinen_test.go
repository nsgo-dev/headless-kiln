package texl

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

func tlnenDecodePNG(t *testing.T, path string) *image.NRGBA {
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
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}

func tlnenHasVariance(img *image.NRGBA) bool {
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

func TestTexLinenCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tlnenStyles))

	for _, style := range tlnenStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "linen_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "linen",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "6",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tlnenResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 6 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.2 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO >= 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanRoughByStyle[style] = doc.MeanRoughness

			allPaths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range allPaths {
				img := tlnenDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tlnenHasVariance(img) {
					t.Fatalf("%s appears completely flat/trivial", p)
				}
			}

			// Verify grayscale maps have R==G==B.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tlnenDecodePNG(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			// Verify tangent-space normals always point outward (B >= 128).
			normalImg := tlnenDecodePNG(t, doc.Normal)
			for i := 0; i < len(normalImg.Pix); i += 4 {
				if normalImg.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, normalImg.Pix[i+2], i/4)
				}
			}
		})
	}

	if meanRoughByStyle["damask"] >= meanRoughByStyle["natural"]-0.05 {
		t.Fatalf("expected damask satin weave roughness (%.4f) to be smoother than natural matte linen (%.4f)",
			meanRoughByStyle["damask"], meanRoughByStyle["natural"])
	}
}

func tlnenInteriorStepDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 3 || h < 3 {
		return 0
	}
	var sum float64
	var count int
	midX := w / 2
	for y := 0; y < h; y++ {
		iA := img.PixOffset(b.Min.X+midX, b.Min.Y+y)
		iB := img.PixOffset(b.Min.X+midX-1, b.Min.Y+y)
		for c := 0; c < 3; c++ {
			sum += float64(tlnenAbsInt(int(img.Pix[iA+c])-int(img.Pix[iB+c]))) / 255.0
			count++
		}
	}
	midY := h / 2
	for x := 0; x < w; x++ {
		iA := img.PixOffset(b.Min.X+x, b.Min.Y+midY)
		iB := img.PixOffset(b.Min.X+x, b.Min.Y+midY-1)
		for c := 0; c < 3; c++ {
			sum += float64(tlnenAbsInt(int(img.Pix[iA+c])-int(img.Pix[iB+c]))) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tlnenAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestTexLinenSeamlessTileability(t *testing.T) {
	for _, style := range tlnenStyles {
		t.Run(style, func(t *testing.T) {
			m := tlnenSynthesize(tlnenOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 8,
				Wear:   tlnenStyleDefaultWear(style),
				Seed:   42,
			})
			if m.seamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.seamlessEdgeDiff)
			}
			albedoInterior := tlnenInteriorStepDiff(m.albedo)
			if m.seamlessEdgeDiff > albedoInterior*1.35+0.01 {
				t.Fatalf("style %s: albedo seam diff (%.4f) significantly exceeds interior 1px step (%.4f)",
					style, m.seamlessEdgeDiff, albedoInterior)
			}
			heightSeam := tlnenSeamlessEdgeDiff(m.height)
			heightInterior := tlnenInteriorStepDiff(m.height)
			if heightSeam > 0.11 || heightSeam > heightInterior*1.35+0.01 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f (interior=%.4f)", style, heightSeam, heightInterior)
			}
			roughSeam := tlnenSeamlessEdgeDiff(m.roughness)
			if roughSeam > 0.08 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.08", style, roughSeam)
			}
			normalSeam := tlnenSeamlessEdgeDiff(m.normal)
			if normalSeam > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, normalSeam)
			}
		})
	}
}

func TestTexLinenDeterminismAndSeedVariation(t *testing.T) {
	opts := tlnenOptions{
		Style:  "natural",
		Width:  64,
		Height: 64,
		Repeat: 8,
		Wear:   0.25,
		Seed:   777,
	}
	m1 := tlnenSynthesize(opts)
	m2 := tlnenSynthesize(opts)

	if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.normal.Pix, m2.normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.ao.Pix, m2.ao.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.height.Pix, m2.height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := tlnenSynthesize(optsDiff)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different linen albedo")
	}
}

func TestTexLinenTintAndWear(t *testing.T) {
	indigo, normHex, err := tlnenParseHexColor("#244888")
	if err != nil || normHex != "#244888" {
		t.Fatalf("parse indigo tint: err=%v hex=%q", err, normHex)
	}
	tinted := tlnenSynthesize(tlnenOptions{
		Style:   "natural",
		Width:   48,
		Height:  48,
		Repeat:  6,
		HasTint: true,
		TintHex: normHex,
		TintRGB: indigo,
		Wear:    0.15,
		Seed:    42,
	})
	var sumR, sumG, sumB float64
	for i := 0; i < len(tinted.albedo.Pix); i += 4 {
		sumR += float64(tinted.albedo.Pix[i])
		sumG += float64(tinted.albedo.Pix[i+1])
		sumB += float64(tinted.albedo.Pix[i+2])
	}
	if sumB <= sumR*1.4 || sumB <= sumG*1.2 {
		t.Fatalf("indigo tint did not dominate blue channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	lowWear := tlnenSynthesize(tlnenOptions{Style: "damask", Width: 48, Height: 48, Repeat: 6, Wear: 0.0, Seed: 42})
	highWear := tlnenSynthesize(tlnenOptions{Style: "damask", Width: 48, Height: 48, Repeat: 6, Wear: 0.9, Seed: 42})
	if highWear.meanRoughness <= lowWear.meanRoughness+0.05 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f)", highWear.meanRoughness, lowWear.meanRoughness)
	}
}

func TestTexLinenOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "linen",
		"-o", outDir,
		"-style", "sailcloth",
		"-size", "32",
		"-repeat", "4",
		"-tint", "#335577",
		"-wear", "0.4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=sailcloth") || !strings.Contains(stdout.String(), "repeat=4") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "banner_albedo.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "linen",
		"-o", pngPath,
		"-style", "damask",
		"-size", "32",
		"-repeat", "4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	for _, suffix := range []string{"_albedo.png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "banner"+suffix)); err != nil {
			t.Fatalf("expected banner%s: %v", suffix, err)
		}
	}
}

func TestTexLinenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPrefix := filepath.Join(dir, "err_linen")

	cases := [][]string{
		{"gen", "tex", "linen"},
		{"gen", "tex", "linen", "extra-arg", "-o", outPrefix},
		{"gen", "tex", "linen", "-o", outPrefix, "-style", "unknown"},
		{"gen", "tex", "linen", "-o", outPrefix, "-size", "8"},
		{"gen", "tex", "linen", "-o", outPrefix, "-size", "4096"},
		{"gen", "tex", "linen", "-o", outPrefix, "-repeat", "1"},
		{"gen", "tex", "linen", "-o", outPrefix, "-repeat", "128"},
		{"gen", "tex", "linen", "-o", outPrefix, "-wear", "-0.1"},
		{"gen", "tex", "linen", "-o", outPrefix, "-wear", "1.5"},
		{"gen", "tex", "linen", "-o", outPrefix, "-tint", "not-a-color"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
