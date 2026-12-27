package texco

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

func TestTexWetConcreteAllStylesAndMaps(t *testing.T) {
	reports := make(map[string]twtcnReport, len(twtcnValidStyles))

	for _, style := range twtcnValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "concrete",
				"-o", outDir,
				"-mode", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.50",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc twtcnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Wear != 0.50 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc.twtcnReport)
			}
			if doc.Output != outDir {
				t.Fatalf("output=%q, want %q", doc.Output, outDir)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("mode=%s seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("mode=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness <= 0.02 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("mode=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.PuddleFraction <= 0.05 {
				t.Fatalf("mode=%s expected PuddleFraction > 0.05, got %.4f", style, doc.PuddleFraction)
			}
			if doc.WetFraction < doc.PuddleFraction {
				t.Fatalf("mode=%s expected WetFraction (%.4f) >= PuddleFraction (%.4f)", style, doc.WetFraction, doc.PuddleFraction)
			}

			reports[style] = doc.twtcnReport

			expectedFiles := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			for _, p := range expectedFiles {
				img := twtcnTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B >= 128).
			normImg := twtcnTestDecodePNG(t, doc.Normal)
			roughImg := twtcnTestDecodePNG(t, doc.Roughness)
			var sumB float64
			flatMirrorPixels := 0
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					nr, ng, nb, _ := normImg.At(x, y).RGBA()
					b8 := nb >> 8
					if b8 < 128 {
						t.Fatalf("mode=%s normal map pixel (%d,%d) has B=%d < 128", style, x, y, b8)
					}
					sumB += float64(b8)

					rr, _, _, _ := roughImg.At(x, y).RGBA()
					if (rr>>8) <= 15 &&
						math.Abs(float64(nr>>8)-128) <= 2 &&
						math.Abs(float64(ng>>8)-128) <= 2 &&
						b8 >= 253 {
						flatMirrorPixels++
					}
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 185 {
				t.Fatalf("mode=%s normal map mean B=%.2f, want >= 185 (+Z facing)", style, meanB)
			}
			if flatMirrorPixels == 0 {
				t.Fatalf("mode=%s expected flat-normal mirror-smooth puddle pixels, got 0", style)
			}
		})
	}

	// Sidewalk concrete should be brighter than storm-drenched brutalist rooftop concrete.
	if reports["wet-sidewalk"].MeanLuminance <= reports["wet-rooftop"].MeanLuminance {
		t.Fatalf("expected wet-sidewalk meanLuminance (%.4f) > wet-rooftop meanLuminance (%.4f)",
			reports["wet-sidewalk"].MeanLuminance, reports["wet-rooftop"].MeanLuminance)
	}
	// Power-troweled wet garage floor should be smoother (lower mean roughness) than broom-finished sidewalk.
	if reports["wet-garage"].MeanRoughness >= reports["wet-sidewalk"].MeanRoughness {
		t.Fatalf("expected wet-garage meanRoughness (%.4f) < wet-sidewalk meanRoughness (%.4f)",
			reports["wet-garage"].MeanRoughness, reports["wet-sidewalk"].MeanRoughness)
	}
}

func TestTexWetConcreteDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "concrete",
			"-o", outDir,
			"-mode", "wet-sidewalk",
			"-size", "48",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "mode=wet-sidewalk") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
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

	a := runOnce(filepath.Join(t.TempDir(), "a"), "42")
	b := runOnce(filepath.Join(t.TempDir(), "b"), "42")
	c := runOnce(filepath.Join(t.TempDir(), "c"), "777")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatalf("expected different seeds to produce distinct albedo maps")
	}
}

