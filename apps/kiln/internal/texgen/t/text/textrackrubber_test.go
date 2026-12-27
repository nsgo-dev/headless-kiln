package text

import (
	"bytes"
	"encoding/json"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func TestTexTrackRubberCLIOperations(t *testing.T) {
	for _, style := range []string{"olympic", "blue", "gym-tiles"} {
		t.Run(style, func(t *testing.T) {
			kind := "trackrubber"
			if style == "gym-tiles" {
				kind = "rubbermat"
			}
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			if code := runTrackrubber([]string{
				"gen", "tex", kind,
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.3",
				"-seed", "17",
				"-json",
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen tex %s (%s) exit %d, stderr=%s stdout=%s", kind, style, code, stderr.String(), stdout.String())
			}

			var doc ttrkrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" ||
				doc.Style != style || doc.Size != 64 || doc.Repeat != 3 ||
				doc.Wear != 0.3 || doc.Seed != 17 || doc.OutDir != outDir {
				t.Fatalf("unexpected doc: %+v", doc)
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
				t.Fatalf("unexpected output paths: %+v", doc)
			}

			if doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 ||
				doc.MeanHeight <= 0 || doc.MeanRoughness <= 0 || doc.MeanAO <= 0 {
				t.Fatalf("expected positive PBR metrics, got %+v", doc)
			}

			albedo := clikittest.ReadNRGBA(t, doc.Albedo)
			if albedo.Bounds().Dx() != 64 || albedo.Bounds().Dy() != 64 {
				t.Fatalf("albedo unexpected size: %v", albedo.Bounds())
			}

			normal := clikittest.ReadNRGBA(t, doc.Normal)
			if normal.Bounds().Dx() != 64 || normal.Bounds().Dy() != 64 {
				t.Fatalf("normal unexpected size: %v", normal.Bounds())
			}
			for i := 0; i < len(normal.Pix); i += 4 {
				if normal.Pix[i+2] < 128 {
					t.Fatalf("expected positive tangent-space normal Z, got B=%d", normal.Pix[i+2])
				}
			}

			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := clikittest.ReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s unexpected size: %v", p, img.Bounds())
				}
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("%s expected grayscale pixel, got (%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
				}
			}
		})
	}

	// Verify plain-text stdout mode.
	textDir := filepath.Join(t.TempDir(), "textmode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "trackrubber",
		"-o", textDir,
		"-style", "blue",
		"-size", "32",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex trackrubber text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "style=blue") ||
		!strings.Contains(stdout.String(), "32x32") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexTrackRubberStyleCharacteristics(t *testing.T) {
	olympicMaps, err := ttrkrSynthesize(ttrkrOptions{
		Style:  "olympic",
		Width:  96,
		Height: 96,
		Repeat: 3,
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("olympic synthesize: %v", err)
	}
	blueMaps, err := ttrkrSynthesize(ttrkrOptions{
		Style:  "blue",
		Width:  96,
		Height: 96,
		Repeat: 3,
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("blue synthesize: %v", err)
	}
	gymMaps, err := ttrkrSynthesize(ttrkrOptions{
		Style:  "gym-tiles",
		Width:  96,
		Height: 96,
		Repeat: 3,
		Wear:   0.2,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("gym synthesize: %v", err)
	}

	oR, _, oB := ttrkrMeanRGB(olympicMaps.albedo)
	if oR <= oB+0.25 {
		t.Fatalf("expected olympic terracotta red-dominant albedo, got R=%.3f B=%.3f", oR, oB)
	}
	if olympicMaps.report.MeanRoughness < 0.72 {
		t.Fatalf("expected matte grippy olympic track roughness >= 0.72, got %.4f", olympicMaps.report.MeanRoughness)
	}

	bR, _, bB := ttrkrMeanRGB(blueMaps.albedo)
	if bB <= bR+0.25 {
		t.Fatalf("expected blue Mondo track blue-dominant albedo, got R=%.3f B=%.3f", bR, bB)
	}

	// Gym rubber floor should be darker and more satin than Olympic tartan track.
	if gymMaps.report.MeanLuminance >= olympicMaps.report.MeanLuminance-0.10 {
		t.Fatalf("expected dark gym rubber luma (%.4f) < olympic (%.4f) - 0.10",
			gymMaps.report.MeanLuminance, olympicMaps.report.MeanLuminance)
	}
	if gymMaps.report.MeanRoughness >= olympicMaps.report.MeanRoughness-0.15 {
		t.Fatalf("expected satin gym rubber roughness (%.4f) < olympic matte roughness (%.4f) - 0.15",
			gymMaps.report.MeanRoughness, olympicMaps.report.MeanRoughness)
	}

	// Verify gym floor contains bright EPDM speckles against dark charcoal rubber.
	speckleCount := 0
	for i := 0; i < len(gymMaps.albedo.Pix); i += 4 {
		r, g, b := gymMaps.albedo.Pix[i], gymMaps.albedo.Pix[i+1], gymMaps.albedo.Pix[i+2]
		if r > 120 || g > 120 || b > 120 {
			speckleCount++
		}
	}
	if speckleCount < 20 {
		t.Fatalf("expected scattered colored/white EPDM speckles in gym flooring, found only %d bright pixels", speckleCount)
	}
}

func TestTexTrackRubberDeterministicAndSeamless(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "a")
	dirB := filepath.Join(t.TempDir(), "b")
	dirC := filepath.Join(t.TempDir(), "c")

	for _, tc := range []struct {
		dir  string
		seed string
	}{
		{dirA, "99"},
		{dirB, "99"},
		{dirC, "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "trackrubber",
			"-o", tc.dir,
			"-style", "olympic",
			"-size", "64",
			"-repeat", "3",
			"-wear", "0.4",
			"-seed", tc.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s failed: %d stderr=%s", tc.seed, code, stderr.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		bA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A %s: %v", name, err)
		}
		bB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B %s: %v", name, err)
		}
		bC, err := os.ReadFile(filepath.Join(dirC, name))
		if err != nil {
			t.Fatalf("read C %s: %v", name, err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("expected deterministic byte-identical %s for same seed", name)
		}
		if bytes.Equal(bA, bC) {
			t.Fatalf("expected distinct %s for different seeds", name)
		}
	}

	// Verify seamless wrap continuity across opposite borders for all 3 styles.
	for _, style := range []string{"olympic", "blue", "gym-tiles"} {
		maps, err := ttrkrSynthesize(ttrkrOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 3,
			Wear:   0.3,
			Seed:   21,
		})
		if err != nil {
			t.Fatalf("synthesize %s: %v", style, err)
		}
		lrDiff := ttrkrMeanColDiff(maps.height, 0, 127)
		intLRDiff := ttrkrMeanInteriorColDiff(maps.height)
		if lrDiff > intLRDiff+6.0 {
			t.Fatalf("%s horizontal wrap discontinuity: edgeDiff=%.2f interiorDiff=%.2f", style, lrDiff, intLRDiff)
		}
		tbDiff := ttrkrMeanRowDiff(maps.height, 0, 127)
		intTBDiff := ttrkrMeanInteriorRowDiff(maps.height)
		if tbDiff > intTBDiff+6.0 {
			t.Fatalf("%s vertical wrap discontinuity: edgeDiff=%.2f interiorDiff=%.2f", style, tbDiff, intTBDiff)
		}
	}
}

func TestTexTrackRubberWearAndTintVariations(t *testing.T) {
	clean, err := ttrkrSynthesize(ttrkrOptions{
		Style:  "blue",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("clean synthesize: %v", err)
	}
	worn, err := ttrkrSynthesize(ttrkrOptions{
		Style:  "blue",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.95,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("worn synthesize: %v", err)
	}
	if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
		t.Fatalf("expected -wear 0.95 to visibly alter albedo relative to -wear 0.0")
	}
	if bytes.Equal(clean.roughness.Pix, worn.roughness.Pix) {
		t.Fatalf("expected -wear 0.95 to alter roughness relative to -wear 0.0")
	}

	// Custom green tint override on olympic track should shift albedo to green-dominant.
	tintedDir := filepath.Join(t.TempDir(), "tinted")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "trackrubber",
		"-o", tintedDir,
		"-style", "olympic",
		"-size", "64",
		"-tint", "#2E8B57",
		"-wear", "0.1",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("tinted run exit %d, stderr=%s", code, stderr.String())
	}
	var doc ttrkrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal tinted json: %v", err)
	}
	if doc.Tint != "#2E8B57" {
		t.Fatalf("expected tint #2E8B57 in JSON report, got %q", doc.Tint)
	}
	albedo := clikittest.ReadNRGBA(t, doc.Albedo)
	mR, mG, mB := ttrkrMeanRGB(albedo)
	if mG <= mR+0.10 || mG <= mB+0.05 {
		t.Fatalf("expected green-dominant tinted albedo for #2E8B57, got R=%.3f G=%.3f B=%.3f", mR, mG, mB)
	}
}

func TestTexTrackRubberCLIValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "invalid")
	cases := [][]string{
		{"gen", "tex", "trackrubber"},
		{"gen", "tex", "trackrubber", "extra-pos", "-o", outDir},
		{"gen", "tex", "trackrubber", "-style", "asphalt", "-o", outDir},
		{"gen", "tex", "trackrubber", "-size", "8", "-o", outDir},
		{"gen", "tex", "trackrubber", "-size", "8192", "-o", outDir},
		{"gen", "tex", "trackrubber", "-repeat", "0", "-o", outDir},
		{"gen", "tex", "trackrubber", "-repeat", "64", "-o", outDir},
		{"gen", "tex", "trackrubber", "-wear", "-0.1", "-o", outDir},
		{"gen", "tex", "trackrubber", "-wear", "1.5", "-o", outDir},
		{"gen", "tex", "trackrubber", "-tint", "not-hex", "-o", outDir},
		{"gen", "tex", "trackrubber", "-tint", "#12345", "-o", outDir},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func ttrkrMeanRGB(img *image.NRGBA) (r, g, b float64) {
	n := len(img.Pix) / 4
	if n == 0 {
		return 0, 0, 0
	}
	var sr, sg, sb float64
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i]) / 255.0
		sg += float64(img.Pix[i+1]) / 255.0
		sb += float64(img.Pix[i+2]) / 255.0
	}
	inv := 1.0 / float64(n)
	return sr * inv, sg * inv, sb * inv
}

