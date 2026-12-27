package texpl

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPlasterCrackAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	reports := make(map[string]tplscReport, len(tplscStyles))

	for _, style := range tplscStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "plaster_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "plaster",
				"-o", outDir,
				"-mode", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.55",
				"-seed", "23",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc tplscResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Size != 64 || doc.Style != style ||
				doc.Repeat != 3 || doc.Wear != 0.55 || doc.Seed != 23 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: implausible meanLuminance %.4f", style, doc.MeanLuminance)
			}
			if doc.ContrastStdDev <= 0.01 {
				t.Fatalf("style %s: unexpectedly flat contrast %.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanHeight <= 0.05 || doc.MeanRoughness <= 0.1 || doc.MeanAO <= 0.1 {
				t.Fatalf("style %s: implausible PBR stats: %+v", style, doc)
			}

			expectedFiles := map[string]string{
				"albedo.png":    doc.Albedo,
				"normal.png":    doc.Normal,
				"roughness.png": doc.Roughness,
				"ao.png":        doc.AO,
				"height.png":    doc.Height,
			}
			for base, gotPath := range expectedFiles {
				wantPath := filepath.Join(outDir, base)
				if gotPath != wantPath {
					t.Fatalf("style %s: %s path=%q, want %q", style, base, gotPath, wantPath)
				}
				img := clikittest.ReadNRGBA(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v, want 64x64", style, base, img.Bounds())
				}
				switch base {
				case "normal.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("style %s: expected positive normal Z, got B=%d", style, img.Pix[i+2])
						}
					}
				case "roughness.png", "ao.png", "height.png":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("style %s: %s expected grayscale, got (%d,%d,%d)", style, base, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}

			reports[style] = doc.tplscReport
		})
	}

	// Physical style differentiation:
	// Exposed lath cavities should lower mean height compared to intact aged plaster.
	if reports["exposed-lath"].MeanHeight >= reports["cracked"].MeanHeight-0.08 {
		t.Fatalf("expected exposed-lath meanHeight (%.4f) < cracked (%.4f) - 0.08",
			reports["exposed-lath"].MeanHeight, reports["cracked"].MeanHeight)
	}
	// Damp seepage streaks should reduce mean roughness compared to chalky aged lime plaster.
	if reports["damp"].MeanRoughness >= reports["cracked"].MeanRoughness-0.04 {
		t.Fatalf("expected damp meanRoughness (%.4f) < cracked (%.4f) - 0.04",
			reports["damp"].MeanRoughness, reports["cracked"].MeanRoughness)
	}
	// Aged ivory plaster should be brighter on average than dark mold-stained cellar plaster.
	if reports["cracked"].MeanLuminance <= reports["damp"].MeanLuminance+0.10 {
		t.Fatalf("expected cracked meanLuminance (%.4f) > damp (%.4f) + 0.10",
			reports["cracked"].MeanLuminance, reports["damp"].MeanLuminance)
	}

	// Verify human-readable text output mode.
	textDir := filepath.Join(dir, "text_out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "plaster",
		"-o", textDir,
		"-mode", "exposed-lath",
		"-size", "32",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "mode=exposed-lath") ||
		!strings.Contains(stdout.String(), "32x32") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexPlasterCrackDeterministicAndSeamless(t *testing.T) {
	dir := t.TempDir()
	dirA := filepath.Join(dir, "a")
	dirB := filepath.Join(dir, "b")
	dirC := filepath.Join(dir, "c")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "42"},
		{dirB, "42"},
		{dirC, "43"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "plaster",
			"-o", tc.out,
			"-mode", "exposed-lath",
			"-size", "64",
			"-repeat", "2",
			"-wear", "0.5",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("seed=%s failed: exit=%d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		bC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("%s not deterministic for identical seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("%s did not vary with different seed", name)
		}
	}

	// Verify seamless wrap continuity across left/right and top/bottom borders for all styles.
	for _, style := range tplscStyles {
		maps, err := tplscSynthesize(tplscOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.5,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("tplscSynthesize(%s): %v", style, err)
		}
		lrDiff := tplscMeanColDiff(maps.heightImg, 0, 63)
		inLR := tplscMeanColDiff(maps.heightImg, 0, 1)
		if math.Abs(lrDiff-inLR) > 8.0 {
			t.Fatalf("style %s horizontal seam mismatch: edge=%.2f interior=%.2f", style, lrDiff, inLR)
		}
		tbDiff := tplscMeanRowDiff(maps.heightImg, 0, 63)
		inTB := tplscMeanRowDiff(maps.heightImg, 0, 1)
		if math.Abs(tbDiff-inTB) > 8.0 {
			t.Fatalf("style %s vertical seam mismatch: edge=%.2f interior=%.2f", style, tbDiff, inTB)
		}
	}
}

func TestTexPlasterCrackWearAndTintVariations(t *testing.T) {
	for _, style := range tplscStyles {
		lowWear, err := tplscSynthesize(tplscOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.1,
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("lowWear(%s): %v", style, err)
		}
		highWear, err := tplscSynthesize(tplscOptions{
			Style:  style,
			Width:  64,
			Height: 64,
			Repeat: 3,
			Wear:   0.9,
			Seed:   9,
		})
		if err != nil {
			t.Fatalf("highWear(%s): %v", style, err)
		}
		if highWear.report.DamageFraction <= lowWear.report.DamageFraction+0.05 {
			t.Fatalf("style %s: expected high wear damageFraction (%.4f) > low wear (%.4f) + 0.05",
				style, highWear.report.DamageFraction, lowWear.report.DamageFraction)
		}
	}

	// Verify -tint shifts plaster albedo strongly toward the requested hex color.
	tinted, err := tplscSynthesize(tplscOptions{
		Style:  "cracked",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Tint:   "#4477BB",
		Wear:   0.25,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("tinted synthesize: %v", err)
	}
	var sumR, sumB float64
	for i := 0; i < len(tinted.albedo.Pix); i += 4 {
		sumR += float64(tinted.albedo.Pix[i])
		sumB += float64(tinted.albedo.Pix[i+2])
	}
	if sumB <= sumR*1.25 {
		t.Fatalf("expected blue tint #4477BB to make B dominate R: R=%.0f B=%.0f", sumR, sumB)
	}
}

func TestTexPlasterCrackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "plaster", "-mode", "cracked"},
		{"gen", "tex", "plaster", "-mode", "cracked", "extra-arg", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "unknown", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-size", "8", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-size", "8192", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-repeat", "32", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-tint", "not-a-color", "-o", outDir},
		{"gen", "tex", "plaster", "-mode", "cracked", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Usage error with -json still emits a valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "plaster", "-mode", "bogus", "-o", outDir, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("invalid style json exit=%d, want %d; stderr=%s", code, ExitUsage, stderr.String())
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}

func tplscMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func tplscMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}
