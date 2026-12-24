package texg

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

func TestTexGoldLeafCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanRough := make(map[string]float64, len(tgldlStyles))
	meanLuma := make(map[string]float64, len(tgldlStyles))

	for _, style := range tgldlStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "goldleaf",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-wear", "0.35",
				"-seed", "77",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tgldlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.OutDir != outDir || doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Seed != 77 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.MeanLuminance <= 0.1 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style %s: implausible meanLuminance=%.4f", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness >= 0.95 {
				t.Fatalf("style %s: implausible meanRoughness=%.4f", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: implausible meanAO=%.4f", style, doc.MeanAO)
			}

			meanRough[style] = doc.MeanRoughness
			meanLuma[style] = doc.MeanLuminance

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
				t.Fatalf("unexpected map paths: %+v", doc)
			}

			for name, p := range expectedPaths {
				img := tgldlReadPNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s (%s) bounds=%v want 64x64", style, name, img.Bounds())
				}
				switch name {
				case "normal":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i+2] < 128 {
							t.Fatalf("%s normal map has non-positive Z channel B=%d", style, img.Pix[i+2])
						}
					}
				case "roughness", "ao", "height":
					for i := 0; i < len(img.Pix); i += 4 {
						if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
							t.Fatalf("%s %s map expected grayscale, got (%d,%d,%d)", style, name, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
						}
					}
				}
			}
		})
	}

	// Antique gilt exposes matte Armenian bole clay and craquelure oxidation, so it should
	// be rougher and darker than burnished baroque 24k gold leaf.
	if meanRough["antique"] <= meanRough["baroque"]+0.12 {
		t.Fatalf("expected antique roughness (%.4f) > baroque (%.4f) + 0.12", meanRough["antique"], meanRough["baroque"])
	}
	if meanLuma["baroque"] <= meanLuma["antique"]+0.08 {
		t.Fatalf("expected baroque luminance (%.4f) > antique (%.4f) + 0.08", meanLuma["baroque"], meanLuma["antique"])
	}

	// Verify human-readable text output mode.
	textOut := filepath.Join(dir, "text_mode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "goldleaf",
		"-o", textOut,
		"-style", "hammered",
		"-size", "32",
	}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOut) || !strings.Contains(stdout.String(), "style=hammered") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexGoldLeafSeamlessAndDeterministic(t *testing.T) {
	for _, style := range tgldlStyles {
		opts := tgldlOptions{
			Style:  style,
			Width:  96,
			Height: 96,
			Repeat: 3,
			Wear:   0.35,
			Seed:   123,
		}
		m1, err := tgldlSynthesize(opts)
		if err != nil {
			t.Fatalf("tgldlSynthesize(%s) #1: %v", style, err)
		}
		m2, err := tgldlSynthesize(opts)
		if err != nil {
			t.Fatalf("tgldlSynthesize(%s) #2: %v", style, err)
		}

		if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
			!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
			!bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) ||
			!bytes.Equal(m1.AO.Pix, m2.AO.Pix) ||
			!bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
			t.Fatalf("style %s: maps are not deterministic for identical seed", style)
		}

		optsDiff := opts
		optsDiff.Seed = 124
		m3, err := tgldlSynthesize(optsDiff)
		if err != nil {
			t.Fatalf("tgldlSynthesize(%s) diff seed: %v", style, err)
		}
		if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
			t.Fatalf("style %s: expected different seed to produce distinct albedo", style)
		}

		// Seamless wrap continuity on albedo, height, and normal maps:
		// boundary 1-pixel difference must match interior 1-pixel difference.
		if m1.SeamlessEdgeDiff > 0.08 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f exceeds 0.08", style, m1.SeamlessEdgeDiff)
		}
		for _, chk := range []struct {
			name string
			img  *image.NRGBA
		}{
			{"albedo", m1.Albedo},
			{"height", m1.Height},
			{"normal", m1.Normal},
		} {
			edgeDiff := tgldlSeamlessEdgeDiff(chk.img)
			interiorDiff := tgldlInteriorStepDiff(chk.img)
			if math.Abs(edgeDiff-interiorDiff) > 0.025 {
				t.Fatalf("style %s %s: wrap seam discontinuity edgeDiff=%.4f vs interiorDiff=%.4f", style, chk.name, edgeDiff, interiorDiff)
			}
		}
	}
}

