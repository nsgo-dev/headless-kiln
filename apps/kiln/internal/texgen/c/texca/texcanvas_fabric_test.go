package texca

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

func TestTexCanvasFabricAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()

	meanLuma := make(map[string]float64, len(tcnvfStyles))
	meanRough := make(map[string]float64, len(tcnvfStyles))
	meanAO := make(map[string]float64, len(tcnvfStyles))

	for _, style := range tcnvfStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "canvas",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.3",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tcnvfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style ||
				doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 101 || doc.OutDir != outDir {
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

			if doc.ContrastStdDev <= 0.015 {
				t.Fatalf("%s contrast too flat: %.4f", style, doc.ContrastStdDev)
			}
			if doc.MeanHeight <= 0.10 || doc.MeanHeight >= 0.95 {
				t.Fatalf("%s unexpected mean height: %.4f", style, doc.MeanHeight)
			}
			if doc.MeanAO <= 0.15 || doc.MeanAO >= 0.99 {
				t.Fatalf("%s unexpected mean ao: %.4f", style, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s seamlessEdgeDiff %.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}

			meanLuma[style] = doc.MeanLuminance
			meanRough[style] = doc.MeanRoughness
			meanAO[style] = doc.MeanAO

			for name, p := range expectedPaths {
				img := clikittest.ReadNRGBA(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s (%s): got bounds %v, want 64x64", style, name, img.Bounds())
				}
			}

			// Verify grayscale maps have R==G==B and A==255.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := clikittest.ReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s non-grayscale pixel (%d,%d,%d,%d)", p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Verify tangent-space normals point outward (+Z >= 0) and are non-trivial.
			nImg := clikittest.ReadNRGBA(t, doc.Normal)
			nonFlat := 0
			for i := 0; i < len(nImg.Pix); i += 4 {
				if nImg.Pix[i+2] < 128 {
					t.Fatalf("%s inverted normal Z=%d", style, nImg.Pix[i+2])
				}
				if nImg.Pix[i] != 128 || nImg.Pix[i+1] != 128 {
					nonFlat++
				}
			}
			if nonFlat == 0 {
				t.Fatalf("%s normal map is completely flat", style)
			}
		})
	}

	if meanLuma["sailcloth"] <= meanLuma["tent"]+0.25 {
		t.Fatalf("expected cream sailcloth (%.4f) brighter than olive tent (%.4f)", meanLuma["sailcloth"], meanLuma["tent"])
	}
	if meanRough["tent"] >= meanRough["sailcloth"]-0.15 {
		t.Fatalf("expected waxed tent roughness (%.4f) lower than matte sailcloth (%.4f)", meanRough["tent"], meanRough["sailcloth"])
	}
	if meanRough["burlap"] < 0.85 {
		t.Fatalf("expected burlap roughness (%.4f) >= 0.85", meanRough["burlap"])
	}
	if meanAO["burlap"] >= meanAO["sailcloth"] {
		t.Fatalf("expected open-weave burlap AO (%.4f) lower than tight sailcloth AO (%.4f)", meanAO["burlap"], meanAO["sailcloth"])
	}
}

func TestTexCanvasFabricSeamlessAndDeterminism(t *testing.T) {
	// Exact mathematical toroidal periodicity across all styles and repeats.
	for _, style := range []tcnvfStyle{tcnvfStyleSailcloth, tcnvfStyleTent, tcnvfStyleBurlap} {
		for _, rep := range []int{1, 3, 4} {
			opts := tcnvfOptions{
				Style:  style,
				Width:  64,
				Height: 64,
				Repeat: rep,
				Wear:   0.35,
				Seed:   77,
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.13, 0.89}, {0.5, 0.5}} {
				a := tcnvfEvalSample(uv[0], uv[1], opts)
				b := tcnvfEvalSample(uv[0]+1.0, uv[1], opts)
				c := tcnvfEvalSample(uv[0], uv[1]+1.0, opts)
				tcnvfAssertSampleClose(t, string(style)+"/u+1", a, b)
				tcnvfAssertSampleClose(t, string(style)+"/v+1", a, c)
			}
		}
	}

	// Byte-level determinism for same seed, and variation for different seed.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a")
	outB := filepath.Join(dir, "b")
	outC := filepath.Join(dir, "c")

	for _, item := range []struct {
		out  string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "canvas", "-o", item.out, "-style", "burlap", "-size", "48", "-repeat", "2", "-seed", item.seed,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen tex canvas seed=%s exit=%d stderr=%s", item.seed, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), item.out) || !strings.Contains(stdout.String(), "style=burlap") {
			t.Fatalf("unexpected text stdout: %q", stdout.String())
		}
	}

	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		rawA, err := os.ReadFile(filepath.Join(outA, name))
		if err != nil {
			t.Fatal(err)
		}
		rawB, err := os.ReadFile(filepath.Join(outB, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(rawA, rawB) {
			t.Fatalf("%s not deterministic for identical seed", name)
		}
	}

	rawAlbedoA, _ := os.ReadFile(filepath.Join(outA, "albedo.png"))
	rawAlbedoC, _ := os.ReadFile(filepath.Join(outC, "albedo.png"))
	if bytes.Equal(rawAlbedoA, rawAlbedoC) {
		t.Fatal("different seeds produced identical albedo.png")
	}
}

