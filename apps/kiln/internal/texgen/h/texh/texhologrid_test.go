package texh

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexHoloGridAllStylesAndCLI(t *testing.T) {
	dir := t.TempDir()
	meanRough := make(map[string]float64, len(thlgrStyles))

	for _, style := range thlgrStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "out_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "hologrid",
				"-o", outDir,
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

			var doc thlgrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal json: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("style %s: unexpected envelope: %+v", style, doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("style %s: unexpected report fields: %+v", style, doc)
			}
			if doc.MeanLuminance <= 0.02 || doc.MeanLuminance >= 0.90 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.02 {
				t.Fatalf("style %s: unexpectedly flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.20 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			meanRough[style] = doc.MeanRoughness

			expectedFiles := map[string]string{
				"albedo.png":    doc.Maps.Albedo,
				"normal.png":    doc.Maps.Normal,
				"roughness.png": doc.Maps.Roughness,
				"ao.png":        doc.Maps.AO,
				"height.png":    doc.Maps.Height,
			}
			for name, gotPath := range expectedFiles {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("style %s: map %s path = %q, want %q", style, name, gotPath, wantPath)
				}
				img := thlgrReadNRGBA(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds = %v, want 64x64", style, name, img.Bounds())
				}
				switch name {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: normal map Z=%d < 128 at pixel %d", style, img.Pix[i+2], i/4)
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s: %s expected grayscale pixel, got (%d,%d,%d)", style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}
		})
	}

	// Matte cyber synth-deck should be rougher on average than alien bio-alloy/crystal matrix.
	if meanRough["cyber"] <= meanRough["alien"]+0.10 {
		t.Fatalf("expected cyber roughness (%.4f) > alien roughness (%.4f) + 0.10", meanRough["cyber"], meanRough["alien"])
	}

	// Verify human-readable text output mode.
	textOut := filepath.Join(dir, "text_tactical")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "hologrid",
		"-o", textOut,
		"-style", "tactical",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOut) || !strings.Contains(stdout.String(), "style=tactical") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexHoloGridDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "77"},
		{outB, "77"},
		{outC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "hologrid",
			"-o", tc.out,
			"-style", "cyber",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatalf("read a/%s: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatalf("read b/%s: %v", name, err)
		}
		bC, err := os.ReadFile(filepath.Join(outC, name))
		if err != nil {
			t.Fatalf("read c/%s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s is not deterministic for identical seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s did not change for different seed", name)
		}
	}

	// Verify seamless wrap continuity across left/right and top/bottom borders for all 3 styles.
	for _, style := range thlgrStyles {
		maps, err := thlgrSynthesize(thlgrOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Wear:   0.3,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("thlgrSynthesize(%s): %v", style, err)
		}
		lrEdge := thlgrMeanColDiff(maps.height, 0, 127)
		if lrEdge > 10.0 {
			t.Fatalf("style %s: horizontal height seam too large: edge=%.2f", style, lrEdge)
		}
		tbEdge := thlgrMeanRowDiff(maps.height, 0, 127)
		if tbEdge > 10.0 {
			t.Fatalf("style %s: vertical height seam too large: edge=%.2f", style, tbEdge)
		}
		if maps.report.SeamlessEdgeDiff > 0.08 {
			t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, maps.report.SeamlessEdgeDiff)
		}
	}
}

func TestTexHoloGridWearAndTintVariations(t *testing.T) {
	for _, style := range thlgrStyles {
		clean, err := thlgrSynthesize(thlgrOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.0,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("clean %s: %v", style, err)
		}
		worn, err := thlgrSynthesize(thlgrOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Wear:   0.95,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("worn %s: %v", style, err)
		}
		if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
			t.Fatalf("style %s: expected -wear 0.95 to alter albedo vs -wear 0.0", style)
		}
		if bytes.Equal(clean.roughness.Pix, worn.roughness.Pix) {
			t.Fatalf("style %s: expected -wear 0.95 to alter roughness vs -wear 0.0", style)
		}
		if worn.report.MeanRoughness <= clean.report.MeanRoughness {
			t.Fatalf("style %s: expected worn roughness (%.4f) > clean roughness (%.4f)",
				style, worn.report.MeanRoughness, clean.report.MeanRoughness)
		}

		redTint, err := thlgrSynthesize(thlgrOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Tint:   "#FF2020",
			Wear:   0.2,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("red tint %s: %v", style, err)
		}
		greenTint, err := thlgrSynthesize(thlgrOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 4,
			Tint:   "#20FF20",
			Wear:   0.2,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("green tint %s: %v", style, err)
		}
		rRed, gRed, _ := thlgrMeanRGB(redTint.albedo)
		rGreen, gGreen, _ := thlgrMeanRGB(greenTint.albedo)
		if rRed <= rGreen || gGreen <= gRed {
			t.Fatalf("style %s: tint did not shift RGB as expected: redTint=(%.3f,%.3f) greenTint=(%.3f,%.3f)",
				style, rRed, gRed, rGreen, gGreen)
		}
	}
}

func TestTexHoloGridCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "maps")

	cases := [][]string{
		{"gen", "tex", "hologrid"},
		{"gen", "tex", "hologrid", "unexpected-arg", "-o", outDir},
		{"gen", "tex", "hologrid", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "hologrid", "-o", outDir, "-size", "8"},
		{"gen", "tex", "hologrid", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "hologrid", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "hologrid", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "hologrid", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "hologrid", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "hologrid", "-o", outDir, "-tint", "#123"},
		{"gen", "tex", "hologrid", "-o", outDir, "-tint", "zzzzzz"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d; stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "hologrid", "-o", outDir, "-style", "bogus", "-json"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}

func thlgrReadNRGBA(t *testing.T, path string) *image.NRGBA {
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
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba
	}
	b := img.Bounds()
	dst := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dst.Set(x, y, img.At(x, y))
		}
	}
	return dst
}

func thlgrMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var r, g, b float64
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return r / n, g / n, b / n
}

func thlgrMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	for y := 0; y < h; y++ {
		o0 := (y*w + x0) * 4
		o1 := (y*w + x1) * 4
		sum += math.Abs(float64(img.Pix[o0]) - float64(img.Pix[o1]))
	}
	return sum / float64(h)
}

func thlgrMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	b := img.Bounds()
	w := b.Dx()
	var sum float64
	for x := 0; x < w; x++ {
		o0 := (y0*w + x) * 4
		o1 := (y1*w + x) * 4
		sum += math.Abs(float64(img.Pix[o0]) - float64(img.Pix[o1]))
	}
	return sum / float64(w)
}
