package texsi

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSilverPlateAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(tslvpStyles))
	roughByStyle := make(map[string]float64, len(tslvpStyles))
	aoByStyle := make(map[string]float64, len(tslvpStyles))

	for _, style := range tslvpStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "silver_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "silverplate",
				"-o", outDir,
				"-style", style,
				"-size", "96",
				"-repeat", "3",
				"-wear", "0.25",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style=%s exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tslvpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 96 || doc.Repeat != 3 || doc.Wear != 0.25 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness
			aoByStyle[style] = doc.MeanAO

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, p := range expectedFiles {
				if filepath.Base(p) != name {
					t.Fatalf("expected %s, got %s", name, p)
				}
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
					t.Fatalf("%s bounds = %v, want 96x96", p, img.Bounds())
				}
			}

			// Grayscale maps must have R == G == B.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				got := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(got.Pix); i += 4 {
					if got.Pix[i] != got.Pix[i+1] || got.Pix[i+1] != got.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, got.Pix[i], got.Pix[i+1], got.Pix[i+2])
					}
				}
			}

			// Tangent-space normal map must have outward Z (B > 128).
			gotNormal := clikittest.ReadNRGBA(t, doc.Normal)
			for i := 0; i < len(gotNormal.Pix); i += 4 {
				if gotNormal.Pix[i+2] <= 128 {
					t.Fatalf("style=%s expected tangent-space normal B > 128, got %d at offset %d", style, gotNormal.Pix[i+2], i)
				}
			}
		})
	}

	// Verify physically authentic style relationships.
	if lumaByStyle[tslvpStyleSterling] < 0.80 {
		t.Fatalf("expected bright sterling silver luminance >= 0.80, got %.4f", lumaByStyle[tslvpStyleSterling])
	}
	if roughByStyle[tslvpStyleSterling] > 0.22 {
		t.Fatalf("expected mirror-polished sterling roughness <= 0.22, got %.4f", roughByStyle[tslvpStyleSterling])
	}
	if roughByStyle[tslvpStyleTarnished] <= roughByStyle[tslvpStyleSterling]+0.15 {
		t.Fatalf("expected tarnished roughness (%.4f) clearly above sterling (%.4f)", roughByStyle[tslvpStyleTarnished], roughByStyle[tslvpStyleSterling])
	}
	if lumaByStyle[tslvpStyleTarnished] >= lumaByStyle[tslvpStyleSterling]-0.20 {
		t.Fatalf("expected tarnished luminance (%.4f) darker than sterling (%.4f)", lumaByStyle[tslvpStyleTarnished], lumaByStyle[tslvpStyleSterling])
	}
	if aoByStyle[tslvpStyleEngraved] >= aoByStyle[tslvpStyleSterling]-0.05 {
		t.Fatalf("expected engraved scrollwork AO (%.4f) lower than flat sterling (%.4f)", aoByStyle[tslvpStyleEngraved], aoByStyle[tslvpStyleSterling])
	}

	// Text output mode check.
	textDir := filepath.Join(dir, "text_engraved")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "silverplate",
		"-o", textDir,
		"-style", "engraved",
		"-size", "64",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "style=engraved") ||
		!strings.Contains(stdout.String(), "64x64") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexSilverPlateSeamlessAndDeterministic(t *testing.T) {
	dir := t.TempDir()

	// Exact mathematical periodicity across tile boundaries (u=0 vs u=1, v=0 vs v=1).
	for _, style := range tslvpStyles {
		opts := tslvpOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.35,
			Seed:   17,
		}
		scratches := tslvpBuildScratches(opts)
		for i := 0; i < 16; i++ {
			coord := float64(i) / 16.0
			sL := tslvpEvalPixel(0.0, coord, opts, scratches)
			sR := tslvpEvalPixel(1.0, coord, opts, scratches)
			sT := tslvpEvalPixel(coord, 0.0, opts, scratches)
			sB := tslvpEvalPixel(coord, 1.0, opts, scratches)
			if !tslvpSampleNear(sL, sR, 1e-12) {
				t.Fatalf("style=%s horizontal boundary discontinuity at v=%.3f: %+v vs %+v", style, coord, sL, sR)
			}
			if !tslvpSampleNear(sT, sB, 1e-12) {
				t.Fatalf("style=%s vertical boundary discontinuity at u=%.3f: %+v vs %+v", style, coord, sT, sB)
			}
		}

		// Seamless edge continuity check on synthesized albedo and normal maps.
		maps := tslvpSynthesize(opts)
		if maps.seamlessEdgeDiff > 0.08 {
			t.Fatalf("style=%s albedo seamlessEdgeDiff=%.4f > 0.08", style, maps.seamlessEdgeDiff)
		}
		normalSeam := tslvpSeamlessEdgeDiff(maps.normal)
		if normalSeam > 0.14 {
			t.Fatalf("style=%s normal seamlessEdgeDiff=%.4f > 0.14", style, normalSeam)
		}
	}

	// Determinism check: identical inputs produce byte-identical PNG files.
	dirA := filepath.Join(dir, "det_a")
	dirB := filepath.Join(dir, "det_b")
	dirC := filepath.Join(dir, "det_c")
	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "88"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "silverplate",
			"-o", tc.out,
			"-style", "tarnished",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: exit=%d stderr=%s", tc.out, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		rawA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		rawB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("%s is not deterministic for identical seed", name)
		}
	}

	rawAlbedoA, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	rawAlbedoC, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(rawAlbedoA, rawAlbedoC) {
		t.Fatal("expected different seed to produce different tarnished silver albedo")
	}
}

