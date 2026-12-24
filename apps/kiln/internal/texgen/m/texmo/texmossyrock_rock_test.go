package texmo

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

func TestTexMossyRockRockAllStylesAndMaps(t *testing.T) {
	roughByStyle := make(map[string]float64, len(tmsrkxValidStyles))
	lumaByStyle := make(map[string]float64, len(tmsrkxValidStyles))

	for _, style := range tmsrkxValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "mossyrock",
				"-o", outDir,
				"-style", tmsrkRockStyleOf[style],
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.55",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tmsrkxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.55 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != outDir {
				t.Fatalf("output=%q, want %q", doc.Output, outDir)
			}

			expectedPaths := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, got := range expectedPaths {
				want := filepath.Join(outDir, name)
				if got != want {
					t.Fatalf("%s path = %q, want %q", name, got, want)
				}
				img := tmsrkxTestDecodePNG(t, got)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", got, img.Bounds())
				}
			}

			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanHeight >= 0.98 {
				t.Fatalf("style=%s meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}
			if doc.OrganicCoverage <= 0.02 {
				t.Fatalf("style=%s organicCoverage=%.4f expected visible organic growth", style, doc.OrganicCoverage)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}

			// Tangent-space normal map must face +Z (B >= 128).
			normImg := tmsrkxTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("style=%s normal(%d,%d) B=%d, want >= 128", style, x, y, b8)
					}
					sumB += float64(b8)
				}
			}
			if meanB := sumB / (64 * 64); meanB < 180 {
				t.Fatalf("style=%s normal mean B=%.2f, want >= 180", style, meanB)
			}

			roughByStyle[style] = doc.MeanRoughness
			lumaByStyle[style] = doc.MeanLuminance
		})
	}

	// Wet stream boulders must be significantly smoother (lower roughness) than forest moss and dry lichen cliff.
	if roughByStyle["stream"] >= roughByStyle["forest"]-0.25 {
		t.Fatalf("expected stream roughness (%.4f) < forest (%.4f) - 0.25", roughByStyle["stream"], roughByStyle["forest"])
	}
	if roughByStyle["stream"] >= roughByStyle["lichen"]-0.25 {
		t.Fatalf("expected stream roughness (%.4f) < lichen (%.4f) - 0.25", roughByStyle["stream"], roughByStyle["lichen"])
	}
	// Wet dark river boulders must be darker than pale lichen-crusted highland cliff stone.
	if lumaByStyle["stream"] >= lumaByStyle["lichen"]-0.10 {
		t.Fatalf("expected stream luminance (%.4f) < lichen (%.4f) - 0.10", lumaByStyle["stream"], lumaByStyle["lichen"])
	}
}

func TestTexMossyRockRockTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "text_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "mossyrock",
		"-o", outDir,
		"-style", "lichen",
		"-size", "48",
		"-repeat", "4",
		"-wear", "0.60",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, outDir) || !strings.Contains(text, "style=lichen") || !strings.Contains(text, "repeat=4") || !strings.Contains(text, "wear=0.60") {
		t.Fatalf("unexpected text output: %q", text)
	}
}

func TestTexMossyRockRockDeterministicAndSeamless(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "mossyrock",
			"-o", outDir,
			"-style", "mossy-granite",
			"-size", "48",
			"-repeat", "3",
			"-wear", "0.5",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
		out := make(map[string][]byte, len(files))
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(outDir, f))
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			out[f] = b
		}
		return out
	}

	a := runOnce(filepath.Join(t.TempDir(), "runA"), "42")
	b := runOnce(filepath.Join(t.TempDir(), "runB"), "42")
	c := runOnce(filepath.Join(t.TempDir(), "runC"), "999")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatalf("expected different seeds to produce distinct albedo.png")
	}
	if bytes.Equal(a["height.png"], c["height.png"]) {
		t.Fatalf("expected different seeds to produce distinct height.png")
	}

	// Verify exact mathematical periodicity at u=0 vs u=1 and v=0 vs v=1 for every style.
	for _, style := range tmsrkxValidStyles {
		spec, err := tmsrkxResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tmsrkxOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.55,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			sx0 := tmsrkxEvaluatePixel(0.0, coord, opts, spec)
			sx1 := tmsrkxEvaluatePixel(1.0, coord, opts, spec)
			if math.Abs(sx0.height-sx1.height) > 1e-9 || math.Abs(sx0.rough-sx1.rough) > 1e-9 ||
				math.Abs(sx0.albedo.r-sx1.albedo.r) > 1e-9 || math.Abs(sx0.albedo.g-sx1.albedo.g) > 1e-9 || math.Abs(sx0.albedo.b-sx1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, sx0.height, sx1.height, sx0.rough, sx1.rough)
			}

			sy0 := tmsrkxEvaluatePixel(coord, 0.0, opts, spec)
			sy1 := tmsrkxEvaluatePixel(coord, 1.0, opts, spec)
			if math.Abs(sy0.height-sy1.height) > 1e-9 || math.Abs(sy0.rough-sy1.rough) > 1e-9 ||
				math.Abs(sy0.albedo.r-sy1.albedo.r) > 1e-9 || math.Abs(sy0.albedo.g-sy1.albedo.g) > 1e-9 || math.Abs(sy0.albedo.b-sy1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, sy0.height, sy1.height, sy0.rough, sy1.rough)
			}
		}
	}
}

