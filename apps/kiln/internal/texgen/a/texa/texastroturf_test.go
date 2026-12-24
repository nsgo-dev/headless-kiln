package texa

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

func tatrfReadPNG(t *testing.T, path string) *image.NRGBA {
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
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x-b.Min.X, y-b.Min.Y, img.At(x, y))
		}
	}
	return dst
}

func TestTexAstroTurfAllStylesAndMaps(t *testing.T) {
	reports := make(map[string]tatrfReport, len(tatrfStyles))

	for _, style := range tatrfStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "astroturf",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.35",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want=%d stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tatrfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal JSON: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 42 {
				t.Fatalf("style %s: unexpected JSON envelope: %+v", style, doc)
			}

			expectedPaths := map[string]string{
				"albedo":    filepath.Join(outDir, "albedo.png"),
				"normal":    filepath.Join(outDir, "normal.png"),
				"roughness": filepath.Join(outDir, "roughness.png"),
				"ao":        filepath.Join(outDir, "ao.png"),
				"height":    filepath.Join(outDir, "height.png"),
			}
			if doc.Albedo != expectedPaths["albedo"] ||
				doc.Normal != expectedPaths["normal"] ||
				doc.Roughness != expectedPaths["roughness"] ||
				doc.AO != expectedPaths["ao"] ||
				doc.Height != expectedPaths["height"] {
				t.Fatalf("style %s: unexpected output paths: %+v", style, doc)
			}

			albedo := tatrfReadPNG(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("style %s: albedo dims=%v want 64x64", style, albedo.Bounds())
			}

			normal := tatrfReadPNG(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("style %s: normal dims=%v want 64x64", style, normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected positive tangent-space normal Z, got B=%d", style, normal.Pix[i+2])
				}
			}

			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tatrfReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s dims=%v want 64x64", style, p, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)",
							style, p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.005 {
				t.Fatalf("style %s: contrastStdDev=%.4f unexpectedly flat", style, doc.ContrastStdDev)
			}
			if doc.MeanAO <= 0.35 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds threshold", style, doc.SeamlessEdgeDiff)
			}

			if style == "stadium" {
				// Center horizontal row (v=0.5) should contain crisp bright white yard-line pixels.
				brightPixels := 0
				yMid := 32
				for x := 0; x < 64; x++ {
					c := albedo.NRGBAAt(x, yMid)
					if c.R > 180 && c.G > 180 && c.B > 175 {
						brightPixels++
					}
				}
				if brightPixels < 24 {
					t.Fatalf("stadium style expected painted white yard-line at v=0.5, found only %d bright pixels", brightPixels)
				}
			}

			reports[style] = doc.tatrfReport
		})
	}

	// Physical contrast: manicured golf putting green should be smoother (lower roughness) than backyard lawn.
	if reports["golf"].MeanRoughness >= reports["backyard"].MeanRoughness-0.12 {
		t.Fatalf("expected golf roughness (%.4f) < backyard (%.4f) - 0.12",
			reports["golf"].MeanRoughness, reports["backyard"].MeanRoughness)
	}

	// Text output mode smoke test.
	textDir := filepath.Join(t.TempDir(), "textmode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "astroturf",
		"-o", textDir,
		"-style", "golf",
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=golf") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexAstroTurfSeamlessAndDeterministic(t *testing.T) {
	// Exact mathematical periodicity across U and V for all styles and odd/even repeats.
	for _, style := range tatrfStyles {
		for _, rep := range []int{1, 3, 4} {
			opts := tatrfOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: rep,
				Wear:   0.4,
				Seed:   123,
			}
			seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9
			for i := 0; i < 8; i++ {
				coord := float64(i) / 8.0
				a := tatrfEvalSurface(0.0, coord, opts, false, tatrfRGB{}, seedBase)
				b := tatrfEvalSurface(1.0, coord, opts, false, tatrfRGB{}, seedBase)
				if math.Abs(a.height-b.height) > 1e-9 || math.Abs(a.roughness-b.roughness) > 1e-9 ||
					math.Abs(a.albedo.r-b.albedo.r) > 1e-9 || math.Abs(a.albedo.g-b.albedo.g) > 1e-9 {
					t.Fatalf("style=%s repeat=%d: X periodicity broken at v=%.3f: %+v vs %+v", style, rep, coord, a, b)
				}
				c := tatrfEvalSurface(coord, 0.0, opts, false, tatrfRGB{}, seedBase)
				d := tatrfEvalSurface(coord, 1.0, opts, false, tatrfRGB{}, seedBase)
				if math.Abs(c.height-d.height) > 1e-9 || math.Abs(c.roughness-d.roughness) > 1e-9 ||
					math.Abs(c.albedo.r-d.albedo.r) > 1e-9 || math.Abs(c.albedo.g-d.albedo.g) > 1e-9 {
					t.Fatalf("style=%s repeat=%d: Y periodicity broken at u=%.3f: %+v vs %+v", style, rep, coord, c, d)
				}
			}
		}
	}

	// Byte-for-byte determinism for same seed, and variation for different seed.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{outA, "77"},
		{outB, "77"},
		{outC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "astroturf",
			"-o", tc.dir,
			"-style", "backyard",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		ba, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatalf("read a/%s: %v", name, err)
		}
		bb, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatalf("read b/%s: %v", name, err)
		}
		bc, err := os.ReadFile(filepath.Join(outC, name))
		if err != nil {
			t.Fatalf("read c/%s: %v", name, err)
		}
		if !bytes.Equal(ba, bb) {
			t.Fatalf("expected deterministic byte-identical %s for same seed", name)
		}
		if bytes.Equal(ba, bc) {
			t.Fatalf("expected different %s output for different seed", name)
		}
	}
}

