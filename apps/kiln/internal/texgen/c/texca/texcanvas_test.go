package texca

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

func TestTexCanvasCLIAllStylesAndMaps(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(tcnvsValidStyles))
	roughByStyle := make(map[string]float64, len(tcnvsValidStyles))

	for _, style := range tcnvsValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "canvas",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "8",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				OutPrefix        string  `json:"outPrefix"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				AO               string  `json:"ao"`
				Height           string  `json:"height"`
				Style            string  `json:"style"`
				Size             int     `json:"size"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 8 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo || !strings.HasPrefix(doc.Tint, "#") {
				t.Fatalf("unexpected output/tint: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.2 || doc.MeanRoughness > 1.0 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := tcnvsTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if tcnvsTestImageVariance(img) <= 0 {
					t.Fatalf("%s appears completely flat/trivial", p)
				}
			}

			// Verify tangent-space normals point outward (+Z, B >= 128).
			normImg := tcnvsTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("style=%s inverted normal Z=%d at (%d,%d)", style, b8, x, y)
					}
					sumB += float64(b8)
				}
			}
			if sumB/(64*64) < 190 {
				t.Fatalf("style=%s mean normal Z=%.2f too low", style, sumB/(64*64))
			}
		})
	}

	if lumaByStyle["primed"] <= lumaByStyle["tarp"]+0.35 {
		t.Fatalf("expected primed canvas (%.4f) to be clearly brighter than tarp (%.4f)", lumaByStyle["primed"], lumaByStyle["tarp"])
	}
	if lumaByStyle["primed"] <= lumaByStyle["aged"]+0.25 {
		t.Fatalf("expected primed canvas (%.4f) to be clearly brighter than aged military canvas (%.4f)", lumaByStyle["primed"], lumaByStyle["aged"])
	}
	if roughByStyle["aged"] <= roughByStyle["tarp"]+0.15 {
		t.Fatalf("expected aged canvas roughness (%.4f) to be clearly higher than waxed tarp (%.4f)", roughByStyle["aged"], roughByStyle["tarp"])
	}
}

func TestTexCanvasExactPeriodicityAndSeamlessness(t *testing.T) {
	for _, style := range tcnvsValidStyles {
		spec, ok := tcnvsResolveStyle(style)
		if !ok {
			t.Fatalf("resolve style %s failed", style)
		}
		opts := tcnvsOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 8,
			Wear:   0.5,
			Seed:   123,
		}
		// Mathematical exact periodicity at u=0 vs u=1 and v=0 vs v=1.
		for i := 0; i < 16; i++ {
			c := (float64(i) + 0.5) / 16.0
			sx0 := tcnvsEvaluate(0.0, c, opts, spec)
			sx1 := tcnvsEvaluate(1.0, c, opts, spec)
			if math.Abs(sx0.height-sx1.height) > 1e-9 ||
				math.Abs(sx0.rough-sx1.rough) > 1e-9 ||
				math.Abs(sx0.cavity-sx1.cavity) > 1e-9 ||
				math.Abs(sx0.albedo.r-sx1.albedo.r) > 1e-9 ||
				math.Abs(sx0.albedo.g-sx1.albedo.g) > 1e-9 ||
				math.Abs(sx0.albedo.b-sx1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f", style, c)
			}

			sy0 := tcnvsEvaluate(c, 0.0, opts, spec)
			sy1 := tcnvsEvaluate(c, 1.0, opts, spec)
			if math.Abs(sy0.height-sy1.height) > 1e-9 ||
				math.Abs(sy0.rough-sy1.rough) > 1e-9 ||
				math.Abs(sy0.cavity-sy1.cavity) > 1e-9 ||
				math.Abs(sy0.albedo.r-sy1.albedo.r) > 1e-9 ||
				math.Abs(sy0.albedo.g-sy1.albedo.g) > 1e-9 ||
				math.Abs(sy0.albedo.b-sy1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f", style, c)
			}
		}

		maps := tcnvsSynthesize(opts, spec)
		if maps.seamlessEdgeDiff > 0.06 {
			t.Fatalf("style=%s albedo seamlessEdgeDiff=%.4f > 0.06", style, maps.seamlessEdgeDiff)
		}
		if normSeam := tcnvsSeamlessEdgeDiff(maps.normal); normSeam > 0.14 {
			t.Fatalf("style=%s normal seamlessEdgeDiff=%.4f > 0.14", style, normSeam)
		}
	}
}

