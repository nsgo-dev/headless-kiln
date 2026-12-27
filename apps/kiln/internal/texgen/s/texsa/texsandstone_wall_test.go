package texsa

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

func TestTexSandstoneWallAllStylesAndMaps(t *testing.T) {
	reports := make(map[string]tsndwReport, len(tsndwValidStyles))

	for _, style := range tsndwValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "sandstone",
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

			var doc tsndwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Wear != 0.45 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc.tsndwReport)
			}
			if doc.Output != outDir {
				t.Fatalf("output=%q, want %q", doc.Output, outDir)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness < 0.45 || doc.MeanRoughness > 0.96 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible matte sandstone range", style, doc.MeanRoughness)
			}

			reports[style] = doc.tsndwReport

			expectedFiles := []string{
				filepath.Join(outDir, "albedo.png"),
				filepath.Join(outDir, "normal.png"),
				filepath.Join(outDir, "roughness.png"),
				filepath.Join(outDir, "ao.png"),
				filepath.Join(outDir, "height.png"),
			}
			for _, p := range expectedFiles {
				img := tsndwTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B >= 128).
			normImg := tsndwTestDecodePNG(t, doc.Normal)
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

			// Style-specific physical palette & structural assertions.
			albedoImg := tsndwTestDecodePNG(t, doc.Albedo)
			var sumR, sumG, sumBl float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					r, g, b, _ := albedoImg.At(x, y).RGBA()
					sumR += float64(r >> 8)
					sumG += float64(g >> 8)
					sumBl += float64(b >> 8)
				}
			}
			meanR := sumR / (64 * 64)
			meanG := sumG / (64 * 64)
			meanBl := sumBl / (64 * 64)

			switch style {
			case "ashlar":
				if doc.MortarFraction <= 0.03 {
					t.Fatalf("ashlar style expected MortarFraction > 0.03, got %.4f", doc.MortarFraction)
				}
				// Golden Sahara sandstone should be warm (R > G > B).
				if !(meanR > meanG && meanG > meanBl) {
					t.Fatalf("ashlar style expected warm golden R>G>B, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanBl)
				}
			case "petra":
				if doc.MortarFraction <= 0.02 {
					t.Fatalf("petra style expected MortarFraction > 0.02, got %.4f", doc.MortarFraction)
				}
				// Petra rose-red sandstone should have a strong red-over-green chroma shift.
				if (meanR - meanG) < 35.0 {
					t.Fatalf("petra style expected strong rose-red R-G >= 35, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanBl)
				}
			case "mudbrick":
				if doc.ErosionFraction <= 0.05 {
					t.Fatalf("mudbrick style expected ErosionFraction > 0.05 at wear=0.45, got %.4f", doc.ErosionFraction)
				}
				if !(meanR > meanG && meanG > meanBl) {
					t.Fatalf("mudbrick style expected warm earthen R>G>B, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanBl)
				}
			}
		})
	}

	// Golden ashlar and sun-baked adobe plaster should be brighter on average than deep rose-red Petra rock.
	if reports["ashlar"].MeanLuminance <= reports["petra"].MeanLuminance {
		t.Fatalf("expected ashlar meanLuminance (%.4f) > petra meanLuminance (%.4f)",
			reports["ashlar"].MeanLuminance, reports["petra"].MeanLuminance)
	}
}

func TestTexSandstoneWallDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "sandstone",
			"-o", outDir,
			"-style", "petra",
			"-size", "48",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=petra") {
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