func TestTexAstroTurfWearAndTintVariations(t *testing.T) {
	// Wear variation on backyard style: higher wear should flatten height and increase roughness.
	fresh, err := tatrfSynthesize(tatrfOptions{
		Style:  "backyard",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.0,
		Seed:   55,
	})
	if err != nil {
		t.Fatalf("fresh synthesize: %v", err)
	}
	worn, err := tatrfSynthesize(tatrfOptions{
		Style:  "backyard",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   1.0,
		Seed:   55,
	})
	if err != nil {
		t.Fatalf("worn synthesize: %v", err)
	}
	if worn.report.MeanHeight >= fresh.report.MeanHeight-0.02 {
		t.Fatalf("expected worn height (%.4f) < fresh height (%.4f) - 0.02", worn.report.MeanHeight, fresh.report.MeanHeight)
	}
	if worn.report.MeanRoughness <= fresh.report.MeanRoughness+0.02 {
		t.Fatalf("expected worn roughness (%.4f) > fresh roughness (%.4f) + 0.02", worn.report.MeanRoughness, fresh.report.MeanRoughness)
	}

	// Tint override: applying a blue tint should shift mean blue channel substantially above default green.
	base, err := tatrfSynthesize(tatrfOptions{
		Style:  "stadium",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.2,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("base synthesize: %v", err)
	}
	tinted, err := tatrfSynthesize(tatrfOptions{
		Style:  "stadium",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Tint:   "#1E6BFF",
		Wear:   0.2,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("tinted synthesize: %v", err)
	}

	var baseB, tintedB float64
	for i := 0; i < len(base.albedo.Pix); i += 4 {
		baseB += float64(base.albedo.Pix[i+2])
		tintedB += float64(tinted.albedo.Pix[i+2])
	}
	n := float64(len(base.albedo.Pix) / 4)
	if tintedB/n <= baseB/n+40.0 {
		t.Fatalf("expected blue tint to raise mean blue channel by >40, got base=%.2f tinted=%.2f", baseB/n, tintedB/n)
	}
}

func TestTexAstroTurfUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing out", []string{"gen", "tex", "astroturf"}},
		{"positional arg", []string{"gen", "tex", "astroturf", "-o", dir, "extra"}},
		{"bad style", []string{"gen", "tex", "astroturf", "-o", dir, "-style", "clay"}},
		{"size too small", []string{"gen", "tex", "astroturf", "-o", dir, "-size", "8"}},
		{"size too large", []string{"gen", "tex", "astroturf", "-o", dir, "-size", "8192"}},
		{"repeat too small", []string{"gen", "tex", "astroturf", "-o", dir, "-repeat", "0"}},
		{"repeat too large", []string{"gen", "tex", "astroturf", "-o", dir, "-repeat", "100"}},
		{"wear negative", []string{"gen", "tex", "astroturf", "-o", dir, "-wear", "-0.1"}},
		{"wear above 1", []string{"gen", "tex", "astroturf", "-o", dir, "-wear", "1.5"}},
		{"bad tint", []string{"gen", "tex", "astroturf", "-o", dir, "-tint", "not-a-color"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: exit=%d want=%d stderr=%s stdout=%s", tc.name, code, ExitUsage, stderr.String(), stdout.String())
			}
		})
	}
}
