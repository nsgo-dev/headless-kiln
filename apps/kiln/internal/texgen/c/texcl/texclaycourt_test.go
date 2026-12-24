package texcl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexClayCourtAllStylesAndFiveMaps(t *testing.T) {
	dir := t.TempDir()

	for _, style := range tclycValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "claycourt",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.35",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tclycResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 42 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness < 0.70 || doc.MeanRoughness > 0.98 {
				t.Fatalf("style %s: implausible matte meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO < 0.45 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}

			albedo := clikittest.ReadNRGBA(t, doc.Albedo)
			normal := clikittest.ReadNRGBA(t, doc.Normal)
			rough := clikittest.ReadNRGBA(t, doc.Roughness)
			ao := clikittest.ReadNRGBA(t, doc.AO)
			height := clikittest.ReadNRGBA(t, doc.Height)

			for name, img := range map[string]*image.NRGBA{
				"albedo":    albedo,
				"normal":    normal,
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", name, img.Bounds())
				}
			}

			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected positive tangent-space normal Z, got B=%d", style, normal.Pix[i+2])
				}
			}
			for name, img := range map[string]*image.NRGBA{
				"roughness": rough,
				"ao":        ao,
				"height":    height,
			} {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			meanR, meanG, meanB := tclycMeanRGB(albedo)
			switch style {
			case "redclay":
				if meanR <= meanG*1.25 || meanG <= meanB*1.15 {
					t.Fatalf("redclay expected terracotta R>G>B, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanB)
				}
				// Verify crisp white baseline stripe along the center row (v = 0.5).
				centerLuma := tclycRowMeanLuminance(albedo, 32)
				offLineLuma := tclycRowMeanLuminance(albedo, 8)
				if centerLuma <= offLineLuma+40.0 {
					t.Fatalf("redclay expected bright white baseline stripe at center row: center=%.1f offLine=%.1f", centerLuma, offLineLuma)
				}
			case "greenclay":
				if meanG < meanR || meanG < meanB {
					t.Fatalf("greenclay expected slate-green G>=R,B, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanB)
				}
			case "infield":
				if meanR <= meanG*1.1 || meanG <= meanB*1.1 {
					t.Fatalf("infield expected ochre-brown R>G>B, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanB)
				}
			}
		})
	}

	// Verify non-JSON text output mode as well.
	textDir := filepath.Join(dir, "text_infield")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "claycourt",
		"-o", textDir,
		"-style", "infield",
		"-size", "32",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) || !strings.Contains(stdout.String(), "style=infield") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexClayCourtDeterminismAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "claycourt",
			"-o", tc.out,
			"-style", "redclay",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.45",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s A: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s B: %v", name, err)
		}
		bC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s C: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s is not byte-identical for identical seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s did not change with different seed", name)
		}
	}

	// Verify seamless wrap continuity across horizontal and vertical borders for all styles:
	// the wrap-around boundary diff must not exceed the interior adjacent pixel diff distribution.
	for _, style := range tclycValidStyles {
		m := tclycSynthesize(tclycOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.4,
			Seed:   17,
		})
		lrEdge := tclycMeanColDiff(m.height, 0, 63)
		lrMaxInner := tclycMaxInteriorColDiff(m.height)
		if lrEdge > lrMaxInner+3.0 {
			t.Fatalf("style %s: horizontal height seam too large: edge=%.2f maxInner=%.2f", style, lrEdge, lrMaxInner)
		}
		tbEdge := tclycMeanRowDiff(m.height, 0, 63)
		tbMaxInner := tclycMaxInteriorRowDiff(m.height)
		if tbEdge > tbMaxInner+3.0 {
			t.Fatalf("style %s: vertical height seam too large: edge=%.2f maxInner=%.2f", style, tbEdge, tbMaxInner)
		}
	}
}

func TestTexClayCourtWearAndTintVariations(t *testing.T) {
	lowWear := tclycSynthesize(tclycOptions{
		Style:  "redclay",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   42,
	})
	highWear := tclycSynthesize(tclycOptions{
		Style:  "redclay",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   42,
	})
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatal("expected -wear 0.0 and -wear 0.95 to produce distinct albedo maps")
	}
	if bytes.Equal(lowWear.height.Pix, highWear.height.Pix) {
		t.Fatal("expected -wear 0.0 and -wear 0.95 to produce distinct height maps")
	}

	dir := t.TempDir()
	tintDir := filepath.Join(dir, "tinted")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "claycourt",
		"-o", tintDir,
		"-style", "greenclay",
		"-size", "48",
		"-tint", "#3366AA",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tinted run failed: exit=%d stderr=%s", code, stderr.String())
	}
	var doc tclycResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal tinted json: %v", err)
	}
	if doc.Tint != "#3366AA" {
		t.Fatalf("expected canonical tint #3366AA, got %q", doc.Tint)
	}
	albedo := clikittest.ReadNRGBA(t, doc.Albedo)
	meanR, meanG, meanB := tclycMeanRGB(albedo)
	if meanB <= meanR*1.3 || meanB <= meanG*1.1 {
		t.Fatalf("expected blue tint #3366AA to dominate B channel, got R=%.1f G=%.1f B=%.1f", meanR, meanG, meanB)
	}
}

func TestTexClayCourtCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "claycourt"},
		{"gen", "tex", "claycourt", "extra", "-o", outDir},
		{"gen", "tex", "claycourt", "-o", outDir, "-style", "hardcourt"},
		{"gen", "tex", "claycourt", "-o", outDir, "-size", "8"},
		{"gen", "tex", "claycourt", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "claycourt", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "claycourt", "-o", outDir, "-repeat", "32"},
		{"gen", "tex", "claycourt", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "claycourt", "-o", outDir, "-wear", "1.2"},
		{"gen", "tex", "claycourt", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "claycourt", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit=%d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tclycMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sr, sg, sb float64
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i])
		sg += float64(img.Pix[i+1])
		sb += float64(img.Pix[i+2])
	}
	return sr / n, sg / n, sb / n
}

func tclycRowMeanLuminance(img *image.NRGBA, y int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		off := img.PixOffset(x, y)
		sum += 0.2126*float64(img.Pix[off]) + 0.7152*float64(img.Pix[off+1]) + 0.0722*float64(img.Pix[off+2])
	}
	return sum / float64(w)
}

func tclycMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tclycMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func tclycMaxInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var best float64
	for x := 0; x < w-1; x++ {
		if d := tclycMeanColDiff(img, x, x+1); d > best {
			best = d
		}
	}
	return best
}

func tclycMaxInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var best float64
	for y := 0; y < h-1; y++ {
		if d := tclycMeanRowDiff(img, y, y+1); d > best {
			best = d
		}
	}
	return best
}
