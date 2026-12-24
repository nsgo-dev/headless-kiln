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

func tlthqReadPNG(t *testing.T, path string) *image.NRGBA {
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

func tlthqAssertSampleClose(t *testing.T, label string, a, b tlthqSample) {
	t.Helper()
	const eps = 1e-9
	if math.Abs(a.albedo.r-b.albedo.r) > eps ||
		math.Abs(a.albedo.g-b.albedo.g) > eps ||
		math.Abs(a.albedo.b-b.albedo.b) > eps ||
		math.Abs(a.height-b.height) > eps ||
		math.Abs(a.roughness-b.roughness) > eps ||
		math.Abs(a.creviceAO-b.creviceAO) > eps {
		t.Fatalf("%s periodicity mismatch: a=%+v b=%+v", label, a, b)
	}
}

func TestTexLeatherQuiltAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanRough := make(map[string]float64, len(tlthqStyles))
	meanLuma := make(map[string]float64, len(tlthqStyles))

	for _, style := range tlthqStyleNames {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "quilt", "-style", "burnished-chesterfield",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.3",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tlthqResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tlthqStyleValues[style] ||
				doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("unexpected JSON doc: %+v", doc)
			}

			wantPaths := map[string]string{
				"albedo":    filepath.Join(outDir, "albedo.png"),
				"normal":    filepath.Join(outDir, "normal.png"),
				"roughness": filepath.Join(outDir, "roughness.png"),
				"ao":        filepath.Join(outDir, "ao.png"),
				"height":    filepath.Join(outDir, "height.png"),
			}
			if doc.Albedo != wantPaths["albedo"] || doc.Normal != wantPaths["normal"] ||
				doc.Roughness != wantPaths["roughness"] || doc.AO != wantPaths["ao"] ||
				doc.Height != wantPaths["height"] {
				t.Fatalf("unexpected output paths: %+v", doc)
			}

			for name, p := range wantPaths {
				img := tlthqReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s (%s) bounds = %v, want 64x64", name, p, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tlthqReadPNG(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normal map points outward (+Z >= 0) and has relief.
			nImg := tlthqReadPNG(t, doc.Normal)
			nonFlat := 0
			for i := 0; i < len(nImg.Pix); i += 4 {
				if nImg.Pix[i+2] < 128 {
					t.Fatalf("%s normal Z < 0 (blue=%d)", style, nImg.Pix[i+2])
				}
				if nImg.Pix[i] != 128 || nImg.Pix[i+1] != 128 {
					nonFlat++
				}
			}
			if nonFlat == 0 {
				t.Fatalf("%s normal map is completely flat", style)
			}

			if doc.MeanHeight <= 0.15 || doc.MeanHeight >= 0.90 {
				t.Fatalf("%s mean height %.4f out of range", style, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO >= 0.99 {
				t.Fatalf("%s mean AO %.4f out of range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("%s seamlessEdgeDiff %.4f > 0.08", style, doc.SeamlessEdgeDiff)
			}

			meanRough[tlthqStyleValues[style]] = doc.MeanRoughness
			meanLuma[tlthqStyleValues[style]] = doc.MeanLuminance
		})
	}

	if meanRough["gambeson"] <= meanRough["chesterfield"]+0.15 {
		t.Fatalf("expected matte gambeson roughness (%.4f) > burnished chesterfield (%.4f)",
			meanRough["gambeson"], meanRough["chesterfield"])
	}
	if meanLuma["cockpit"] >= meanLuma["gambeson"]-0.05 {
		t.Fatalf("expected dark charcoal cockpit luminance (%.4f) < tanned-hide gambeson (%.4f)",
			meanLuma["cockpit"], meanLuma["gambeson"])
	}
}

func TestTexLeatherQuiltSeamlessAndDeterminism(t *testing.T) {
	for _, style := range tlthqStyles {
		for _, rep := range []int{1, 3, 4} {
			opts := tlthqOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: rep,
				Wear:   0.35,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tlthqEvalSample(uv[0], uv[1], opts)
				b := tlthqEvalSample(uv[0]+1.0, uv[1], opts)
				c := tlthqEvalSample(uv[0], uv[1]+1.0, opts)
				tlthqAssertSampleClose(t, string(style)+"/u+1", a, b)
				tlthqAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}

		m1 := tlthqSynthesize(tlthqOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.25, Seed: 42})
		m2 := tlthqSynthesize(tlthqOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.25, Seed: 42})
		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
			!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
			!bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) ||
			!bytes.Equal(m1.AO.Pix, m2.AO.Pix) ||
			!bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("%s synthesis is not deterministic", style)
		}

		mDiff := tlthqSynthesize(tlthqOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.25, Seed: 43})
		if bytes.Equal(m1.Albedo.Pix, mDiff.Albedo.Pix) {
			t.Fatalf("%s different seed produced identical albedo", style)
		}

		normalSeam := tlthqSeamlessEdgeDiff(m1.Normal)
		if normalSeam > 0.14 {
			t.Fatalf("%s normal seamlessEdgeDiff %.4f > 0.14", style, normalSeam)
		}
	}
}

