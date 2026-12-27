package texpa

import (
	"bytes"
	"encoding/json"
	"flag"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestTexPaperWallAllStylesAndFiveMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tpprwReport, len(tpprwStyles))

	for _, style := range tpprwStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := runPaperwall([]string{
				"gen", "tex", "paperwall",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.4",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want=%d stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tpprwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal json: %v\nraw=%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("style %s: unexpected envelope: %+v", style, doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Wear != 0.4 || doc.Seed != 101 || doc.OutDir != outDir {
				t.Fatalf("style %s: unexpected report fields: %+v", style, doc.tpprwReport)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.99 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.005 {
				t.Fatalf("style %s: unexpectedly flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanRoughness <= 0.1 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			expectedPaths := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for name, gotPath := range expectedPaths {
				wantPath := filepath.Join(outDir, name)
				if gotPath != wantPath {
					t.Fatalf("style %s: %s path=%q want %q", style, name, gotPath, wantPath)
				}
				img := tpprwReadTestPNG(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v want 64x64", style, name, img.Bounds())
				}
				if name == "normal.png" {
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: normal map has inverted Z=%d at pixel %d", style, img.Pix[i+2], i/4)
						}
					}
				}
				if name == "roughness.png" || name == "ao.png" || name == "height.png" {
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s: %s non-grayscale pixel (%d,%d,%d)", style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.tpprwReport
		})
	}

	// Handmade cream washi should be noticeably brighter and more matte than sage-and-gold Victorian wallpaper.
	if reports["shoji-washi"].MeanLuminance <= reports["victorian"].MeanLuminance+0.20 {
		t.Fatalf("expected washi luminance (%.4f) > victorian (%.4f) + 0.20",
			reports["shoji-washi"].MeanLuminance, reports["victorian"].MeanLuminance)
	}
	if reports["shoji-washi"].MeanRoughness <= reports["victorian"].MeanRoughness+0.05 {
		t.Fatalf("expected washi roughness (%.4f) > victorian (%.4f) + 0.05",
			reports["shoji-washi"].MeanRoughness, reports["victorian"].MeanRoughness)
	}
	// Peeling manor wallpaper should have lower mean AO than airy washi due to curling lips & seams.
	if reports["peeling"].MeanAO >= reports["shoji-washi"].MeanAO {
		t.Fatalf("expected peeling meanAO (%.4f) < washi meanAO (%.4f)",
			reports["peeling"].MeanAO, reports["shoji-washi"].MeanAO)
	}
}

func TestTexPaperWallTextOutput(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "text_out")
	var stdout, stderr bytes.Buffer
	code := runPaperwall([]string{
		"gen", "tex", "paperwall",
		"-o", outDir,
		"-style", "shoji-washi",
		"-size", "32",
		"-repeat", "2",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outDir) || !strings.Contains(out, "style=shoji-washi") || !strings.Contains(out, "32x32") {
		t.Fatalf("unexpected text output: %q", out)
	}
}

func TestTexPaperWallDeterminismAndSeamlessness(t *testing.T) {
	for _, style := range tpprwStyles {
		t.Run(style, func(t *testing.T) {
			opts := tpprwOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: 3,
				Wear:   0.45,
				Seed:   55,
			}
			m1, err := tpprwSynthesize(opts)
			if err != nil {
				t.Fatalf("synthesize m1: %v", err)
			}
			m2, err := tpprwSynthesize(opts)
			if err != nil {
				t.Fatalf("synthesize m2: %v", err)
			}
			if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) ||
				!bytes.Equal(m1.normal.Pix, m2.normal.Pix) ||
				!bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) ||
				!bytes.Equal(m1.ao.Pix, m2.ao.Pix) ||
				!bytes.Equal(m1.height.Pix, m2.height.Pix) {
				t.Fatalf("style %s: maps are not byte-identical for identical seed", style)
			}

			optsDiff := opts
			optsDiff.Seed = 56
			m3, err := tpprwSynthesize(optsDiff)
			if err != nil {
				t.Fatalf("synthesize m3: %v", err)
			}
			if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
				t.Fatalf("style %s: expected different seed to change albedo", style)
			}

			// Verify seamless horizontal and vertical wrap continuity on height and albedo.
			if m1.report.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f exceeds 0.12", style, m1.report.SeamlessEdgeDiff)
			}
			lrEdge := tpprwMeanColDiff(m1.height, 0, 63)
			lrInt := tpprwMeanColDiff(m1.height, 16, 17)
			if math.Abs(lrEdge-lrInt) > 25.0 {
				t.Fatalf("style %s: horizontal height seam discontinuity edge=%.2f interior=%.2f", style, lrEdge, lrInt)
			}
			tbEdge := tpprwMeanRowDiff(m1.height, 0, 63)
			tbInt := tpprwMeanRowDiff(m1.height, 16, 17)
			if math.Abs(tbEdge-tbInt) > 25.0 {
				t.Fatalf("style %s: vertical height seam discontinuity edge=%.2f interior=%.2f", style, tbEdge, tbInt)
			}
		})
	}
}