func TestTexSilverPlateWearAndTintVariations(t *testing.T) {
	// Wear variation: higher wear increases roughness on sterling and tarnished.
	lowWear := tslvpSynthesize(tslvpOptions{
		Style:  tslvpStyleTarnished,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   42,
	})
	highWear := tslvpSynthesize(tslvpOptions{
		Style:  tslvpStyleTarnished,
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   42,
	})
	if highWear.meanRoughness <= lowWear.meanRoughness+0.08 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.08", highWear.meanRoughness, lowWear.meanRoughness)
	}
	if highWear.meanLuminance >= lowWear.meanLuminance-0.03 {
		t.Fatalf("expected high wear tarnished luminance (%.4f) < low wear luminance (%.4f) - 0.03", highWear.meanLuminance, lowWear.meanLuminance)
	}

	// Tint variation via CLI (both #RRGGBB and #RGB shorthand).
	dir := t.TempDir()
	warmDir := filepath.Join(dir, "tint_warm")
	coolDir := filepath.Join(dir, "tint_cool")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "silverplate",
		"-o", warmDir,
		"-style", "sterling",
		"-size", "64",
		"-tint", "#FFD060",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("warm tint exit=%d stderr=%s", code, stderr.String())
	}
	var warmDoc tslvpResult
	if err := json.Unmarshal(stdout.Bytes(), &warmDoc); err != nil {
		t.Fatalf("unmarshal warm tint: %v", err)
	}
	if warmDoc.Tint != "#FFD060" {
		t.Fatalf("expected normalized tint #FFD060, got %q", warmDoc.Tint)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "silverplate",
		"-o", coolDir,
		"-style", "engraved",
		"-size", "64",
		"-tint", "#48F",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("cool tint exit=%d stderr=%s", code, stderr.String())
	}
	var coolDoc tslvpResult
	if err := json.Unmarshal(stdout.Bytes(), &coolDoc); err != nil {
		t.Fatalf("unmarshal cool tint: %v", err)
	}
	if coolDoc.Tint != "#4488FF" {
		t.Fatalf("expected normalized tint #4488FF, got %q", coolDoc.Tint)
	}

	warmMean := tslvpMeanRGB(t, warmDoc.Albedo)
	if warmMean[0] <= warmMean[2]+0.15 {
		t.Fatalf("expected warm gold-tinted silver R > B + 0.15, got RGB=%v", warmMean)
	}
	coolMean := tslvpMeanRGB(t, coolDoc.Albedo)
	if coolMean[2] <= coolMean[0]+0.10 {
		t.Fatalf("expected cool blue-tinted silver B > R + 0.10, got RGB=%v", coolMean)
	}
}

func TestTexSilverPlateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "silverplate"},
		{"gen", "tex", "silverplate", "extra-arg", "-o", outDir},
		{"gen", "tex", "silverplate", "-style", "unknown", "-o", outDir},
		{"gen", "tex", "silverplate", "-size", "8", "-o", outDir},
		{"gen", "tex", "silverplate", "-size", "8192", "-o", outDir},
		{"gen", "tex", "silverplate", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "silverplate", "-repeat", "32", "-o", outDir},
		{"gen", "tex", "silverplate", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "silverplate", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "silverplate", "-tint", "#ZZZZZZ", "-o", outDir},
		{"gen", "tex", "silverplate", "-tint", "#1234", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing -o with -json returns ExitUsage and valid JSON error envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "silverplate", "-style", "sterling", "-json"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing -o exit %d, want ExitUsage (%d); stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}

func tslvpMeanRGB(t *testing.T, path string) [3]float64 {
	t.Helper()
	img := clikittest.ReadNRGBA(t, path)
	var r, g, b float64
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i+0]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return [3]float64{r / n, g / n, b / n}
}

func tslvpSampleNear(a, b tslvpSample, eps float64) bool {
	return math.Abs(a.albedo.r-b.albedo.r) <= eps &&
		math.Abs(a.albedo.g-b.albedo.g) <= eps &&
		math.Abs(a.albedo.b-b.albedo.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.crevice-b.crevice) <= eps
}
