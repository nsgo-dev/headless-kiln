package texi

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

func TestTexIceGlacierCLIAllStylesAndMaps(t *testing.T) {
	lumaByStyle := make(map[string]float64, len(ticglValidStyles))
	roughByStyle := make(map[string]float64, len(ticglValidStyles))

	for _, style := range ticglValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "ice",
				"-o", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo || !strings.HasPrefix(doc.Tint, "#") {
				t.Fatalf("unexpected output/tint: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.98 {
				t.Fatalf("style=%s meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.05 || doc.MeanRoughness > 1.0 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.2 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			lumaByStyle[style] = doc.MeanLuminance
			roughByStyle[style] = doc.MeanRoughness

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := ticglTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if ticglTestImageVariance(img) <= 0 {
					t.Fatalf("%s appears completely flat/trivial", p)
				}
			}

			// Verify tangent-space normals point outward (+Z, B >= 128).
			normImg := ticglTestDecodePNG(t, doc.Normal)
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

	if lumaByStyle["sastrugi"] <= lumaByStyle["fractured-lake"]+0.35 {
		t.Fatalf("expected sastrugi snow-ice (%.4f) to be clearly brighter than frozen lake clear ice (%.4f)", lumaByStyle["sastrugi"], lumaByStyle["fractured-lake"])
	}
	if lumaByStyle["sastrugi"] <= lumaByStyle["bubbled-glacier"]+0.15 {
		t.Fatalf("expected sastrugi snow-ice (%.4f) to be brighter than deep-blue glacier wall (%.4f)", lumaByStyle["sastrugi"], lumaByStyle["bubbled-glacier"])
	}
	if roughByStyle["sastrugi"] <= roughByStyle["fractured-lake"]+0.20 {
		t.Fatalf("expected sastrugi snow-ice roughness (%.4f) to be clearly higher than clear frozen lake ice (%.4f)", roughByStyle["sastrugi"], roughByStyle["fractured-lake"])
	}
}

func TestTexIceGlacierExactPeriodicityAndSeamlessness(t *testing.T) {
	for _, style := range ticglValidStyles {
		spec, ok := ticglResolveStyle(style)
		if !ok {
			t.Fatalf("resolve style %s failed", style)
		}
		opts := ticglOptions{
			Style:  style,
			Width:  128,
			Height: 128,
			Repeat: 4,
			Wear:   0.45,
			Seed:   123,
		}
		// Mathematical exact periodicity at u=0 vs u=1 and v=0 vs v=1.
		for i := 0; i < 16; i++ {
			c := (float64(i) + 0.5) / 16.0
			sx0 := ticglEvaluate(0.0, c, opts, spec)
			sx1 := ticglEvaluate(1.0, c, opts, spec)
			if math.Abs(sx0.height-sx1.height) > 1e-9 ||
				math.Abs(sx0.rough-sx1.rough) > 1e-9 ||
				math.Abs(sx0.cavity-sx1.cavity) > 1e-9 ||
				math.Abs(sx0.albedo.r-sx1.albedo.r) > 1e-9 ||
				math.Abs(sx0.albedo.g-sx1.albedo.g) > 1e-9 ||
				math.Abs(sx0.albedo.b-sx1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f", style, c)
			}

			sy0 := ticglEvaluate(c, 0.0, opts, spec)
			sy1 := ticglEvaluate(c, 1.0, opts, spec)
			if math.Abs(sy0.height-sy1.height) > 1e-9 ||
				math.Abs(sy0.rough-sy1.rough) > 1e-9 ||
				math.Abs(sy0.cavity-sy1.cavity) > 1e-9 ||
				math.Abs(sy0.albedo.r-sy1.albedo.r) > 1e-9 ||
				math.Abs(sy0.albedo.g-sy1.albedo.g) > 1e-9 ||
				math.Abs(sy0.albedo.b-sy1.albedo.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f", style, c)
			}
		}

		maps := ticglSynthesize(opts, spec)
		if maps.seamlessEdgeDiff > 0.06 {
			t.Fatalf("style=%s albedo seamlessEdgeDiff=%.4f > 0.06", style, maps.seamlessEdgeDiff)
		}
		if normSeam := ticglSeamlessEdgeDiff(maps.normal); normSeam > 0.14 {
			t.Fatalf("style=%s normal seamlessEdgeDiff=%.4f > 0.14", style, normSeam)
		}
	}
}

func TestTexIceGlacierDeterminismAndSeedVariation(t *testing.T) {
	spec, _ := ticglResolveStyle("fractured-lake")
	opts := ticglOptions{
		Style:  "fractured-lake",
		Width:  64,
		Height: 64,
		Repeat: 4,
		Wear:   0.5,
		Seed:   777,
	}
	m1 := ticglSynthesize(opts, spec)
	m2 := ticglSynthesize(opts, spec)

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
	m3 := ticglSynthesize(optsDiff, spec)
	if bytes.Equal(m1.albedo.Pix, m3.albedo.Pix) {
		t.Fatal("expected different seed to produce different frozenlake albedo")
	}
}

func TestTexIceGlacierTintWearAndOutputModes(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "arctic_wall.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "ice",
		"-o", prefix,
		"-style", "bubbled-glacier",
		"-size", "48",
		"-repeat", "3",
		"-tint", "#1c6b8c",
		"-wear", "0.65",
		"-seed", "9",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=bubbled-glacier") || !strings.Contains(text, "tint=#1c6b8c") || !strings.Contains(text, "wear=0.65") {
		t.Fatalf("unexpected text stdout: %q", text)
	}

	albedoPath := filepath.Join(dir, "arctic_wall.png")
	for _, p := range []string{
		albedoPath,
		filepath.Join(dir, "arctic_wall_normal.png"),
		filepath.Join(dir, "arctic_wall_roughness.png"),
		filepath.Join(dir, "arctic_wall_ao.png"),
		filepath.Join(dir, "arctic_wall_height.png"),
	} {
		img := ticglTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds=%v, want 48x48", p, img.Bounds())
		}
	}

	// Verify cyan-blue tint dominates over red in albedo.
	albedo := ticglTestDecodePNG(t, albedoPath)
	var sumR, sumB float64
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			r, _, b, _ := albedo.At(x, y).RGBA()
			sumR += float64(r >> 8)
			sumB += float64(b >> 8)
		}
	}
	if sumB <= sumR*1.25 {
		t.Fatalf("expected teal-blue tint #1c6b8c to dominate red: R=%.0f B=%.0f", sumR, sumB)
	}
}

func TestTexIceGlacierCLIValidationErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "ice")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "ice", "-json"}},
		{"positional-arg", []string{"gen", "tex", "ice", "-o", out, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "ice", "-o", out, "-style", "slush", "-json"}},
		{"bad-tint-short", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-tint", "#fff", "-json"}},
		{"bad-tint-hex", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-tint", "#zzzzzz", "-json"}},
		{"size-too-small", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-size", "8192", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-repeat", "128", "-json"}},
		{"wear-negative", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "ice", "-style", "bubbled-glacier", "-o", out, "-wear", "1.5", "-json"}},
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

func ticglTestDecodePNG(t *testing.T, path string) image.Image {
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

func ticglTestImageVariance(img image.Image) float64 {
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