func TestTexCanvasDeterminismAndSeedVariation(t *testing.T) {
	spec, _ := tcnvsResolveStyle("aged")
	opts := tcnvsOptions{
		Style:  "aged",
		Width:  64,
		Height: 64,
		Repeat: 8,
		Wear:   0.65,
		Seed:   777,
	}
	m1 := tcnvsSynthesize(opts, spec)
	m2 := tcnvsSynthesize(opts, spec)

	if !bytes.Equal(m1.albedo.Pix, m2.albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.normal.Pix, m2.normal.Pix) {
		t.Fatal("normal map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.roughness.Pix, m2.roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.ao.Pix, m2.ao.Pix) {
		t.Fatal("ao map is not deterministic for identical seed")
	}
	if !bytes.Equal(m1.height.Pix, m2.height.Pix) {
		t.Fatal("height map is not deterministic for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 778
	m3 := tcnvsSynthesize(optsDiff, spec)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different aged canvas albedo")
	}
}

func TestTexCanvasTintWearAndOutputModes(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "navy_tarp.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "canvas",
		"-o", prefix,
		"-style", "tarp",
		"-size", "48",
		"-repeat", "6",
		"-tint", "#26497a",
		"-wear", "0.75",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=tarp") || !strings.Contains(text, "tint=#26497a") || !strings.Contains(text, "wear=0.75") {
		t.Fatalf("unexpected text stdout: %q", text)
	}

	albedoPath := filepath.Join(dir, "navy_tarp_albedo.png")
	for _, p := range []string{
		albedoPath,
		filepath.Join(dir, "navy_tarp_normal.png"),
		filepath.Join(dir, "navy_tarp_roughness.png"),
		filepath.Join(dir, "navy_tarp_ao.png"),
		filepath.Join(dir, "navy_tarp_height.png"),
	} {
		img := tcnvsTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds=%v, want 48x48", p, img.Bounds())
		}
	}

	// Verify blue tint dominates over red in albedo.
	albedo := tcnvsTestDecodePNG(t, albedoPath)
	var sumR, sumB float64
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			r, _, b, _ := albedo.At(x, y).RGBA()
			sumR += float64(r >> 8)
			sumB += float64(b >> 8)
		}
	}
	if sumB <= sumR*1.3 {
		t.Fatalf("expected blue tint #26497a to dominate red: R=%.0f B=%.0f", sumR, sumB)
	}
}

func TestTexCanvasCLIValidationErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "canvas")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "canvas", "-json"}},
		{"positional-arg", []string{"gen", "tex", "canvas", "-o", out, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "canvas", "-o", out, "-style", "silk", "-json"}},
		{"bad-tint-short", []string{"gen", "tex", "canvas", "-o", out, "-tint", "#fff", "-json"}},
		{"bad-tint-hex", []string{"gen", "tex", "canvas", "-o", out, "-tint", "#zzzzzz", "-json"}},
		{"size-too-small", []string{"gen", "tex", "canvas", "-o", out, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "canvas", "-o", out, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "canvas", "-o", out, "-repeat", "1", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "canvas", "-o", out, "-repeat", "256", "-json"}},
		{"wear-negative", []string{"gen", "tex", "canvas", "-o", out, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "canvas", "-o", out, "-wear", "1.5", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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

func tcnvsTestDecodePNG(t *testing.T, path string) image.Image {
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

func tcnvsTestImageVariance(img image.Image) float64 {
	b := img.Bounds()
	var sum, sumSq float64
	n := float64(b.Dx() * b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			luma := (0.2126*float64(r>>8) + 0.7152*float64(g>>8) + 0.0722*float64(bl>>8)) / 255.0
			sum += luma
			sumSq += luma * luma
		}
	}
	mean := sum / n
	return sumSq/n - mean*mean
}