func TestTexLeatherQuiltWearAndTintVariations(t *testing.T) {
	dir := t.TempDir()

	// Wear variation check.
	clean := tlthqSynthesize(tlthqOptions{Style: tlthqStyleChesterfield, Width: 48, Height: 48, Repeat: 2, Wear: 0.0, Seed: 42})
	worn := tlthqSynthesize(tlthqOptions{Style: tlthqStyleChesterfield, Width: 48, Height: 48, Repeat: 2, Wear: 1.0, Seed: 42})
	if bytes.Equal(clean.Albedo.Pix, worn.Albedo.Pix) {
		t.Fatal("expected wear=1.0 to alter albedo compared to wear=0.0")
	}
	if worn.MeanLuminance <= clean.MeanLuminance {
		t.Fatalf("expected worn chesterfield rub-off luminance (%.4f) > clean (%.4f)", worn.MeanLuminance, clean.MeanLuminance)
	}

	// Tint override via CLI with 6-digit hex.
	outTint := filepath.Join(dir, "tinted")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "quilt", "-style", "burnished-chesterfield",
		"-o", outTint,
		"-style", "burnished-chesterfield",
		"-size", "48",
		"-repeat", "2",
		"-tint", "#1e4d8c",
		"-wear", "0.1",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("tinted run failed: exit=%d stderr=%s", code, stderr.String())
	}
	var doc tlthqResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Tint != "#1E4D8C" {
		t.Fatalf("expected normalized tint #1E4D8C, got %q", doc.Tint)
	}

	img := tlthqReadPNG(t, doc.Albedo)
	var sumR, sumG, sumB float64
	for i := 0; i < len(img.Pix); i += 4 {
		sumR += float64(img.Pix[i])
		sumG += float64(img.Pix[i+1])
		sumB += float64(img.Pix[i+2])
	}
	if sumB <= sumR*1.5 || sumB <= sumG*1.15 {
		t.Fatalf("expected blue tint to dominate B channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}

	// Short 3-digit hex & non-JSON text stdout.
	outShort := filepath.Join(dir, "short")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "quilt", "-style", "burnished-chesterfield",
		"-o", outShort,
		"-style", "cockpit",
		"-size", "32",
		"-tint", "2a4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("short hex run failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outShort) || !strings.Contains(stdout.String(), "style=cockpit") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexLeatherQuiltUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield"}},
		{"positional arg", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "extra"}},
		{"bad style", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-style", "velvet"}},
		{"size too small", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-size", "8"}},
		{"size too large", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-repeat", "32"}},
		{"wear negative", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-wear", "-0.1"}},
		{"wear above 1", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-wear", "1.5"}},
		{"invalid tint", []string{"gen", "tex", "quilt", "-style", "burnished-chesterfield", "-o", dir, "-tint", "not-a-hex"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: got exit %d, want %d (stderr=%q stdout=%q)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
			}
		})
	}
}
