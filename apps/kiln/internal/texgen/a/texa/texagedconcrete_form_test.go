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

func TestTexAgedConcreteFormCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tcnfmResult, len(tcnfmStyles))

	for _, style := range tcnfmStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "form_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "agedconcrete",
				"-o", outDir,
				"-style", tagcnFormStyleOf[style],
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.35",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tcnfmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.45 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.25 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedFiles := map[string]string{
				"albedo":    filepath.Join(outDir, "albedo.png"),
				"normal":    filepath.Join(outDir, "normal.png"),
				"roughness": filepath.Join(outDir, "roughness.png"),
				"ao":        filepath.Join(outDir, "ao.png"),
				"height":    filepath.Join(outDir, "height.png"),
			}
			if doc.Albedo != expectedFiles["albedo"] ||
				doc.Normal != expectedFiles["normal"] ||
				doc.Roughness != expectedFiles["roughness"] ||
				doc.AO != expectedFiles["ao"] ||
				doc.Height != expectedFiles["height"] {
				t.Fatalf("unexpected map paths: %+v", doc)
			}

			albedo := tcnfmReadPNG(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo unexpected bounds: %v", albedo.Bounds())
			}

			normal := tcnfmReadPNG(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal unexpected bounds: %v", normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected outward tangent normal Z>=128, got %d", style, normal.Pix[i+2])
				}
			}

			for _, path := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tcnfmReadPNG(t, path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected bounds: %v", path, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", path, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			reports[style] = doc
		})
	}

	// Smooth cast brutalist concrete panels should be less rough than board-formed or ribbed corduroy concrete.
	if reports["brutalist"].MeanRoughness >= reports["board"].MeanRoughness-0.05 {
		t.Fatalf("expected brutalist roughness (%.4f) < board (%.4f) - 0.05",
			reports["brutalist"].MeanRoughness, reports["board"].MeanRoughness)
	}
	if reports["brutalist"].MeanRoughness >= reports["ribbed"].MeanRoughness-0.08 {
		t.Fatalf("expected brutalist roughness (%.4f) < ribbed (%.4f) - 0.08",
			reports["brutalist"].MeanRoughness, reports["ribbed"].MeanRoughness)
	}
	// Deep fluted vertical channels in ribbed concrete should produce lower mean AO than flat brutalist panels.
	if reports["ribbed"].MeanAO >= reports["brutalist"].MeanAO-0.08 {
		t.Fatalf("expected ribbed meanAO (%.4f) < brutalist (%.4f) - 0.08",
			reports["ribbed"].MeanAO, reports["brutalist"].MeanAO)
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(dir, "text_mode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "agedconcrete",
		"-o", textDir,
		"-style", "snap-tie",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=brutalist") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexAgedConcreteFormDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		outDir string
		seed   string
	}{
		{dirA, "77"},
		{dirB, "77"},
		{dirC, "78"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "agedconcrete",
			"-o", tc.outDir,
			"-style", "board",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: code=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		aBytes, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A %s: %v", name, err)
		}
		bBytes, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B %s: %v", name, err)
		}
		if !bytes.Equal(aBytes, bBytes) {
			t.Fatalf("%s is not deterministic for identical seed", name)
		}
	}

	aAlbedo, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	cAlbedo, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(aAlbedo, cAlbedo) {
		t.Fatal("expected distinct albedo output for different seeds")
	}

	// Verify seamless wrap continuity across horizontal and vertical edges for all 3 styles.
	for _, style := range tcnfmStyles {
		maps, err := tcnfmSynthesize(tcnfmOptions{
			Style:  style,
			Width:  96,
			Height: 96,
			Repeat: 3,
			Wear:   0.35,
			Seed:   42,
		})
		if err != nil {
			t.Fatalf("tcnfmSynthesize(%s): %v", style, err)
		}
		if maps.report.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, maps.report.SeamlessEdgeDiff)
		}
		lrDiff := tcnfmMeanColDiff(maps.height, 0, 95)
		if lrDiff > 12.0 {
			t.Fatalf("style %s: horizontal height seam discontinuity edge=%.2f > 12.0", style, lrDiff)
		}
		tbDiff := tcnfmMeanRowDiff(maps.height, 0, 95)
		if tbDiff > 12.0 {
			t.Fatalf("style %s: vertical height seam discontinuity edge=%.2f > 12.0", style, tbDiff)
		}
	}
}

func TestTexAgedConcreteFormWearAndTintVariations(t *testing.T) {
	// Wear variation across all styles.
	for _, style := range tcnfmStyles {
		clean, err := tcnfmSynthesize(tcnfmOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.0,
			Seed:   55,
		})
		if err != nil {
			t.Fatalf("clean %s: %v", style, err)
		}
		worn, err := tcnfmSynthesize(tcnfmOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.95,
			Seed:   55,
		})
		if err != nil {
			t.Fatalf("worn %s: %v", style, err)
		}
		if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
			t.Fatalf("style %s: expected -wear 0.95 to differ from -wear 0.0 in albedo", style)
		}
		if bytes.Equal(clean.height.Pix, worn.height.Pix) {
			t.Fatalf("style %s: expected -wear 0.95 to differ from -wear 0.0 in height", style)
		}
		if worn.report.MeanRoughness <= clean.report.MeanRoughness {
			t.Fatalf("style %s: expected worn roughness (%.4f) > clean roughness (%.4f)",
				style, worn.report.MeanRoughness, clean.report.MeanRoughness)
		}
	}

	// Tint variation: warm terracotta vs cool slate blue.
	warm, err := tcnfmSynthesize(tcnfmOptions{
		Style:  "brutalist",
		Width:  48,
		Height: 48,
		Repeat: 2,
		Tint:   "#C86446",
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("warm tint: %v", err)
	}
	cool, err := tcnfmSynthesize(tcnfmOptions{
		Style:  "brutalist",
		Width:  48,
		Height: 48,
		Repeat: 2,
		Tint:   "#466EC8",
		Wear:   0.25,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("cool tint: %v", err)
	}

	warmR, _, warmB := tcnfmMeanRGB(warm.albedo)
	coolR, _, coolB := tcnfmMeanRGB(cool.albedo)
	if warmR <= warmB+20 {
		t.Fatalf("expected warm tint R (%.1f) > B (%.1f) + 20", warmR, warmB)
	}
	if coolB <= coolR+20 {
		t.Fatalf("expected cool tint B (%.1f) > R (%.1f) + 20", coolB, coolR)
	}
}

func TestTexAgedConcreteFormCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "agedconcrete", "-style", "board"},
		{"gen", "tex", "agedconcrete", "-style", "board", "extra-arg", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-style", "unknown", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-size", "8", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-size", "8192", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "board", "-tint", "#12345", "-o", outDir},
		{"gen", "tex", "agedconcrete", "-style", "ribbed", "-tint", "warm", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcnfmReadPNG(t *testing.T, path string) *image.NRGBA {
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
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func tcnfmMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tcnfmMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tcnfmMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sumR, sumG, sumB float64
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		sumR += float64(img.Pix[i+0])
		sumG += float64(img.Pix[i+1])
		sumB += float64(img.Pix[i+2])
	}
	inv := 1.0 / float64(n)
	return sumR * inv, sumG * inv, sumB * inv
}

// tagcnFormStyleOf maps kiln gen tex concreteform's former -style values to the gen tex agedconcrete values that draw them.
var tagcnFormStyleOf = map[string]string{"board": "board", "brutalist": "snap-tie", "ribbed": "ribbed"}
