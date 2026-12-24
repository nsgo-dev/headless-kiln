package texma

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

func TestTexMarbleSlabVeinAllStylesAndMaps(t *testing.T) {
	baseDir := t.TempDir()

	reports := make(map[string]tmrbvResult, len(tmrbvValidStyles))
	meanRGBs := make(map[string][3]float64, len(tmrbvValidStyles))

	for _, style := range tmrbvValidStyles {
		outDir := filepath.Join(baseDir, style)
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "marbleslab",
			"-o", outDir,
			"-style", "jointless-" + style,
			"-size", "96",
			"-repeat", "2",
			"-wear", "0.15",
			"-seed", "42",
			"-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("style=%s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
		}

		var doc tmrbvResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("style=%s unmarshal json: %v\n%s", style, err, stdout.String())
		}
		if !doc.OK || doc.Command != "gen" || doc.Style != style ||
			doc.Size != 96 || doc.Repeat != 2 || doc.Wear != 0.15 || doc.Seed != 42 {
			t.Fatalf("style=%s unexpected doc: %+v", style, doc)
		}
		if doc.Output != outDir ||
			doc.Albedo != filepath.Join(outDir, "albedo.png") ||
			doc.Normal != filepath.Join(outDir, "normal.png") ||
			doc.Roughness != filepath.Join(outDir, "roughness.png") ||
			doc.AO != filepath.Join(outDir, "ao.png") ||
			doc.Height != filepath.Join(outDir, "height.png") {
			t.Fatalf("style=%s unexpected paths: %+v", style, doc)
		}
		if doc.VeinCoverage <= 0.01 || doc.VeinCoverage >= 0.99 {
			t.Fatalf("style=%s expected balanced vein coverage, got %.4f", style, doc.VeinCoverage)
		}
		if doc.MeanAO <= 0.5 || doc.MeanAO > 1.0 {
			t.Fatalf("style=%s unexpected meanAO=%.4f", style, doc.MeanAO)
		}

		// Verify all 5 PNG maps exist and have exact 96x96 dimensions.
		for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
			img := tmrbvReadPNG(t, p)
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("%s unexpected size: %v", p, img.Bounds())
			}
		}

		// Verify normal map has positive Z (blue channel > 128).
		normImg := tmrbvReadPNG(t, doc.Normal)
		for y := 0; y < 96; y++ {
			for x := 0; x < 96; x++ {
				_, _, b, _ := normImg.At(x, y).RGBA()
				if uint8(b>>8) <= 128 {
					t.Fatalf("style=%s normal map B=%d <= 128 at (%d,%d)", style, uint8(b>>8), x, y)
				}
			}
		}

		// Verify grayscale maps have R==G==B.
		for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
			gImg := tmrbvReadPNG(t, p)
			for y := 0; y < 96; y++ {
				for x := 0; x < 96; x++ {
					r, g, b, _ := gImg.At(x, y).RGBA()
					if r != g || g != b {
						t.Fatalf("style=%s %s not grayscale at (%d,%d)", style, p, x, y)
					}
				}
			}
		}

		albedoImg := tmrbvReadPNG(t, doc.Albedo)
		meanRGBs[style] = tmrbvMeanRGB(albedoImg)
		reports[style] = doc
	}

	// Verify distinct visual signatures of the 3 marble styles.
	if reports[tmrbvStyleCarrara].MeanLuminance < 0.65 {
		t.Fatalf("carrara expected bright milk-white luminance >= 0.65, got %.4f", reports[tmrbvStyleCarrara].MeanLuminance)
	}
	if reports[tmrbvStyleCarrara].MeanRoughness > 0.25 {
		t.Fatalf("carrara expected polished roughness <= 0.25, got %.4f", reports[tmrbvStyleCarrara].MeanRoughness)
	}
	if reports[tmrbvStyleNero].MeanLuminance > 0.30 {
		t.Fatalf("nero expected deep jet-black luminance <= 0.30, got %.4f", reports[tmrbvStyleNero].MeanLuminance)
	}
	if reports[tmrbvStyleNero].MeanRoughness > 0.22 {
		t.Fatalf("nero expected glossy lacquered roughness <= 0.22, got %.4f", reports[tmrbvStyleNero].MeanRoughness)
	}
	verdeRGB := meanRGBs[tmrbvStyleVerde]
	if verdeRGB[1] <= verdeRGB[0] || verdeRGB[1] <= verdeRGB[2] {
		t.Fatalf("verde expected emerald green dominance (G > R and G > B), got RGB=%v", verdeRGB)
	}

	// Verify non-JSON text mode output.
	textDir := filepath.Join(baseDir, "textmode")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "marbleslab",
		"-o", textDir,
		"-style", "jointless-nero",
		"-size", "64",
		"-repeat", "3",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "64x64") ||
		!strings.Contains(stdout.String(), "style=nero") ||
		!strings.Contains(stdout.String(), "repeat=3") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestTexMarbleSlabVeinSeamlessAndDeterministic(t *testing.T) {
	baseDir := t.TempDir()

	// Exact mathematical periodicity across tile edges u=0 vs u=1 and v=0 vs v=1.
	for _, style := range tmrbvValidStyles {
		spec, err := tmrbvResolveStyle(style)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}
		opts := tmrbvOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 2,
			Wear:   0.25,
			Seed:   77,
		}
		for i := 0; i < 16; i++ {
			tc := float64(i) / 16.0
			sL := tmrbvEvalSample(0.0, tc, opts, spec)
			sR := tmrbvEvalSample(1.0, tc, opts, spec)
			sT := tmrbvEvalSample(tc, 0.0, opts, spec)
			sB := tmrbvEvalSample(tc, 1.0, opts, spec)
			if !tmrbvSampleNear(sL, sR, 1e-12) {
				t.Fatalf("style=%s horizontal seam discontinuity at v=%.3f: %+v vs %+v", style, tc, sL, sR)
			}
			if !tmrbvSampleNear(sT, sB, 1e-12) {
				t.Fatalf("style=%s vertical seam discontinuity at u=%.3f: %+v vs %+v", style, tc, sT, sB)
			}
		}
	}

	// Determinism check: identical inputs produce byte-identical PNGs across all 5 maps.
	dirA := filepath.Join(baseDir, "det_a")
	dirB := filepath.Join(baseDir, "det_b")
	dirDiff := filepath.Join(baseDir, "det_diff")

	runGen := func(outDir, seed string) tmrbvResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "marbleslab",
			"-o", outDir,
			"-style", "jointless-carrara",
			"-size", "64",
			"-repeat", "2",
			"-seed", seed,
			"-json",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s exit %d, stderr=%s", seed, code, stderr.String())
		}
		var doc tmrbvResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return doc
	}

	docA := runGen(dirA, "123")
	docB := runGen(dirB, "123")
	docDiff := runGen(dirDiff, "456")

	if docA.MeanLuminance != docB.MeanLuminance || docA.MeanRoughness != docB.MeanRoughness {
		t.Fatalf("expected identical report metrics for same seed: %+v vs %+v", docA, docB)
	}

	if docA.SeamlessEdgeDiff > 0.08 {
		t.Fatalf("expected low seamless edge diff <= 0.08, got %.4f", docA.SeamlessEdgeDiff)
	}

	mapNames := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
	for _, name := range mapNames {
		rawA, err := os.ReadFile(filepath.Join(dirA, name))
		if err != nil {
			t.Fatalf("read A %s: %v", name, err)
		}
		rawB, err := os.ReadFile(filepath.Join(dirB, name))
		if err != nil {
			t.Fatalf("read B %s: %v", name, err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("expected byte-identical %s for same seed", name)
		}
	}

	rawAlbedoA, _ := os.ReadFile(docA.Albedo)
	rawAlbedoDiff, _ := os.ReadFile(docDiff.Albedo)
	if bytes.Equal(rawAlbedoA, rawAlbedoDiff) {
		t.Fatalf("expected different albedo output for different seeds")
	}
}

