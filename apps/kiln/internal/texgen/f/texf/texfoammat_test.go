package texf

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

func TestTexFoamMatAllStylesAndPBRMaps(t *testing.T) {
	meanRough := make(map[string]float64, len(tfmmtValidStyles))

	for _, style := range tfmmtValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "foammat",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.20",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tfmmtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Out != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 42 {
				t.Fatalf("unexpected metadata: %+v", doc)
			}
			if doc.MeanLuminance <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
				t.Fatalf("expected positive PBR metrics, got %+v", doc)
			}
			meanRough[style] = doc.MeanRoughness

			wantFiles := map[string]string{
				"albedo":    filepath.Join(outDir, "albedo.png"),
				"normal":    filepath.Join(outDir, "normal.png"),
				"roughness": filepath.Join(outDir, "roughness.png"),
				"ao":        filepath.Join(outDir, "ao.png"),
				"height":    filepath.Join(outDir, "height.png"),
			}
			if doc.Maps.Albedo != wantFiles["albedo"] ||
				doc.Maps.Normal != wantFiles["normal"] ||
				doc.Maps.Roughness != wantFiles["roughness"] ||
				doc.Maps.AO != wantFiles["ao"] ||
				doc.Maps.Height != wantFiles["height"] {
				t.Fatalf("unexpected map paths: %+v", doc.Maps)
			}

			for name, path := range wantFiles {
				img := tfmmtDecodePNG(t, path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s (%s): got %dx%d, want 64x64", style, name, img.Bounds().Dx(), img.Bounds().Dy())
				}
				if name == "normal" {
					for y := 0; y < 64; y++ {
						for x := 0; x < 64; x++ {
							_, _, b, _ := img.At(x, y).RGBA()
							if b>>8 < 128 {
								t.Fatalf("%s normal at (%d,%d) has negative Z (B=%d)", style, x, y, b>>8)
							}
						}
					}
				}
			}
		})
	}

	// EVA puzzle foam should be noticeably more matte than semi-matte dojo vinyl tatami,
	// and dojo vinyl tatami should be rougher than satin wrestling vinyl at low wear.
	if meanRough["puzzle"] <= meanRough["dojo"]+0.10 {
		t.Fatalf("expected puzzle roughness (%.4f) > dojo (%.4f) + 0.10", meanRough["puzzle"], meanRough["dojo"])
	}
	if meanRough["dojo"] <= meanRough["wrestling"]+0.05 {
		t.Fatalf("expected dojo roughness (%.4f) > wrestling (%.4f) + 0.05", meanRough["dojo"], meanRough["wrestling"])
	}
}

func TestTexFoamMatTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "text_out")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "foammat",
		"-o", outDir,
		"-style", "dojo",
		"-size", "64",
		"-repeat", "3",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode failed: exit=%d stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outDir) || !strings.Contains(out, "style=dojo") || !strings.Contains(out, "repeat=3") {
		t.Fatalf("unexpected text stdout: %q", out)
	}
}

func TestTexFoamMatDeterminismAndSeamless(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

	runCase := func(dir, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "foammat",
			"-o", dir,
			"-style", "puzzle",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run seed=%s failed: exit=%d stderr=%s", seed, code, stderr.String())
		}
	}

	runCase(dirA, "101")
	runCase(dirB, "101")
	runCase(dirC, "202")

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		a, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A/%s: %v", name, err)
		}
		b, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B/%s: %v", name, err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("non-deterministic PNG output for %s", name)
		}
	}

	albedoA, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	albedoC, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(albedoA, albedoC) {
		t.Fatalf("expected different seeds to produce distinct albedo PNGs")
	}

	// Verify seamless wrap continuity across all 3 styles on the heightfield.
	for _, style := range tfmmtValidStyles {
		maps, err := tfmmtSynthesize(tfmmtOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.3,
			Seed:   17,
		})
		if err != nil {
			t.Fatalf("tfmmtSynthesize(%s): %v", style, err)
		}
		edgeX := tfmmtGrayColDiff(maps.height, 0, 63)
		innerX := tfmmtGrayColDiff(maps.height, 0, 1)
		if math.Abs(edgeX-innerX) > 12.0 {
			t.Fatalf("style %s: horizontal seam discontinuity edgeDiff=%.2f innerDiff=%.2f", style, edgeX, innerX)
		}
		edgeY := tfmmtGrayRowDiff(maps.height, 0, 63)
		innerY := tfmmtGrayRowDiff(maps.height, 0, 1)
		if math.Abs(edgeY-innerY) > 12.0 {
			t.Fatalf("style %s: vertical seam discontinuity edgeDiff=%.2f innerDiff=%.2f", style, edgeY, innerY)
		}
	}
}