func TestTexWetConcreteExactPeriodicity(t *testing.T) {
	for _, style := range twtcnValidStyles {
		opts := twtcnOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.5,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			eX0 := twtcnEvaluatePixel(0.0, coord, opts, false, twtcnRGB{})
			eX1 := twtcnEvaluatePixel(1.0, coord, opts, false, twtcnRGB{})
			if math.Abs(eX0.height-eX1.height) > 1e-9 ||
				math.Abs(eX0.roughness-eX1.roughness) > 1e-9 ||
				math.Abs(eX0.col.r-eX1.col.r) > 1e-9 ||
				math.Abs(eX0.col.g-eX1.col.g) > 1e-9 ||
				math.Abs(eX0.col.b-eX1.col.b) > 1e-9 {
				t.Fatalf("mode=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, eX0.height, eX1.height, eX0.roughness, eX1.roughness)
			}

			eY0 := twtcnEvaluatePixel(coord, 0.0, opts, false, twtcnRGB{})
			eY1 := twtcnEvaluatePixel(coord, 1.0, opts, false, twtcnRGB{})
			if math.Abs(eY0.height-eY1.height) > 1e-9 ||
				math.Abs(eY0.roughness-eY1.roughness) > 1e-9 ||
				math.Abs(eY0.col.r-eY1.col.r) > 1e-9 ||
				math.Abs(eY0.col.g-eY1.col.g) > 1e-9 ||
				math.Abs(eY0.col.b-eY1.col.b) > 1e-9 {
				t.Fatalf("mode=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, eY0.height, eY1.height, eY0.roughness, eY1.roughness)
			}
		}
	}
}

func TestTexWetConcreteWearAndTintVariations(t *testing.T) {
	// Verify -wear increases puddle coverage across all styles.
	for _, style := range twtcnValidStyles {
		lowWear, err := twtcnSynthesize(twtcnOptions{Style: style, Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 17})
		if err != nil {
			t.Fatalf("%s lowWear: %v", style, err)
		}
		highWear, err := twtcnSynthesize(twtcnOptions{Style: style, Width: 64, Height: 64, Repeat: 4, Wear: 1.0, Seed: 17})
		if err != nil {
			t.Fatalf("%s highWear: %v", style, err)
		}
		if highWear.puddleFraction <= lowWear.puddleFraction {
			t.Fatalf("mode=%s expected high wear puddleFraction (%.4f) > low wear (%.4f)",
				style, highWear.puddleFraction, lowWear.puddleFraction)
		}
	}

	// Verify -tint shifts albedo toward the requested hue.
	baseSidewalk, err := twtcnSynthesize(twtcnOptions{Style: "wet-sidewalk", Width: 48, Height: 48, Repeat: 4, Wear: 0.35, Seed: 5})
	if err != nil {
		t.Fatalf("baseSidewalk: %v", err)
	}
	redSidewalk, err := twtcnSynthesize(twtcnOptions{Style: "wet-sidewalk", Width: 48, Height: 48, Repeat: 4, Wear: 0.35, Tint: "#CC3322", Seed: 5})
	if err != nil {
		t.Fatalf("redSidewalk: %v", err)
	}
	baseRedDelta := twtcnTestRedMinusBlue(baseSidewalk.albedo)
	tintedRedDelta := twtcnTestRedMinusBlue(redSidewalk.albedo)
	if tintedRedDelta <= baseRedDelta+12.0 {
		t.Fatalf("expected red tint to increase R-B channel delta significantly: base=%.2f tinted=%.2f",
			baseRedDelta, tintedRedDelta)
	}
}

func TestTexWetConcreteCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-json"}},
		{"positional-arg", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "concrete", "-o", outDir, "-mode", "dry", "-json"}},
		{"size-too-small", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-repeat", "64", "-json"}},
		{"wear-negative", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-wear", "1.5", "-json"}},
		{"bad-tint-format", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-tint", "not-hex", "-json"}},
		{"bad-tint-length", []string{"gen", "tex", "concrete", "-mode", "wet-sidewalk", "-o", outDir, "-tint", "#12345", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
			}
			var doc struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				Error   string `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid JSON error envelope: %v\nraw: %s", tc.name, err, stdout.String())
			}
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("%s: unexpected JSON error envelope: %+v", tc.name, doc)
			}
		})
	}
}

func twtcnTestDecodePNG(t *testing.T, path string) image.Image {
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

func twtcnTestRedMinusBlue(img *image.NRGBA) float64 {
	b := img.Bounds()
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			off := img.PixOffset(x, y)
			sum += float64(img.Pix[off]) - float64(img.Pix[off+2])
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}