func TestTexMarbleSlabVeinWearTintAndRepeatVariations(t *testing.T) {
	baseDir := t.TempDir()

	runCfg := func(name string, extra ...string) tmrbvResult {
		t.Helper()
		outDir := filepath.Join(baseDir, name)
		args := append([]string{
			"gen", "tex", "marbleslab",
			"-o", outDir,
			"-style", "jointless-carrara",
			"-size", "64",
			"-seed", "19",
			"-json",
		}, extra...)
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s exit %d, stderr=%s", name, code, stderr.String())
		}
		var doc tmrbvResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("%s unmarshal: %v", name, err)
		}
		return doc
	}

	cleanDoc := runCfg("clean", "-wear", "0.0")
	wornDoc := runCfg("worn", "-wear", "0.9")
	if wornDoc.MeanRoughness <= cleanDoc.MeanRoughness+0.05 {
		t.Fatalf("expected higher roughness with wear=0.9 (%.4f) than wear=0.0 (%.4f)", wornDoc.MeanRoughness, cleanDoc.MeanRoughness)
	}
	if wornDoc.MeanAO >= cleanDoc.MeanAO {
		t.Fatalf("expected lower mean AO with wear=0.9 (%.4f) than wear=0.0 (%.4f)", wornDoc.MeanAO, cleanDoc.MeanAO)
	}

	tintedDoc := runCfg("tinted", "-tint", "#c43a3a")
	if tintedDoc.Tint != "#C43A3A" {
		t.Fatalf("expected canonical tint #C43A3A, got %q", tintedDoc.Tint)
	}
	tintedRGB := tmrbvMeanRGB(tmrbvReadPNG(t, tintedDoc.Albedo))
	if tintedRGB[0] <= tintedRGB[1]+0.10 || tintedRGB[0] <= tintedRGB[2]+0.10 {
		t.Fatalf("expected reddish tint shift (R > G and R > B), got RGB=%v", tintedRGB)
	}

	rep1Doc := runCfg("rep1", "-repeat", "1")
	rep4Doc := runCfg("rep4", "-repeat", "4")
	raw1, _ := os.ReadFile(rep1Doc.Albedo)
	raw4, _ := os.ReadFile(rep4Doc.Albedo)
	if bytes.Equal(raw1, raw4) {
		t.Fatalf("expected different output for -repeat 1 vs -repeat 4")
	}
}

func TestTexMarbleSlabVeinUsageErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara"}},
		{"positional_arg", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "extra"}},
		{"bad_style", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-style", "granite"}},
		{"size_too_small", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-size", "8"}},
		{"size_too_large", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-size", "8192"}},
		{"repeat_too_small", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-repeat", "0"}},
		{"repeat_too_large", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-repeat", "32"}},
		{"wear_negative", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-wear", "-0.1"}},
		{"wear_over_one", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-wear", "1.5"}},
		{"bad_tint_len", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-tint", "#FFF"}},
		{"bad_tint_hex", []string{"gen", "tex", "marbleslab", "-style", "jointless-carrara", "-o", outDir, "-tint", "#ZZZZZZ"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("case %s expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}

func tmrbvReadPNG(t *testing.T, path string) image.Image {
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
	return img
}

func tmrbvMeanRGB(img image.Image) [3]float64 {
	b := img.Bounds()
	var sr, sg, sb float64
	count := float64(b.Dx() * b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			sr += float64(r) / 65535.0
			sg += float64(g) / 65535.0
			sb += float64(bl) / 65535.0
		}
	}
	return [3]float64{sr / count, sg / count, sb / count}
}

func tmrbvSampleNear(a, b tmrbvSample, tol float64) bool {
	return math.Abs(a.albedo.r-b.albedo.r) <= tol &&
		math.Abs(a.albedo.g-b.albedo.g) <= tol &&
		math.Abs(a.albedo.b-b.albedo.b) <= tol &&
		math.Abs(a.height-b.height) <= tol &&
		math.Abs(a.roughness-b.roughness) <= tol &&
		math.Abs(a.veinMask-b.veinMask) <= tol &&
		math.Abs(a.crevice-b.crevice) <= tol
}