func TestTexCanvasFabricWearAndTintVariations(t *testing.T) {
	// Wear variation across styles.
	for _, style := range []tcnvfStyle{tcnvfStyleSailcloth, tcnvfStyleTent, tcnvfStyleBurlap} {
		clean := tcnvfSynthesize(tcnvfOptions{Style: style, Width: 64, Height: 64, Repeat: 2, Wear: 0.0, Seed: 42})
		worn := tcnvfSynthesize(tcnvfOptions{Style: style, Width: 64, Height: 64, Repeat: 2, Wear: 1.0, Seed: 42})
		if bytes.Equal(clean.albedo.Pix, worn.albedo.Pix) {
			t.Fatalf("%s: wear=0 and wear=1 produced identical albedo", style)
		}
	}

	// Tint override via CLI with both #RRGGBB and RRGGBB formats.
	dir := t.TempDir()
	blueDir := filepath.Join(dir, "blue")
	redDir := filepath.Join(dir, "red")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "canvas", "-o", blueDir, "-style", "sailcloth", "-size", "48", "-tint", "#2244bb", "-wear", "0.1", "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("blue tint failed: %d %s", code, stderr.String())
	}
	var blueDoc tcnvfResult
	if err := json.Unmarshal(stdout.Bytes(), &blueDoc); err != nil {
		t.Fatal(err)
	}
	if blueDoc.Tint != "#2244bb" {
		t.Fatalf("expected normalized tint #2244bb, got %q", blueDoc.Tint)
	}
	blueImg := clikittest.ReadNRGBA(t, blueDoc.Albedo)
	bR, bG, bB := tcnvfMeanRGB(blueImg)
	if bB <= bR*1.35 || bB <= bG*1.15 {
		t.Fatalf("blue tint did not shift blue channel: R=%.3f G=%.3f B=%.3f", bR, bG, bB)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "canvas", "-o", redDir, "-style", "tent", "-size", "48", "-tint", "bb2222", "-wear", "0.1", "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("red tint failed: %d %s", code, stderr.String())
	}
	var redDoc tcnvfResult
	if err := json.Unmarshal(stdout.Bytes(), &redDoc); err != nil {
		t.Fatal(err)
	}
	if redDoc.Tint != "#bb2222" {
		t.Fatalf("expected normalized tint #bb2222, got %q", redDoc.Tint)
	}
	redImg := clikittest.ReadNRGBA(t, redDoc.Albedo)
	rR, rG, rB := tcnvfMeanRGB(redImg)
	if rR <= rG*1.35 || rR <= rB*1.35 {
		t.Fatalf("red tint did not shift red channel: R=%.3f G=%.3f B=%.3f", rR, rG, rB)
	}
}

func TestTexCanvasFabricUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "err")

	cases := [][]string{
		{"gen", "tex", "canvas", "-style", "sailcloth"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "extra-arg", "-o", outDir},
		{"gen", "tex", "canvas", "-o", outDir, "-style", "silk"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-size", "8"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-size", "8192"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-repeat", "0"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-repeat", "64"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-wear", "-0.1"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-wear", "1.5"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-tint", "#12345"},
		{"gen", "tex", "canvas", "-style", "sailcloth", "-o", outDir, "-tint", "zzzzzz"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func tcnvfAssertSampleClose(t *testing.T, label string, a, b tcnvfSample) {
	t.Helper()
	const eps = 1e-9
	if math.Abs(a.albedo.r-b.albedo.r) > eps ||
		math.Abs(a.albedo.g-b.albedo.g) > eps ||
		math.Abs(a.albedo.b-b.albedo.b) > eps ||
		math.Abs(a.height-b.height) > eps ||
		math.Abs(a.roughness-b.roughness) > eps ||
		math.Abs(a.creviceAO-b.creviceAO) > eps {
		t.Fatalf("%s periodicity mismatch: a=%+v b=%+v", label, a, b)
	}
}

func tcnvfMeanRGB(img *image.NRGBA) (float64, float64, float64) {
	var sr, sg, sb float64
	n := float64(len(img.Pix) / 4)
	if n == 0 {
		return 0, 0, 0
	}
	for i := 0; i < len(img.Pix); i += 4 {
		sr += float64(img.Pix[i]) / 255.0
		sg += float64(img.Pix[i+1]) / 255.0
		sb += float64(img.Pix[i+2]) / 255.0
	}
	return sr / n, sg / n, sb / n
}