func TestTexMossyRockRockWearAndTintVariations(t *testing.T) {
	// Higher wear must increase organic (moss/lichen) coverage across all styles.
	for _, style := range tmsrkxValidStyles {
		spec, err := tmsrkxResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		low := tmsrkxSynthesize(tmsrkxOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.15, Seed: 77}, spec)
		high := tmsrkxSynthesize(tmsrkxOptions{Style: style, Width: 64, Height: 64, Repeat: 3, Wear: 0.85, Seed: 77}, spec)
		if high.organicCoverage <= low.organicCoverage+0.15 {
			t.Fatalf("style=%s expected high wear organicCoverage (%.4f) > low wear (%.4f) + 0.15", style, high.organicCoverage, low.organicCoverage)
		}
	}

	// Passing -tint must shift rock albedo toward the requested color and echo normalized hex in JSON.
	baseDir := filepath.Join(t.TempDir(), "base")
	tintDir := filepath.Join(t.TempDir(), "tint")

	var stdoutBase, stderrBase bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", baseDir, "-style", "mossy-granite", "-size", "64", "-wear", "0.2", "-seed", "11", "-json",
	}, nil, &stdoutBase, &stderrBase); code != ExitOK {
		t.Fatalf("base run failed: %d stderr=%s", code, stderrBase.String())
	}

	var stdoutTint, stderrTint bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", tintDir, "-style", "mossy-granite", "-size", "64", "-wear", "0.2", "-tint", "#b84a32", "-seed", "11", "-json",
	}, nil, &stdoutTint, &stderrTint); code != ExitOK {
		t.Fatalf("tint run failed: %d stderr=%s", code, stderrTint.String())
	}

	var tintDoc tmsrkxResult
	if err := json.Unmarshal(stdoutTint.Bytes(), &tintDoc); err != nil {
		t.Fatalf("unmarshal tint json: %v", err)
	}
	if tintDoc.Tint != "#B84A32" {
		t.Fatalf("tint = %q, want #B84A32", tintDoc.Tint)
	}

	baseImg := tmsrkxTestDecodePNG(t, filepath.Join(baseDir, "albedo.png"))
	tintImg := tmsrkxTestDecodePNG(t, filepath.Join(tintDir, "albedo.png"))
	baseR, _, baseB := tmsrkxTestMeanRGB(baseImg)
	tintR, _, tintB := tmsrkxTestMeanRGB(tintImg)
	if (tintR - tintB) <= (baseR-baseB)+0.05 {
		t.Fatalf("expected warm red tint to increase R-B balance: base=(R=%.4f,B=%.4f) tint=(R=%.4f,B=%.4f)", baseR, baseB, tintR, tintB)
	}
}

func TestTexMossyRockRockCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-json"}},
		{"positional-arg", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-style", "marble", "-json"}},
		{"size-too-small", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-repeat", "32", "-json"}},
		{"wear-negative", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-wear", "1.5", "-json"}},
		{"bad-tint-short", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-tint", "#12345", "-json"}},
		{"bad-tint-chars", []string{"gen", "tex", "mossyrock", "-style", "mossy-granite", "-o", outDir, "-tint", "#ZZZZZZ", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("args %v: exit=%d, want ExitUsage (%d); stderr=%s stdout=%s", tc.args, code, ExitUsage, stderr.String(), stdout.String())
			}
		})
	}
}

func tmsrkxTestDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	return img
}

func tmsrkxTestMeanRGB(img image.Image) (float64, float64, float64) {
	b := img.Bounds()
	var sr, sg, sb float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sr += float64(r>>8) / 255.0
			sg += float64(g>>8) / 255.0
			sb += float64(bl>>8) / 255.0
		}
	}
	n := float64(b.Dx() * b.Dy())
	return sr / n, sg / n, sb / n
}

// tmsrkRockStyleOf maps kiln gen tex mossrock's former -style values to the gen tex mossyrock values that draw them.
var tmsrkRockStyleOf = map[string]string{"forest": "mossy-granite", "lichen": "lichen", "stream": "stream"}