func TestTexFoamMatWearAndTintVariations(t *testing.T) {
	// High wear on wrestling mat introduces dusty chalk scuffs, increasing both luminance and roughness.
	cleanWrest, err := tfmmtSynthesize(tfmmtOptions{
		Style: "wrestling", Width: 64, Height: 64, Repeat: 2, Wear: 0.0, Seed: 13,
	})
	if err != nil {
		t.Fatalf("clean wrestling: %v", err)
	}
	wornWrest, err := tfmmtSynthesize(tfmmtOptions{
		Style: "wrestling", Width: 64, Height: 64, Repeat: 2, Wear: 0.95, Seed: 13,
	})
	if err != nil {
		t.Fatalf("worn wrestling: %v", err)
	}
	if wornWrest.meanRoughness <= cleanWrest.meanRoughness+0.03 {
		t.Fatalf("expected chalk wear to raise wrestling roughness: clean=%.4f worn=%.4f",
			cleanWrest.meanRoughness, wornWrest.meanRoughness)
	}
	if wornWrest.meanLuminance <= cleanWrest.meanLuminance {
		t.Fatalf("expected chalk scuffs to brighten wrestling mat: clean=%.4f worn=%.4f",
			cleanWrest.meanLuminance, wornWrest.meanLuminance)
	}

	// Custom red tint on puzzle mat should shift red channel above blue channel.
	defaultPuzzle, err := tfmmtSynthesize(tfmmtOptions{
		Style: "puzzle", Width: 64, Height: 64, Repeat: 2, Wear: 0.1, Seed: 9,
	})
	if err != nil {
		t.Fatalf("default puzzle: %v", err)
	}
	redPuzzle, err := tfmmtSynthesize(tfmmtOptions{
		Style: "puzzle", Width: 64, Height: 64, Repeat: 2, Tint: "#C82832", Wear: 0.1, Seed: 9,
	})
	if err != nil {
		t.Fatalf("red puzzle: %v", err)
	}
	defR, _, defB := tfmmtMeanRGB(defaultPuzzle.albedo)
	redR, _, redB := tfmmtMeanRGB(redPuzzle.albedo)
	if defB <= defR {
		t.Fatalf("expected default royal-blue puzzle mat to have B (%.3f) > R (%.3f)", defB, defR)
	}
	if redR <= redB {
		t.Fatalf("expected red-tinted puzzle mat to have R (%.3f) > B (%.3f)", redR, redB)
	}
}

func TestTexFoamMatCLIUsageErrors(t *testing.T) {
	outDir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "foammat", "-json"}},
		{"extra-arg", []string{"gen", "tex", "foammat", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "foammat", "-o", outDir, "-style", "carpet", "-json"}},
		{"small-size", []string{"gen", "tex", "foammat", "-o", outDir, "-size", "16", "-json"}},
		{"large-size", []string{"gen", "tex", "foammat", "-o", outDir, "-size", "8192", "-json"}},
		{"zero-repeat", []string{"gen", "tex", "foammat", "-o", outDir, "-repeat", "0", "-json"}},
		{"high-repeat", []string{"gen", "tex", "foammat", "-o", outDir, "-repeat", "32", "-json"}},
		{"neg-wear", []string{"gen", "tex", "foammat", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"high-wear", []string{"gen", "tex", "foammat", "-o", outDir, "-wear", "1.2", "-json"}},
		{"bad-tint", []string{"gen", "tex", "foammat", "-o", outDir, "-tint", "not-hex", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d want %d; stderr=%s stdout=%s", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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

func tfmmtDecodePNG(t *testing.T, path string) image.Image {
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

func tfmmtGrayColDiff(img *image.Gray, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		sum += math.Abs(float64(img.GrayAt(x0, y).Y) - float64(img.GrayAt(x1, y).Y))
	}
	return sum / float64(h)
}

func tfmmtGrayRowDiff(img *image.Gray, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		sum += math.Abs(float64(img.GrayAt(x, y0).Y) - float64(img.GrayAt(x, y1).Y))
	}
	return sum / float64(w)
}

func tfmmtMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	b := img.Bounds()
	var sr, sg, sb float64
	n := float64(b.Dx() * b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			sr += float64(c.R) / 255.0
			sg += float64(c.G) / 255.0
			sb += float64(c.B) / 255.0
		}
	}
	return sr / n, sg / n, sb / n
}
