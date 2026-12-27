package texsa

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

func TestTexSandDunesCLIAllStylesAndPhysicalContrast(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tsndnsReport, len(tsndnsStyles))

	for _, style := range tsndnsStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "dunes_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "sand",
				"-o", outDir,
				"-mode", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.45",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tsndnsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Wear != 0.45 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: unexpectedly flat contrastStdDev=%.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanHeight <= 0.1 || doc.MeanHeight >= 0.9 {
				t.Fatalf("style %s: meanHeight=%.4f out of range", style, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.4 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of range", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}

			expectedPaths := map[string]string{
				"albedo":    filepath.Join(outDir, "albedo.png"),
				"normal":    filepath.Join(outDir, "normal.png"),
				"roughness": filepath.Join(outDir, "roughness.png"),
				"ao":        filepath.Join(outDir, "ao.png"),
				"height":    filepath.Join(outDir, "height.png"),
			}
			if doc.Maps.Albedo != expectedPaths["albedo"] ||
				doc.Maps.Normal != expectedPaths["normal"] ||
				doc.Maps.Roughness != expectedPaths["roughness"] ||
				doc.Maps.AO != expectedPaths["ao"] ||
				doc.Maps.Height != expectedPaths["height"] {
				t.Fatalf("unexpected map paths: %+v", doc.Maps)
			}

			albedo := clikittest.ReadNRGBA(t, doc.Maps.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo bounds=%v, want 64x64", albedo.Bounds())
			}

			normal := clikittest.ReadNRGBA(t, doc.Maps.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal bounds=%v, want 64x64", normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: expected positive tangent-space normal Z, got B=%d", style, normal.Pix[i+2])
				}
			}

			for _, p := range []string{doc.Maps.Roughness, doc.Maps.AO, doc.Maps.Height} {
				img := clikittest.ReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds=%v, want 64x64", p, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}

			reports[style] = doc.tsndnsReport
		})
	}

	// Physical roughness ordering: dry powdery mars > golden sahara > wet-trough shore.
	if reports["mars"].MeanRoughness <= reports["sahara"].MeanRoughness+0.08 {
		t.Fatalf("expected mars roughness (%.4f) > sahara (%.4f) + 0.08",
			reports["mars"].MeanRoughness, reports["sahara"].MeanRoughness)
	}
	if reports["sahara"].MeanRoughness <= reports["shore"].MeanRoughness+0.15 {
		t.Fatalf("expected sahara roughness (%.4f) > shore (%.4f) + 0.15",
			reports["sahara"].MeanRoughness, reports["shore"].MeanRoughness)
	}

	// Text mode verification.
	textDir := filepath.Join(dir, "text_mode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "sand",
		"-o", textDir,
		"-mode", "sahara",
		"-size", "32",
		"-repeat", "3",
		"-seed", "7",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "mode=sahara") ||
		!strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexSandDunesDeterministicAndSeamless(t *testing.T) {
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
			"gen", "tex", "sand",
			"-o", tc.outDir,
			"-mode", "mars",
			"-size", "64",
			"-repeat", "4",
			"-wear", "0.6",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bytesA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bytesB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bytesC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("%s: expected deterministic byte-identical output for same seed", name)
		}
		if bytes.Equal(bytesA, bytesC) {
			t.Fatalf("%s: expected distinct output for different seeds", name)
		}
	}

	// Verify seamless periodicity across left/right and top/bottom boundaries for all styles.
	for _, style := range tsndnsStyles {
		maps := tsndnsSynthesize(tsndnsOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Wear:   0.4,
			Seed:   19,
		})
		lrDiff := tsndnsMeanColDiff(maps.height, 0, 127)
		interiorLR := tsndnsMeanColDiff(maps.height, 0, 1)
		if math.Abs(lrDiff-interiorLR) > 6.0 {
			t.Fatalf("style %s: horizontal wrap discontinuity edgeDiff=%.2f interiorDiff=%.2f", style, lrDiff, interiorLR)
		}
		tbDiff := tsndnsMeanRowDiff(maps.height, 0, 127)
		interiorTB := tsndnsMeanRowDiff(maps.height, 0, 1)
		if math.Abs(tbDiff-interiorTB) > 6.0 {
			t.Fatalf("style %s: vertical wrap discontinuity edgeDiff=%.2f interiorDiff=%.2f", style, tbDiff, interiorTB)
		}
		if maps.report.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, maps.report.SeamlessEdgeDiff)
		}
		normalSeam := tsndnsSeamlessEdgeDiff(maps.normal)
		if normalSeam > 0.14 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, normalSeam)
		}
	}
}

func TestTexSandDunesWearAndTintVariations(t *testing.T) {
	dir := t.TempDir()

	// Verify -wear changes surface features measurably.
	lowWear := tsndnsSynthesize(tsndnsOptions{Style: "mars", Width: 64, Height: 64, Repeat: 4, Wear: 0.0, Seed: 42})
	highWear := tsndnsSynthesize(tsndnsOptions{Style: "mars", Width: 64, Height: 64, Repeat: 4, Wear: 1.0, Seed: 42})
	if bytes.Equal(lowWear.albedo.Pix, highWear.albedo.Pix) {
		t.Fatal("expected -wear 0.0 and 1.0 to produce different albedo maps")
	}
	if bytes.Equal(lowWear.height.Pix, highWear.height.Pix) {
		t.Fatal("expected -wear 0.0 and 1.0 to produce different height maps")
	}
	if highWear.report.MeanAO >= lowWear.report.MeanAO {
		t.Fatalf("expected higher wear to deepen trough/gravel AO: highWear=%.4f lowWear=%.4f",
			highWear.report.MeanAO, lowWear.report.MeanAO)
	}

	// Verify -tint shifts the color palette toward the requested hex color.
	outTint := filepath.Join(dir, "tinted")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "sand",
		"-o", outTint,
		"-mode", "sahara",
		"-size", "48",
		"-repeat", "4",
		"-tint", "#3B7DD8",
		"-seed", "42",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tinted run exit=%d stderr=%s", code, stderr.String())
	}
	var doc tsndnsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Tint != "#3B7DD8" {
		t.Fatalf("expected normalized tint #3B7DD8, got %q", doc.Tint)
	}
	tintedImg := clikittest.ReadNRGBA(t, doc.Maps.Albedo)
	var sumR, sumB float64
	for i := 0; i < len(tintedImg.Pix); i += 4 {
		sumR += float64(tintedImg.Pix[i])
		sumB += float64(tintedImg.Pix[i+2])
	}
	if sumB <= sumR*1.2 {
		t.Fatalf("expected blue hex tint #3B7DD8 to dominate B over R, got R=%.0f B=%.0f", sumR, sumB)
	}
}

func TestTexSandDunesCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "sand", "-mode", "sahara"},
		{"gen", "tex", "sand", "-mode", "sahara", "extra-arg", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "unknown", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-size", "8", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-size", "8192", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "sand", "-mode", "sahara", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tsndnsMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tsndnsMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}