func TestTexGoldLeafWearAndTintVariations(t *testing.T) {
	// Wear variation on antique style: higher wear should increase roughness and lower luminance.
	lowWear, err := tgldlSynthesize(tgldlOptions{
		Style:  "antique",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.05,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("low wear synthesize: %v", err)
	}
	highWear, err := tgldlSynthesize(tgldlOptions{
		Style:  "antique",
		Width:  64,
		Height: 64,
		Repeat: 3,
		Wear:   0.90,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("high wear synthesize: %v", err)
	}
	if highWear.MeanRoughness <= lowWear.MeanRoughness+0.12 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear (%.4f) + 0.12", highWear.MeanRoughness, lowWear.MeanRoughness)
	}
	if highWear.MeanLuminance >= lowWear.MeanLuminance-0.05 {
		t.Fatalf("expected high wear luminance (%.4f) < low wear (%.4f) - 0.05", highWear.MeanLuminance, lowWear.MeanLuminance)
	}

	// Tint variation on baroque style: rose-copper vs cool silver-blue tint.
	rose, err := tgldlSynthesize(tgldlOptions{
		Style:  "baroque",
		Width:  48,
		Height: 48,
		Repeat: 3,
		Tint:   "#E88A7A",
		Wear:   0.1,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("rose tint synthesize: %v", err)
	}
	cool, err := tgldlSynthesize(tgldlOptions{
		Style:  "baroque",
		Width:  48,
		Height: 48,
		Repeat: 3,
		Tint:   "#7AB8E8",
		Wear:   0.1,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("cool tint synthesize: %v", err)
	}
	rRose, _, bRose := tgldlMeanRGB(rose.Albedo)
	rCool, _, bCool := tgldlMeanRGB(cool.Albedo)
	if rRose <= bRose+0.15 {
		t.Fatalf("expected rose tint R (%.3f) > B (%.3f) + 0.15", rRose, bRose)
	}
	if bCool <= rCool+0.15 {
		t.Fatalf("expected cool tint B (%.3f) > R (%.3f) + 0.15", bCool, rCool)
	}
}

func TestTexGoldLeafCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")

	cases := [][]string{
		{"gen", "tex", "goldleaf"},
		{"gen", "tex", "goldleaf", "extra-pos", "-o", outDir},
		{"gen", "tex", "goldleaf", "-o", outDir, "-style", "rococo"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-size", "8"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-tint", "not-a-color"},
		{"gen", "tex", "goldleaf", "-o", outDir, "-tint", "#12345"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit=%d want %d; stdout=%s stderr=%s", args, code, ExitUsage, stdout.String(), stderr.String())
		}
	}

	// JSON failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "goldleaf", "-style", "invalid", "-o", outDir, "-json"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json invalid style: got exit=%d want %d", code, ExitUsage)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}

func tgldlReadPNG(t *testing.T, path string) *image.NRGBA {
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
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		b := img.Bounds()
		nrgba = image.NewNRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				nrgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return nrgba
}

func tgldlMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sr, sg, sb float64
	n := float64(len(img.Pix) / 4)
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i]) / 255.0
		sg += float64(img.Pix[i+1]) / 255.0
		sb += float64(img.Pix[i+2]) / 255.0
	}
	return sr / n, sg / n, sb / n
}

func tgldlInteriorStepDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	var sum float64
	for y := 0; y < h; y++ {
		i0 := img.PixOffset(0, y)
		i1 := img.PixOffset(1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
		}
	}
	for x := 0; x < w; x++ {
		i0 := img.PixOffset(x, 0)
		i1 := img.PixOffset(x, 1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
		}
	}
	return sum / float64(3*(w+h))
}