func TestTexSandstoneWallExactPeriodicity(t *testing.T) {
	for _, style := range tsndwValidStyles {
		opts := tsndwOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.5,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			eX0 := tsndwEvaluatePixel(0.0, coord, opts, false, tsndwRGB{})
			eX1 := tsndwEvaluatePixel(1.0, coord, opts, false, tsndwRGB{})
			if math.Abs(eX0.height-eX1.height) > 1e-9 ||
				math.Abs(eX0.roughness-eX1.roughness) > 1e-9 ||
				math.Abs(eX0.col.r-eX1.col.r) > 1e-9 ||
				math.Abs(eX0.col.g-eX1.col.g) > 1e-9 ||
				math.Abs(eX0.col.b-eX1.col.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, eX0.height, eX1.height, eX0.roughness, eX1.roughness)
			}

			eY0 := tsndwEvaluatePixel(coord, 0.0, opts, false, tsndwRGB{})
			eY1 := tsndwEvaluatePixel(coord, 1.0, opts, false, tsndwRGB{})
			if math.Abs(eY0.height-eY1.height) > 1e-9 ||
				math.Abs(eY0.roughness-eY1.roughness) > 1e-9 ||
				math.Abs(eY0.col.r-eY1.col.r) > 1e-9 ||
				math.Abs(eY0.col.g-eY1.col.g) > 1e-9 ||
				math.Abs(eY0.col.b-eY1.col.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)",
					style, coord, eY0.height, eY1.height, eY0.roughness, eY1.roughness)
			}
		}
	}
}

func TestTexSandstoneWallWearAndTintVariations(t *testing.T) {
	// Verify -wear increases erosion and mortar recession across all styles.
	for _, style := range tsndwValidStyles {
		lowWear, err := tsndwSynthesize(tsndwOptions{Style: style, Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 17})
		if err != nil {
			t.Fatalf("%s lowWear: %v", style, err)
		}
		highWear, err := tsndwSynthesize(tsndwOptions{Style: style, Width: 64, Height: 64, Repeat: 4, Wear: 1.0, Seed: 17})
		if err != nil {
			t.Fatalf("%s highWear: %v", style, err)
		}
		if highWear.erosionFraction <= lowWear.erosionFraction {
			t.Fatalf("style=%s expected high wear erosionFraction (%.4f) > low wear (%.4f)",
				style, highWear.erosionFraction, lowWear.erosionFraction)
		}
		if highWear.mortarFraction <= lowWear.mortarFraction {
			t.Fatalf("style=%s expected high wear mortarFraction (%.4f) > low wear (%.4f)",
				style, highWear.mortarFraction, lowWear.mortarFraction)
		}
	}

	// Verify -tint shifts albedo toward the requested hue.
	baseAshlar, err := tsndwSynthesize(tsndwOptions{Style: "ashlar", Width: 48, Height: 48, Repeat: 4, Wear: 0.35, Seed: 5})
	if err != nil {
		t.Fatalf("baseAshlar: %v", err)
	}
	blueAshlar, err := tsndwSynthesize(tsndwOptions{Style: "ashlar", Width: 48, Height: 48, Repeat: 4, Wear: 0.35, Tint: "#2266CC", Seed: 5})
	if err != nil {
		t.Fatalf("blueAshlar: %v", err)
	}
	baseBlueMinusRed := tsndwTestBlueMinusRed(baseAshlar.albedo)
	tintedBlueMinusRed := tsndwTestBlueMinusRed(blueAshlar.albedo)
	if tintedBlueMinusRed <= baseBlueMinusRed+40.0 {
		t.Fatalf("expected blue tint to increase B-R channel delta significantly: base=%.2f tinted=%.2f",
			baseBlueMinusRed, tintedBlueMinusRed)
	}
}

func TestTexSandstoneWallCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-json"}},
		{"positional-arg", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "sandstone", "-o", outDir, "-style", "granite", "-json"}},
		{"size-too-small", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-repeat", "64", "-json"}},
		{"wear-negative", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-wear", "1.5", "-json"}},
		{"bad-tint-format", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-tint", "not-hex", "-json"}},
		{"bad-tint-length", []string{"gen", "tex", "sandstone", "-style", "ashlar", "-o", outDir, "-tint", "#12345", "-json"}},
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

func tsndwTestDecodePNG(t *testing.T, path string) image.Image {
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

func tsndwTestBlueMinusRed(img *image.NRGBA) float64 {
	b := img.Bounds()
	var sum float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			off := img.PixOffset(x, y)
			sum += float64(img.Pix[off+2]) - float64(img.Pix[off])
		}
	}
	return sum / float64(b.Dx()*b.Dy())
}