func TestTexPaperWallWearAndTintVariations(t *testing.T) {
	// Wear variation on peeling: higher wear should expose more rough recessed plaster.
	cleanPeel, err := tpprwSynthesize(tpprwOptions{
		Style:  "peeling",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("clean peeling: %v", err)
	}
	heavyPeel, err := tpprwSynthesize(tpprwOptions{
		Style:  "peeling",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   1.0,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("heavy peeling: %v", err)
	}
	if bytes.Equal(cleanPeel.albedo.Pix, heavyPeel.albedo.Pix) {
		t.Fatal("expected wear=0 and wear=1 peeling albedos to differ")
	}
	if heavyPeel.report.MeanHeight >= cleanPeel.report.MeanHeight {
		t.Fatalf("expected heavy peeling meanHeight (%.4f) < clean (%.4f) as more plaster is exposed",
			heavyPeel.report.MeanHeight, cleanPeel.report.MeanHeight)
	}

	// Tint variation on victorian: strong crimson tint should push R channel clearly above G and B.
	crimson, err := tpprwSynthesize(tpprwOptions{
		Style:  "victorian",
		Width:  48,
		Height: 48,
		Repeat: 3,
		Tint:   "#A82030",
		Wear:   0.1,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("crimson victorian: %v", err)
	}
	var sumR, sumG, sumB float64
	for i := 0; i < len(crimson.albedo.Pix); i += 4 {
		sumR += float64(crimson.albedo.Pix[i])
		sumG += float64(crimson.albedo.Pix[i+1])
		sumB += float64(crimson.albedo.Pix[i+2])
	}
	if sumR <= sumG*1.4 || sumR <= sumB*1.4 {
		t.Fatalf("expected crimson -tint to dominate R channel, got R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
	}
}

func TestTexPaperWallCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")

	cases := [][]string{
		{"gen", "tex", "paperwall"},
		{"gen", "tex", "paperwall", "extra-arg", "-o", outDir},
		{"gen", "tex", "paperwall", "-o", outDir, "-style", "unknown"},
		{"gen", "tex", "paperwall", "-o", outDir, "-size", "8"},
		{"gen", "tex", "paperwall", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "paperwall", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "paperwall", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "paperwall", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "paperwall", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "paperwall", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "paperwall", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := runPaperwall(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("runPaperwall(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -h works as help and exits 0.
	var stdout, stderr bytes.Buffer
	if code := runPaperwall([]string{"gen", "tex", "paperwall", "-h"}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex paperwall -h exit=%d want ExitOK; stderr=%s", code, stderr.String())
	}
}

func tpprwReadTestPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	raw, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if nrgba, ok := raw.(*image.NRGBA); ok {
		return nrgba
	}
	b := raw.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, raw.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func tpprwMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(x0, y)
		c1 := img.NRGBAAt(x1, y)
		sum += math.Abs(float64(c0.R) - float64(c1.R))
	}
	return sum / float64(h)
}

func tpprwMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, y0)
		c1 := img.NRGBAAt(x, y1)
		sum += math.Abs(float64(c0.R) - float64(c1.R))
	}
	return sum / float64(w)
}

var tpprwStyles = []string{"victorian", "peeling", "shoji-washi"}

// runPaperwall runs the wallpapers and the washi as one generator, kiln gen tex paperwall, which is what they were.
func runPaperwall(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return clikit.Run([]*clikit.Command{{Name: "texpaperwall", Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return tpprwDefine(a, fs, "paperwall", "style", tpprwStyles...)
	}}}, args, stdin, stdout, stderr)
}