func ttrkrMeanColDiff(img *image.NRGBA, x0, x1 int) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h; y++ {
		a := img.Pix[img.PixOffset(x0, y)]
		b := img.Pix[img.PixOffset(x1, y)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(h)
}

func ttrkrMeanRowDiff(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w; x++ {
		a := img.Pix[img.PixOffset(x, y0)]
		b := img.Pix[img.PixOffset(x, y1)]
		sum += math.Abs(float64(a) - float64(b))
	}
	return sum / float64(w)
}

func ttrkrMeanInteriorColDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	var sum float64
	for x := 0; x < w-1; x++ {
		sum += ttrkrMeanColDiff(img, x, x+1)
	}
	return sum / float64(w-1)
}

func ttrkrMeanInteriorRowDiff(img *image.NRGBA) float64 {
	h := img.Bounds().Dy()
	var sum float64
	for y := 0; y < h-1; y++ {
		sum += ttrkrMeanRowDiff(img, y, y+1)
	}
	return sum / float64(h-1)
}

// runTrackrubber runs the running tracks and the gym floor gen tex rubbermat takes from this package.
func runTrackrubber(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	gym := *TextrackrubberGym.Command
	gym.Name = "texrubbermat"
	return clikit.Run([]*clikit.Command{TextrackrubberCommand, &gym}, args, stdin, stdout, stderr)
}
