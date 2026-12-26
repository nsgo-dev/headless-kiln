package texg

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

func TestTexGravelRoadCLIAllStylesAndPBRMaps(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tgrvrStyleNames))
	meanAOByStyle := make(map[string]float64, len(tgrvrStyleNames))

	for _, style := range tgrvrStyleNames {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "gravel_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "gravel",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "6",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tgrvrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 6 || doc.Seed != 101 || doc.Wear != 0.45 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.02 {
				t.Fatalf("style %s: contrastStdDev=%.4f unexpectedly flat", style, doc.ContrastStdDev)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style %s: meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanAOByStyle[style] = doc.MeanAO

			albedo := clikittest.ReadNRGBA(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo unexpected bounds: %v", albedo.Bounds())
			}

			normal := clikittest.ReadNRGBA(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal unexpected bounds: %v", normal.Bounds())
			}
			nonFlatNormals := 0
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, normal.Pix[i+2], i/4)
				}
				if normal.Pix[i] != 128 || normal.Pix[i+1] != 128 {
					nonFlatNormals++
				}
			}
			if nonFlatNormals < 64*64/4 {
				t.Fatalf("style %s: expected rich normal relief, only %d non-flat pixels", style, nonFlatNormals)
			}

			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := clikittest.ReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected bounds: %v", p, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}
		})
	}

	// Water-tumbled river pea pebbles should be noticeably smoother than crushed driveway limestone and railway ballast.
	if meanRoughByStyle["pea"] >= meanRoughByStyle["driveway"]-0.12 {
		t.Fatalf("expected pea roughness (%.4f) < driveway (%.4f) - 0.12", meanRoughByStyle["pea"], meanRoughByStyle["driveway"])
	}
	if meanRoughByStyle["pea"] >= meanRoughByStyle["rail-ballast"]-0.12 {
		t.Fatalf("expected pea roughness (%.4f) < ballast (%.4f) - 0.12", meanRoughByStyle["pea"], meanRoughByStyle["rail-ballast"])
	}
	// Coarse railway ballast with deep void gaps should have deeper occlusion than compacted driveway.
	if meanAOByStyle["rail-ballast"] >= meanAOByStyle["driveway"] {
		t.Fatalf("expected ballast meanAO (%.4f) < driveway meanAO (%.4f)", meanAOByStyle["rail-ballast"], meanAOByStyle["driveway"])
	}
}

func TestTexGravelRoadSeamlessTileability(t *testing.T) {
	for _, style := range tgrvrStyleNames {
		t.Run(style, func(t *testing.T) {
			maps, err := tgrvrSynthesize(tgrvrOptions{
				Style:  style,
				Width:  128,
				Height: 128,
				Repeat: 6,
				Wear:   0.4,
				Seed:   17,
			})
			if err != nil {
				t.Fatalf("tgrvrSynthesize(%s): %v", style, err)
			}

			// Edge-to-edge difference across wrapped seams must match interior adjacent-pixel differences.
			for _, tc := range []struct {
				name string
				img  *image.NRGBA
			}{
				{"albedo", maps.albedo},
				{"height", maps.height},
				{"roughness", maps.roughness},
				{"ao", maps.ao},
				{"normal", maps.normal},
			} {
				lrSeam := tgrvrMeanColDiff(tc.img, 0, 127)
				lrInterior := tgrvrMeanColDiff(tc.img, 63, 64)
				if lrSeam > lrInterior*1.85+6.0 {
					t.Fatalf("%s/%s horizontal seam discontinuity: edge=%.2f interior=%.2f", style, tc.name, lrSeam, lrInterior)
				}
				tbSeam := tgrvrMeanRowDiff(tc.img, 0, 127)
				tbInterior := tgrvrMeanRowDiff(tc.img, 63, 64)
				if tbSeam > tbInterior*1.85+6.0 {
					t.Fatalf("%s/%s vertical seam discontinuity: edge=%.2f interior=%.2f", style, tc.name, tbSeam, tbInterior)
				}
			}
		})
	}
}

func TestTexGravelRoadDeterminismTintAndOutputModes(t *testing.T) {
	opts := tgrvrOptions{
		Style:  "driveway",
		Width:  64,
		Height: 64,
		Repeat: 6,
		Wear:   0.4,
		Seed:   555,
	}
	m1, err := tgrvrSynthesize(opts)
	if err != nil {
		t.Fatalf("synthesize m1: %v", err)
	}
	m2, err := tgrvrSynthesize(opts)
	if err != nil {
		t.Fatalf("synthesize m2: %v", err)
	}
	if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) ||
		!bytes.Equal(m1.normal.Pix, m2.normal.Pix) ||
		!bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) ||
		!bytes.Equal(m1.ao.Pix, m2.ao.Pix) ||
		!bytes.Equal(m1.height.Pix, m2.height.Pix) {
		t.Fatal("expected byte-identical deterministic output for identical seed")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 556
	m3, err := tgrvrSynthesize(optsDiffSeed)
	if err != nil {
		t.Fatalf("synthesize m3: %v", err)
	}
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected distinct output for different seeds")
	}

	// Tint override should shift red channel significantly when tinted warm red-ochre.
	optsTint := opts
	optsTint.Tint = "#D94A38"
	mTint, err := tgrvrSynthesize(optsTint)
	if err != nil {
		t.Fatalf("synthesize tint: %v", err)
	}
	var sumR, sumB float64
	for i := 0; i < len(mTint.albedo.Pix); i += 4 {
		sumR += float64(mTint.albedo.Pix[i])
		sumB += float64(mTint.albedo.Pix[i+2])
	}
	if sumR <= sumB*1.35 {
		t.Fatalf("expected warm red tint to dominate R over B, got R=%.0f B=%.0f", sumR, sumB)
	}

	// Directory output mode and plain-text stdout.
	dir := t.TempDir()
	outDir := filepath.Join(dir, "ballast_maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "gravel",
		"-o", outDir,
		"-style", "rail-ballast",
		"-size", "32",
		"-repeat", "4",
		"-wear", "0.7",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=rail-ballast") || !strings.Contains(stdout.String(), "albedo.png") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngOut := filepath.Join(dir, "path.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "gravel",
		"-o", pngOut,
		"-style", "pea",
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "path.png")); err != nil {
		t.Fatalf("expected path.png: %v", err)
	}
}

func TestTexGravelRoadCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outPrefix := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "gravel"},
		{"gen", "tex", "gravel", "extra-arg", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "unknown", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-size", "8", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-size", "8192", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-repeat", "1", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-repeat", "128", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-wear", "-0.1", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-wear", "1.5", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-tint", "not-a-color", "-o", outPrefix},
		{"gen", "tex", "gravel", "-style", "driveway", "-tint", "#12345", "-o", outPrefix},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tgrvrMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		i0 := img.PixOffset(x0, y)
		i1 := img.PixOffset(x1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c]) - float64(img.Pix[i1+c]))
		}
	}
	return sum / float64(h*3)
}

func tgrvrMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		i0 := img.PixOffset(x, y0)
		i1 := img.PixOffset(x, y1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c]) - float64(img.Pix[i1+c]))
		}
	}
	return sum / float64(w*3)
}
