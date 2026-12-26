package texv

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

func TestTexFabricVelvetCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	meanRGBByStyle := make(map[string][3]float64, len(tfbvlStyles))
	meanRoughByStyle := make(map[string]float64, len(tfbvlStyles))

	for _, style := range tfbvlStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(dir, "velvet_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "velvet",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-wear", "0.15",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style=%s exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc tfbvlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Out != outDir || doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Seed != 42 {
				t.Fatalf("unexpected report metadata: %+v", doc)
			}
			if doc.MeanLuminance <= 0.01 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.25 || doc.MeanRoughness >= 0.98 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.30 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanHeight <= 0.15 || doc.MeanHeight >= 0.95 {
				t.Fatalf("style=%s meanHeight=%.4f out of plausible range", style, doc.MeanHeight)
			}
			if doc.SeamlessEdgeDiff > 0.16 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f > 0.16", style, doc.SeamlessEdgeDiff)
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
					t.Fatalf("%s path = %q, want %q", name, gotPath, wantPath)
				}
				img := tfbvlReadNRGBA(t, gotPath)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", name, img.Bounds())
				}
			}

			// Grayscale maps must have R==G==B and opaque alpha.
			for _, p := range []string{doc.Roughness, doc.AO, doc.Height} {
				img := tfbvlReadNRGBA(t, p)
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("%s expected opaque grayscale pixel, got (%d,%d,%d,%d)",
							p, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}

			// Tangent-space normal map must have outward Z (B > 128).
			normalImg := tfbvlReadNRGBA(t, doc.Normal)
			for i := 0; i < len(normalImg.Pix); i += 4 {
				if normalImg.Pix[i+2] <= 128 {
					t.Fatalf("style=%s normal map Z=%d <= 128 at pixel %d", style, normalImg.Pix[i+2], i/4)
				}
			}

			meanRGBByStyle[style] = tfbvlMeanRGB(tfbvlReadNRGBA(t, doc.Albedo))
			meanRoughByStyle[style] = doc.MeanRoughness
		})
	}

	// Verify distinct authentic palettes per style.
	royalRGB := meanRGBByStyle[tfbvlStyleRoyal]
	if royalRGB[0] <= royalRGB[1]*2.0 || royalRGB[0] <= royalRGB[2]*2.0 {
		t.Fatalf("royal velvet should be crimson-red dominant, got RGB=%v", royalRGB)
	}
	if meanRoughByStyle[tfbvlStyleRoyal] < 0.60 || meanRoughByStyle[tfbvlStyleRoyal] > 0.92 {
		t.Fatalf("royal velvet roughness=%.4f outside expected velvety range [0.60, 0.92]", meanRoughByStyle[tfbvlStyleRoyal])
	}

	damaskRGB := meanRGBByStyle[tfbvlStyleDamask]
	if damaskRGB[0] <= damaskRGB[2]*1.6 {
		t.Fatalf("damask velvet should be warm gold-on-burgundy (R > 1.6*B), got RGB=%v", damaskRGB)
	}

	crushedRGB := meanRGBByStyle[tfbvlStyleCrushed]
	if crushedRGB[2] <= crushedRGB[0]*1.5 || crushedRGB[2] <= crushedRGB[1]*1.4 {
		t.Fatalf("crushed gothic velvet should be midnight-indigo dominant (B > R,G), got RGB=%v", crushedRGB)
	}

	// Verify non-JSON text output mode.
	textDir := filepath.Join(dir, "text_mode")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "velvet",
		"-o", textDir,
		"-style", "burgundy-damask",
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textDir) ||
		!strings.Contains(stdout.String(), "32x32") ||
		!strings.Contains(stdout.String(), "style=burgundy-damask") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexFabricVelvetSeamlessAndDeterministic(t *testing.T) {
	dir := t.TempDir()

	// Exact mathematical periodicity across tile boundaries (u=0 vs u=1, v=0 vs v=1).
	for _, style := range tfbvlStyles {
		opts := tfbvlOptions{
			Width:  128,
			Height: 128,
			Style:  style,
			Repeat: 3,
			Wear:   0.25,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := float64(i) / 16.0
			sL := tfbvlEvalPixel(0.0, coord, opts)
			sR := tfbvlEvalPixel(1.0, coord, opts)
			sT := tfbvlEvalPixel(coord, 0.0, opts)
			sB := tfbvlEvalPixel(coord, 1.0, opts)
			if !tfbvlSampleNear(sL, sR, 1e-12) {
				t.Fatalf("style=%s horizontal boundary discontinuity at v=%.3f: %+v vs %+v", style, coord, sL, sR)
			}
			if !tfbvlSampleNear(sT, sB, 1e-12) {
				t.Fatalf("style=%s vertical boundary discontinuity at u=%.3f: %+v vs %+v", style, coord, sT, sB)
			}
		}

		maps := tfbvlSynthesize(opts)
		if maps.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("style=%s albedo seamlessEdgeDiff=%.4f > 0.06", style, maps.SeamlessEdgeDiff)
		}
		if normalSeam := tfbvlSeamlessEdgeDiff(maps.Normal); normalSeam > 0.12 {
			t.Fatalf("style=%s normal seamlessEdgeDiff=%.4f > 0.12", style, normalSeam)
		}
	}

	// Determinism: identical CLI invocations produce byte-identical PNG files.
	dirA := filepath.Join(dir, "det_a")
	dirB := filepath.Join(dir, "det_b")
	dirC := filepath.Join(dir, "det_c")
	for _, tc := range []struct {
		out  string
		seed string
	}{
		{dirA, "777"},
		{dirB, "777"},
		{dirC, "778"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "tex", "velvet",
			"-o", tc.out,
			"-style", "crushed-indigo",
			"-size", "64",
			"-repeat", "3",
			"-seed", tc.seed,
		}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s exit=%d stderr=%s", tc.seed, code, stderr.String())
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
			t.Fatalf("%s is not byte-deterministic for identical seed", name)
		}
	}
	aAlbedo, _ := os.ReadFile(filepath.Join(dirA, "albedo.png"))
	cAlbedo, _ := os.ReadFile(filepath.Join(dirC, "albedo.png"))
	if bytes.Equal(aAlbedo, cAlbedo) {
		t.Fatal("expected different seed to produce different crushed velvet albedo")
	}
}

