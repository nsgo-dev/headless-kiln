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

func TestTexCobbleStreetWetAllStylesAndMaps(t *testing.T) {
	reports := make(map[string]tcblwReport, len(tcblwValidStyles))

	for _, style := range tcblwValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "cobblestreet",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tcblwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Wear != 0.45 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc.tcblwReport)
			}
			if want := filepath.Join(outDir, "albedo.png"); doc.Output != want {
				t.Fatalf("output=%q, want %q", doc.Output, want)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness <= 0.02 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			reports[style] = doc.tcblwReport

			expectedFiles := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			for _, p := range expectedFiles {
				img := tcblwTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 128).
			normImg := tcblwTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("style=%s normal map pixel (%d,%d) has B=%d < 128", style, x, y, b8)
					}
					sumB += float64(b8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 185 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 185 (+Z facing)", style, meanB)
			}

			// Style-specific physical PBR assertions.
			switch style {
			case "puddle":
				if doc.PuddleFraction <= 0.05 {
					t.Fatalf("puddle style expected PuddleFraction > 0.05, got %.4f", doc.PuddleFraction)
				}
				// Verify puddle pixels have ultra-low roughness and flat level normals (128,128,255).
				roughImg := tcblwTestDecodePNG(t, doc.Roughness)
				flatMirrorPixels := 0
				for y := 0; y < 64; y++ {
					for x := 0; x < 64; x++ {
						r, _, _, _ := roughImg.At(x, y).RGBA()
						nr, ng, nb, _ := normImg.At(x, y).RGBA()
						if (r>>8) <= 15 &&
							math.Abs(float64(nr>>8)-128) <= 2 &&
							math.Abs(float64(ng>>8)-128) <= 2 &&
							(nb>>8) >= 253 {
							flatMirrorPixels++
						}
					}
				}
				if flatMirrorPixels == 0 {
					t.Fatalf("puddle style expected flat-normal mirror-smooth water pixels, got 0")
				}

			case "mossy":
				if doc.MossFraction <= 0.05 {
					t.Fatalf("mossy style expected MossFraction > 0.05, got %.4f", doc.MossFraction)
				}
				// Mossy cobbles should have noticeable green-dominant moss pixels in albedo.
				albedoImg := tcblwTestDecodePNG(t, doc.Albedo)
				greenPixels := 0
				for y := 0; y < 64; y++ {
					for x := 0; x < 64; x++ {
						r, g, b, _ := albedoImg.At(x, y).RGBA()
						if (g>>8) > (r>>8)+8 && (g>>8) > (b>>8)+10 {
							greenPixels++
						}
					}
				}
				if greenPixels < 100 {
					t.Fatalf("mossy style expected >= 100 green moss pixels in 64x64 tile, got %d", greenPixels)
				}
			}
		})
	}

	// Rain-slicked wet cobbles should be glossier (lower mean roughness) than mossy cobbles.
	if reports["rain"].MeanRoughness >= reports["mossy"].MeanRoughness {
		t.Fatalf("expected rain meanRoughness (%.4f) < mossy meanRoughness (%.4f)",
			reports["rain"].MeanRoughness, reports["mossy"].MeanRoughness)
	}
}

func TestTexCobbleStreetWetDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "cobblestreet",
			"-o", outDir,
			"-style", "puddle",
			"-size", "48",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=puddle") {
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

