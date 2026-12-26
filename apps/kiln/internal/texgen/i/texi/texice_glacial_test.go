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

func TestTexGlacierCLIAllStylesAndMaps(t *testing.T) {
	dir := t.TempDir()
	lumaByStyle := make(map[string]float64, len(tglcrValidStyles))
	aoByStyle := make(map[string]float64, len(tglcrValidStyles))

	for _, style := range tglcrValidStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "glacier_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "ice",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "4",
				"-wear", "0.35",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("style %s: exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 4 || doc.Tint != "glacial" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.12", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.03 || doc.MeanLuminance >= 0.96 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.04 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}
			if doc.MeanAO <= 0.10 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}

			lumaByStyle[style] = doc.MeanLuminance
			aoByStyle[style] = doc.MeanAO

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height}
			for _, p := range paths {
				img := tglcrTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tglcrTestHasVariation(img) {
					t.Fatalf("%s is unexpectedly constant/uniform", p)
				}
			}

			// Tangent-space normal map must face +Z (B >= 128 everywhere, mean B >= 180).
			normImg := tglcrTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					b8 := b >> 8
					if b8 < 128 {
						t.Fatalf("style %s: inverted normal Z=%d at (%d,%d)", style, b8, x, y)
					}
					sumB += float64(b8)
				}
			}
			if meanB := sumB / (64 * 64); meanB < 180 {
				t.Fatalf("style %s: normal mean B=%.2f, want >= 180", style, meanB)
			}
		})
	}

	if lumaByStyle["black-ice"] >= lumaByStyle["blueice"] {
		t.Fatalf("expected black-ice frozenlake (%.4f) to be darker than blueice (%.4f)",
			lumaByStyle["black-ice"], lumaByStyle["blueice"])
	}
	if aoByStyle["crevasse"] >= aoByStyle["black-ice"] {
		t.Fatalf("expected deep crevasse meanAO (%.4f) to be lower than flat frozenlake (%.4f)",
			aoByStyle["crevasse"], aoByStyle["black-ice"])
	}
}

func TestTexGlacierSeamlessTilingAndExactPeriodicity(t *testing.T) {
	_, tintRGB, err := tglcrParseTint("glacial")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	for _, style := range tglcrValidStyles {
		opts := tglcrOptions{
			Style:   style,
			Width:   128,
			Height:  128,
			Repeat:  4,
			Tint:    "glacial",
			TintRGB: tintRGB,
			Wear:    0.4,
			Seed:    77,
		}

		// Exact mathematical periodicity at U=0 vs U=1 and V=0 vs V=1.
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			sX0 := tglcrEvaluatePixel(0.0, coord, opts)
			sX1 := tglcrEvaluatePixel(1.0, coord, opts)
			if math.Abs(sX0.height-sX1.height) > 1e-9 ||
				math.Abs(sX0.rough-sX1.rough) > 1e-9 ||
				math.Abs(sX0.cavity-sX1.cavity) > 1e-9 ||
				math.Abs(sX0.albedo.r-sX1.albedo.r) > 1e-9 ||
				math.Abs(sX0.albedo.g-sX1.albedo.g) > 1e-9 ||
				math.Abs(sX0.albedo.b-sX1.albedo.b) > 1e-9 {
				t.Fatalf("style %s: X seam mismatch at v=%.4f", style, coord)
			}

			sY0 := tglcrEvaluatePixel(coord, 0.0, opts)
			sY1 := tglcrEvaluatePixel(coord, 1.0, opts)
			if math.Abs(sY0.height-sY1.height) > 1e-9 ||
				math.Abs(sY0.rough-sY1.rough) > 1e-9 ||
				math.Abs(sY0.cavity-sY1.cavity) > 1e-9 ||
				math.Abs(sY0.albedo.r-sY1.albedo.r) > 1e-9 ||
				math.Abs(sY0.albedo.g-sY1.albedo.g) > 1e-9 ||
				math.Abs(sY0.albedo.b-sY1.albedo.b) > 1e-9 {
				t.Fatalf("style %s: Y seam mismatch at u=%.4f", style, coord)
			}
		}

		m := tglcrSynthesize(opts)
		if m.seamDiff > 0.08 {
			t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.08", style, m.seamDiff)
		}
		if normSeam := tglcrSeamlessEdgeDiff(m.normal); normSeam > 0.14 {
			t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, normSeam)
		}
	}
}

func TestTexGlacierDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "ice",
			"-o", outDir,
			"-style", "blueice",
			"-size", "48",
			"-repeat", "3",
			"-wear", "0.45",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
		out := make(map[string][]byte, len(files))
		for _, name := range files {
			b, err := os.ReadFile(filepath.Join(outDir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			out[name] = b
		}
		return out
	}

	dirA := filepath.Join(t.TempDir(), "runA")
	dirB := filepath.Join(t.TempDir(), "runB")
	dirC := filepath.Join(t.TempDir(), "runC")
	for _, d := range []string{dirA, dirB, dirC} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	a := runOnce(dirA, "42")
	b := runOnce(dirB, "42")
	c := runOnce(dirC, "999")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatal("expected different seeds to produce different albedo maps")
	}
}

func TestTexGlacierTintsWearAndOutputModes(t *testing.T) {
	_, glacialRGB, _ := tglcrParseTint("glacial")
	lowWear := tglcrSynthesize(tglcrOptions{
		Style:   "black-ice",
		Width:   48,
		Height:  48,
		Repeat:  3,
		Tint:    "glacial",
		TintRGB: glacialRGB,
		Wear:    0.05,
		Seed:    42,
	})
	highWear := tglcrSynthesize(tglcrOptions{
		Style:   "black-ice",
		Width:   48,
		Height:  48,
		Repeat:  3,
		Tint:    "glacial",
		TintRGB: glacialRGB,
		Wear:    0.85,
		Seed:    42,
	})
	if highWear.meanRough <= lowWear.meanRough+0.15 {
		t.Fatalf("expected high wear roughness (%.4f) > low wear roughness (%.4f) + 0.15",
			highWear.meanRough, lowWear.meanRough)
	}

	// Verify hex tint and the .png path of the albedo + plain text output.
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "ice.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "ice",
		"-o", outPNG,
		"-style", "crevasse",
		"-size", "32",
		"-repeat", "2",
		"-tint", "#44bbee",
		"-wear", "0.5",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("hex tint run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=crevasse") || !strings.Contains(stdout.String(), "tint=#44bbee") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, suffix := range []string{".png", "_normal.png", "_roughness.png", "_ao.png", "_height.png"} {
		if _, err := os.Stat(filepath.Join(dir, "ice"+suffix)); err != nil {
			t.Fatalf("expected ice%s: %v", suffix, err)
		}
	}
}

func TestTexGlacierCLIValidationErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "glacier")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "ice", "-json"}},
		{"positional-arg", []string{"gen", "tex", "ice", "-o", out, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "ice", "-o", out, "-style", "lava", "-json"}},
		{"bad-tint", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-tint", "magenta", "-json"}},
		{"bad-hex-tint", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-tint", "#zzzzzz", "-json"}},
		{"small-size", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-size", "8", "-json"}},
		{"large-size", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-size", "8192", "-json"}},
		{"small-repeat", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-repeat", "0", "-json"}},
		{"large-repeat", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-repeat", "64", "-json"}},
		{"negative-wear", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-wear", "-0.1", "-json"}},
		{"high-wear", []string{"gen", "tex", "ice", "-style", "blueice", "-o", out, "-wear", "1.5", "-json"}},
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

func tglcrTestDecodePNG(t *testing.T, path string) image.Image {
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

func tglcrTestHasVariation(img image.Image) bool {
	b := img.Bounds()
	r0, g0, b0, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != r0 || g != g0 || bl != b0 {
				return true
			}
		}
	}
	return false
}