func TestTexFabricVelvetWearAndTintVariations(t *testing.T) {
	dir := t.TempDir()

	// Wear variation across all styles.
	for _, style := range tfbvlStyles {
		clean := tfbvlSynthesize(tfbvlOptions{Width: 48, Height: 48, Style: style, Repeat: 3, Wear: 0.0, Seed: 42})
		worn := tfbvlSynthesize(tfbvlOptions{Width: 48, Height: 48, Style: style, Repeat: 3, Wear: 0.9, Seed: 42})
		if bytes.Equal(clean.Albedo.Pix, worn.Albedo.Pix) {
			t.Fatalf("style=%s expected -wear 0.9 to alter albedo vs -wear 0.0", style)
		}
		if bytes.Equal(clean.Roughness.Pix, worn.Roughness.Pix) {
			t.Fatalf("style=%s expected -wear 0.9 to alter roughness vs -wear 0.0", style)
		}
	}

	// Hex tint override via CLI (#RRGGBB and short RGB without #).
	greenDir := filepath.Join(dir, "tint_green")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "velvet",
		"-o", greenDir,
		"-style", "royal",
		"-size", "48",
		"-tint", "#1a7a3e",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("green tint exit=%d stderr=%s", code, stderr.String())
	}
	var doc tfbvlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal green tint json: %v", err)
	}
	if doc.Tint != "#1A7A3E" {
		t.Fatalf("normalized tint = %q, want #1A7A3E", doc.Tint)
	}
	greenRGB := tfbvlMeanRGB(tfbvlReadNRGBA(t, doc.Albedo))
	if greenRGB[1] <= greenRGB[0]*1.3 || greenRGB[1] <= greenRGB[2]*1.2 {
		t.Fatalf("expected green tint to dominate G channel, got RGB=%v", greenRGB)
	}

	// 3-digit shorthand hex without '#' prefix.
	blueDir := filepath.Join(dir, "tint_blue")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "velvet",
		"-o", blueDir,
		"-style", "burgundy-damask",
		"-size", "48",
		"-tint", "24f",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("short hex tint exit=%d stderr=%s", code, stderr.String())
	}
	var doc2 tfbvlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc2); err != nil {
		t.Fatalf("unmarshal short hex json: %v", err)
	}
	if doc2.Tint != "#2244FF" {
		t.Fatalf("normalized short tint = %q, want #2244FF", doc2.Tint)
	}
}

func TestTexFabricVelvetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "err_out")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "velvet", "-json"}},
		{"positional-arg", []string{"gen", "tex", "velvet", "-o", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "velvet", "-o", outDir, "-style", "denim", "-json"}},
		{"small-size", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-size", "8", "-json"}},
		{"large-size", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-size", "8192", "-json"}},
		{"small-repeat", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-repeat", "0", "-json"}},
		{"large-repeat", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-repeat", "32", "-json"}},
		{"negative-wear", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-wear", "-0.1", "-json"}},
		{"high-wear", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-wear", "1.5", "-json"}},
		{"bad-tint-word", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-tint", "crimson", "-json"}},
		{"bad-tint-len", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-tint", "#12345", "-json"}},
		{"bad-tint-chars", []string{"gen", "tex", "velvet", "-style", "royal", "-o", outDir, "-tint", "#GGGGGG", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d; stderr=%s stdout=%s", tc.name, code, ExitUsage, stderr.String(), stdout.String())
			}
			var doc struct {
				OK      bool   `json:"ok"`
				Command string `json:"command"`
				Error   string `json:"error"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("%s: invalid JSON error envelope: %v\nraw: %s", tc.name, err, stdout.String())
			}
			if doc.OK || doc.Command != "gen" || doc.Error == "" {
				t.Fatalf("%s: unexpected JSON error envelope: %+v", tc.name, doc)
			}
		})
	}
}

func tfbvlReadNRGBA(t *testing.T, path string) *image.NRGBA {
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

func tfbvlMeanRGB(img *image.NRGBA) [3]float64 {
	var r, g, b float64
	n := float64(img.Bounds().Dx() * img.Bounds().Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		r += float64(img.Pix[i+0]) / 255.0
		g += float64(img.Pix[i+1]) / 255.0
		b += float64(img.Pix[i+2]) / 255.0
	}
	return [3]float64{r / n, g / n, b / n}
}

func tfbvlSampleNear(a, b tfbvlSample, eps float64) bool {
	return math.Abs(a.albedo.r-b.albedo.r) <= eps &&
		math.Abs(a.albedo.g-b.albedo.g) <= eps &&
		math.Abs(a.albedo.b-b.albedo.b) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.crevice-b.crevice) <= eps &&
		math.Abs(a.anisoX-b.anisoX) <= eps &&
		math.Abs(a.anisoY-b.anisoY) <= eps
}