func TestTexCobbleStreetWetExactPeriodicity(t *testing.T) {
	for _, style := range tcblwValidStyles {
		opts := tcblwOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.5,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			eX0 := tcblwEvaluatePixel(0.0, coord, opts, false, tcblwRGB{})
			eX1 := tcblwEvaluatePixel(1.0, coord, opts, false, tcblwRGB{})
			if math.Abs(eX0.Height-eX1.Height) > 1e-9 ||
				math.Abs(eX0.Roughness-eX1.Roughness) > 1e-9 ||
				math.Abs(eX0.Col.R-eX1.Col.R) > 1e-9 ||
				math.Abs(eX0.Col.G-eX1.Col.G) > 1e-9 ||
				math.Abs(eX0.Col.B-eX1.Col.B) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, eX0.Height, eX1.Height, eX0.Roughness, eX1.Roughness)
			}

			eY0 := tcblwEvaluatePixel(coord, 0.0, opts, false, tcblwRGB{})
			eY1 := tcblwEvaluatePixel(coord, 1.0, opts, false, tcblwRGB{})
			if math.Abs(eY0.Height-eY1.Height) > 1e-9 ||
				math.Abs(eY0.Roughness-eY1.Roughness) > 1e-9 ||
				math.Abs(eY0.Col.R-eY1.Col.R) > 1e-9 ||
				math.Abs(eY0.Col.G-eY1.Col.G) > 1e-9 ||
				math.Abs(eY0.Col.B-eY1.Col.B) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, eY0.Height, eY1.Height, eY0.Roughness, eY1.Roughness)
			}
		}
	}
}

func TestTexCobbleStreetWetWearAndTintVariations(t *testing.T) {
	// Verify -wear increases puddle fraction in puddle style and moss fraction in mossy style.
	lowPuddle, err := tcblwSynthesize(tcblwOptions{Style: "puddle", Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 17})
	if err != nil {
		t.Fatalf("lowPuddle: %v", err)
	}
	highPuddle, err := tcblwSynthesize(tcblwOptions{Style: "puddle", Width: 64, Height: 64, Repeat: 4, Wear: 1.0, Seed: 17})
	if err != nil {
		t.Fatalf("highPuddle: %v", err)
	}
	if highPuddle.PuddleFraction <= lowPuddle.PuddleFraction {
		t.Fatalf("expected high wear puddleFraction (%.4f) > low wear (%.4f)",
			highPuddle.PuddleFraction, lowPuddle.PuddleFraction)
	}

	lowMoss, err := tcblwSynthesize(tcblwOptions{Style: "mossy", Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 17})
	if err != nil {
		t.Fatalf("lowMoss: %v", err)
	}
	highMoss, err := tcblwSynthesize(tcblwOptions{Style: "mossy", Width: 64, Height: 64, Repeat: 4, Wear: 1.0, Seed: 17})
	if err != nil {
		t.Fatalf("highMoss: %v", err)
	}
	if highMoss.MossFraction <= lowMoss.MossFraction {
		t.Fatalf("expected high wear mossFraction (%.4f) > low wear (%.4f)",
			highMoss.MossFraction, lowMoss.MossFraction)
	}

	// Verify -tint shifts albedo toward the requested hue.
	baseRain, err := tcblwSynthesize(tcblwOptions{Style: "rain", Width: 48, Height: 48, Repeat: 4, Wear: 0.35, Seed: 5})
	if err != nil {
		t.Fatalf("baseRain: %v", err)
	}
	redRain, err := tcblwSynthesize(tcblwOptions{Style: "rain", Width: 48, Height: 48, Repeat: 4, Wear: 0.35, Tint: "#CC3322", Seed: 5})
	if err != nil {
		t.Fatalf("redRain: %v", err)
	}
	baseRedRatio := tcblwTestRedMinusBlue(baseRain.Albedo)
	tintedRedRatio := tcblwTestRedMinusBlue(redRain.Albedo)
	if tintedRedRatio <= baseRedRatio+12.0 {
		t.Fatalf("expected red tint to increase R-B channel delta significantly: base=%.2f tinted=%.2f",
			baseRedRatio, tintedRedRatio)
	}
}

func TestTexCobbleStreetWetCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-json"}},
		{"positional-arg", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "cobblestreet", "-o", outDir, "-style", "dry", "-json"}},
		{"size-too-small", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-repeat", "64", "-json"}},
		{"wear-negative", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-wear", "1.5", "-json"}},
		{"bad-tint-format", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-tint", "not-hex", "-json"}},
		{"bad-tint-length", []string{"gen", "tex", "cobblestreet", "-style", "rain", "-o", outDir, "-tint", "#12345", "-json"}},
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

func tcblwTestDecodePNG(t *testing.T, path string) image.Image {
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

func tcblwTestRedMinusBlue(img *image.NRGBA) float64 {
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
