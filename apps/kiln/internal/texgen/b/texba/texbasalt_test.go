package texba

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

func TestTexBasaltCLIAllStylesAndMaps(t *testing.T) {
	albedoBytes := make(map[string][]byte, len(tbsltValidStyles))

	for _, style := range tbsltValidStyles {
		t.Run(style, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "basalt",
				"-out", outDir,
				"-style", style,
				"-size", "64",
				"-repeat", "3",
				"-tint", "charcoal",
				"-wear", "0.4",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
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
			if doc.Style != style || doc.Size != 64 || doc.Repeat != 3 || doc.Tint != "charcoal" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style=%s seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("style=%s meanAO=%.4f out of plausible range", style, doc.MeanAO)
			}
			if doc.MeanRoughness <= 0.1 || doc.MeanRoughness > 1.0 {
				t.Fatalf("style=%s meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.AO, doc.Height} {
				img := tbsltTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
				if !tbsltTestHasVariation(img) {
					t.Fatalf("%s appears flat/constant", p)
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 180).
			normImg := tbsltTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					sumB += float64(b >> 8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 180 {
				t.Fatalf("style=%s normal map mean B=%.2f, want >= 180 (+Z facing)", style, meanB)
			}

			raw, err := os.ReadFile(doc.Albedo)
			if err != nil {
				t.Fatalf("read albedo: %v", err)
			}
			albedoBytes[style] = raw
		})
	}

	if bytes.Equal(albedoBytes["columnar"], albedoBytes["vesicular"]) ||
		bytes.Equal(albedoBytes["columnar"], albedoBytes["cliff"]) ||
		bytes.Equal(albedoBytes["vesicular"], albedoBytes["cliff"]) {
		t.Fatalf("expected all three basalt styles to produce distinct albedo textures")
	}

	// Verify tints produce expected tonal ordering (obsidian darker than ash).
	lumaForTint := func(tint string) float64 {
		outDir := filepath.Join(t.TempDir(), tint)
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "basalt", "-out", outDir, "-style", "columnar", "-size", "48", "-tint", tint, "-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("tint=%s exit=%d stderr=%s", tint, code, stderr.String())
		}
		var doc struct {
			MeanLuminance float64 `json:"meanLuminance"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal tint=%s: %v", tint, err)
		}
		return doc.MeanLuminance
	}
	if lumaForTint("obsidian") >= lumaForTint("ash") {
		t.Fatalf("expected obsidian tint to be darker than ash tint")
	}
}

func TestTexBasaltCLIFilePrefixAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "basalt.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "basalt",
		"-out", outPNG,
		"-style", "cliff",
		"-size", "48",
		"-repeat", "2",
		"-tint", "mossy",
		"-wear", "0.65",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "style=cliff") || !strings.Contains(text, "tint=mossy") || !strings.Contains(text, "wear=0.65") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "basalt_normal.png"),
		filepath.Join(dir, "basalt_roughness.png"),
		filepath.Join(dir, "basalt_ao.png"),
		filepath.Join(dir, "basalt_height.png"),
	}
	for _, p := range expected {
		img := tbsltTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexBasaltDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "basalt",
			"-out", outDir,
			"-style", "vesicular",
			"-size", "48",
			"-repeat", "3",
			"-tint", "iron",
			"-wear", "0.45",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
		out := make(map[string][]byte, len(files))
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(outDir, f))
			if err != nil {
				t.Fatalf("read %s: %v", f, err)
			}
			out[f] = b
		}
		return out
	}

	a := runOnce(filepath.Join(t.TempDir(), "runA"), "42")
	b := runOnce(filepath.Join(t.TempDir(), "runB"), "42")
	c := runOnce(filepath.Join(t.TempDir(), "runC"), "999")

	for name, ba := range a {
		if !bytes.Equal(ba, b[name]) {
			t.Fatalf("non-deterministic output for %s with identical seed", name)
		}
	}
	if bytes.Equal(a["albedo.png"], c["albedo.png"]) {
		t.Fatalf("expected different seeds to produce different albedo maps")
	}
}

func TestTexBasaltExactPeriodicity(t *testing.T) {
	tint, err := tbsltResolveTint("mossy")
	if err != nil {
		t.Fatalf("resolve tint: %v", err)
	}

	for _, style := range tbsltValidStyles {
		opts := tbsltOptions{
			Style:  style,
			Size:   64,
			Repeat: 3,
			Tint:   tint.name,
			Wear:   0.5,
			Seed:   123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0

			s0 := tbsltEvaluatePixel(0.0, coord, opts, tint)
			s1 := tbsltEvaluatePixel(1.0, coord, opts, tint)
			if math.Abs(s0.height-s1.height) > 1e-9 ||
				math.Abs(s0.roughness-s1.roughness) > 1e-9 ||
				math.Abs(s0.cavity-s1.cavity) > 1e-9 ||
				math.Abs(s0.color.r-s1.color.r) > 1e-9 ||
				math.Abs(s0.color.g-s1.color.g) > 1e-9 ||
				math.Abs(s0.color.b-s1.color.b) > 1e-9 {
				t.Fatalf("style=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, s0.height, s1.height, s0.roughness, s1.roughness)
			}

			sv0 := tbsltEvaluatePixel(coord, 0.0, opts, tint)
			sv1 := tbsltEvaluatePixel(coord, 1.0, opts, tint)
			if math.Abs(sv0.height-sv1.height) > 1e-9 ||
				math.Abs(sv0.roughness-sv1.roughness) > 1e-9 ||
				math.Abs(sv0.cavity-sv1.cavity) > 1e-9 ||
				math.Abs(sv0.color.r-sv1.color.r) > 1e-9 ||
				math.Abs(sv0.color.g-sv1.color.g) > 1e-9 ||
				math.Abs(sv0.color.b-sv1.color.b) > 1e-9 {
				t.Fatalf("style=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", style, coord, sv0.height, sv1.height, sv0.roughness, sv1.roughness)
			}
		}
	}
}

func TestTexBasaltCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "basalt", "-json"}},
		{"positional-arg", []string{"gen", "tex", "basalt", "-out", outDir, "extra", "-json"}},
		{"bad-style", []string{"gen", "tex", "basalt", "-out", outDir, "-style", "granite", "-json"}},
		{"bad-tint", []string{"gen", "tex", "basalt", "-out", outDir, "-tint", "neon", "-json"}},
		{"size-too-small", []string{"gen", "tex", "basalt", "-out", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "basalt", "-out", outDir, "-size", "4096", "-json"}},
		{"repeat-too-small", []string{"gen", "tex", "basalt", "-out", outDir, "-repeat", "0", "-json"}},
		{"repeat-too-large", []string{"gen", "tex", "basalt", "-out", outDir, "-repeat", "32", "-json"}},
		{"wear-negative", []string{"gen", "tex", "basalt", "-out", outDir, "-wear", "-0.1", "-json"}},
		{"wear-over-one", []string{"gen", "tex", "basalt", "-out", outDir, "-wear", "1.5", "-json"}},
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

func tbsltTestDecodePNG(t *testing.T, path string) image.Image {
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

func tbsltTestHasVariation(img image.Image) bool {
	b := img.Bounds()
	firstR, firstG, firstB, _ := img.At(b.Min.X, b.Min.Y).RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != firstR || g != firstG || bl != firstB {
				return true
			}
		}
	}
	return false
}
