package texq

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

func TestTexQuiltAllStylesAndPBRMaps(t *testing.T) {
	dir := t.TempDir()
	roughByStyle := make(map[string]float64, len(tqultValidStyles))

	for _, style := range tqultValidStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "quilt_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "quilt",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.25",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tqultResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report metadata: %+v", doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.10 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO >= 0.99 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.06", style, doc.SeamlessEdgeDiff)
			}
			roughByStyle[style] = doc.MeanRoughness

			mapPaths := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, mp := range mapPaths {
				img := tqultDecodePNG(t, mp.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", mp.name, img.Bounds())
				}
				if !tqultHasVariance(img) {
					t.Fatalf("style %s: %s map is flat/trivial", style, mp.name)
				}
			}

			// Verify tangent-space normal map points predominantly outward (+Z, B > 128).
			normalImg := tqultDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normalImg.At(x, y).RGBA()
					sumB += float64(b >> 8)
				}
			}
			if meanB := sumB / (64 * 64); meanB < 160 {
				t.Fatalf("style %s: expected outward tangent-space normal (+Z), mean B=%.1f", style, meanB)
			}
		})
	}

	if roughByStyle["diamond"] <= roughByStyle["chesterfield"]+0.08 {
		t.Fatalf("expected matte diamond fabric roughness (%.4f) > semi-gloss chesterfield leather (%.4f)",
			roughByStyle["diamond"], roughByStyle["chesterfield"])
	}
}

func TestTexQuiltSeamlessTilingContinuity(t *testing.T) {
	for _, style := range tqultValidStyles {
		t.Run(style, func(t *testing.T) {
			spec, ok := tqultLookupStyle(style)
			if !ok {
				t.Fatalf("missing style %s", style)
			}
			maps := tqultSynthesize(tqultOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 4,
				Tint:   spec.defaultTintHex,
				Wear:   0.3,
				Seed:   77,
			}, spec)

			if maps.seamDiff > 0.05 {
				t.Fatalf("style %s: albedo edge diff %.4f > 0.05", style, maps.seamDiff)
			}

			// Verify height and AO wrap smoothly across both U and V borders.
			for name, g := range map[string]*image.Gray{
				"height":    maps.height,
				"ao":        maps.ao,
				"roughness": maps.roughness,
			} {
				diff := tqultGrayEdgeDiff(g)
				if diff > 0.06 {
					t.Fatalf("style %s: %s gray edge diff %.4f > 0.06", style, name, diff)
				}
			}
		})
	}
}

func TestTexQuiltDeterminismAndParameters(t *testing.T) {
	spec, _ := tqultLookupStyle("chesterfield")
	opts := tqultOptions{
		Style:  "chesterfield",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   spec.defaultTintHex,
		Wear:   0.25,
		Seed:   4242,
	}

	m1 := tqultSynthesize(opts, spec)
	m2 := tqultSynthesize(opts, spec)
	if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) ||
		!bytes.Equal(m1.normal.Pix, m2.normal.Pix) ||
		!bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) ||
		!bytes.Equal(m1.ao.Pix, m2.ao.Pix) ||
		!bytes.Equal(m1.height.Pix, m2.height.Pix) {
		t.Fatal("expected byte-for-byte deterministic output for identical seed and options")
	}

	diffSeed := opts
	diffSeed.Seed = 4243
	m3 := tqultSynthesize(diffSeed, spec)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different albedo")
	}

	// Test custom tint via CLI (named tint and hex tint) and directory output + text mode.
	dir := t.TempDir()
	outDir := filepath.Join(dir, "ivory_set")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "quilt",
		"-o", outDir,
		"-style", "diamond",
		"-size", "48",
		"-repeat", "3",
		"-tint", "ivory",
		"-wear", "0.1",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex quilt text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=diamond") || !strings.Contains(stdout.String(), "tint=ivory") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	ivoryAlbedo := tqultDecodePNG(t, filepath.Join(outDir, "albedo.png"))
	if luma := tqultMeanLuma(ivoryAlbedo); luma < 0.45 {
		t.Fatalf("expected bright ivory tint luminance > 0.45, got %.4f", luma)
	}

	// Hex tint test.
	hexPrefix := filepath.Join(dir, "hex_channel")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "quilt",
		"-o", hexPrefix,
		"-style", "channel",
		"-size", "48",
		"-tint", "#c03020",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex quilt hex tint exit=%d stderr=%s", code, stderr.String())
	}
	var hexDoc tqultResult
	if err := json.Unmarshal(stdout.Bytes(), &hexDoc); err != nil {
		t.Fatalf("unmarshal hex JSON: %v", err)
	}
	if hexDoc.Tint != "#c03020" {
		t.Fatalf("expected tint #c03020, got %q", hexDoc.Tint)
	}
	hexAlbedo := tqultDecodePNG(t, hexDoc.Albedo)
	var sumR, sumB float64
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			r, _, b, _ := hexAlbedo.At(x, y).RGBA()
			sumR += float64(r >> 8)
			sumB += float64(b >> 8)
		}
	}
	if sumR <= sumB*2.0 {
		t.Fatalf("expected red hex tint to dominate R over B: sumR=%.0f sumB=%.0f", sumR, sumB)
	}
}

func TestTexQuiltCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPrefix := filepath.Join(dir, "bad")

	cases := [][]string{
		{"gen", "tex", "quilt"},
		{"gen", "tex", "quilt", "extra-positional", "-o", outPrefix},
		{"gen", "tex", "quilt", "-o", outPrefix, "-style", "unknown"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-size", "8"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-size", "8192"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-repeat", "0"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-repeat", "64"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-wear", "-0.1"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-wear", "1.5"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-tint", "not-a-color"},
		{"gen", "tex", "quilt", "-o", outPrefix, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tqultDecodePNG(t *testing.T, path string) image.Image {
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
	return img
}

func tqultHasVariance(img image.Image) bool {
	b := img.Bounds()
	firstR, firstG, firstB, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != firstR || g != firstG || bl != firstB {
				return true
			}
		}
	}
	return false
}

func tqultGrayEdgeDiff(img *image.Gray) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(0, y).Y) - float64(img.GrayAt(w-1, y).Y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, 0).Y) - float64(img.GrayAt(x, h-1).Y))
		count++
	}
	return sum / (float64(count) * 255.0)
}

func tqultMeanLuma(img image.Image) float64 {
	b := img.Bounds()
	var sum float64
	n := float64(b.Dx() * b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sum += (0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(bl>>8)) / 255.0
		}
	}
	return sum / n
}
