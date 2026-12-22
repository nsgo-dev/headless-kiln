package texst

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

func TestTexStoneWallCLIAllPresetsAndMaps(t *testing.T) {
	lumaByPreset := make(map[string]float64, len(txswValidPresets))

	for _, preset := range txswValidPresets {
		t.Run(preset, func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), preset)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "stonewall",
				"-out", outDir,
				"-preset", preset,
				"-size", "64",
				"-rows", "6",
				"-mortar", "0.05",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("Run(%s) exit=%d, want %d; stderr=%s stdout=%s", preset, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				Height           string  `json:"height"`
				AO               string  `json:"ao"`
				Preset           string  `json:"preset"`
				Size             int     `json:"size"`
				Rows             int     `json:"rows"`
				Mortar           float64 `json:"mortar"`
				Moss             float64 `json:"moss"`
				Weathering       float64 `json:"weathering"`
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
			if doc.Preset != preset || doc.Size != 64 || doc.Rows != 6 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.Output != doc.Albedo {
				t.Fatalf("output=%q, want albedo=%q", doc.Output, doc.Albedo)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("preset=%s seamlessEdgeDiff=%.4f exceeds 0.08", preset, doc.SeamlessEdgeDiff)
			}
			if doc.MeanAO <= 0.1 || doc.MeanAO > 1.0 {
				t.Fatalf("preset=%s meanAO=%.4f out of plausible range", preset, doc.MeanAO)
			}
			if doc.MeanRoughness <= 0.1 || doc.MeanRoughness > 1.0 {
				t.Fatalf("preset=%s meanRoughness=%.4f out of plausible range", preset, doc.MeanRoughness)
			}

			lumaByPreset[preset] = doc.MeanLuminance

			for _, p := range []string{doc.Albedo, doc.Normal, doc.Roughness, doc.Height, doc.AO} {
				img := txswTestDecodePNG(t, p)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}

			// Verify tangent-space normal map faces predominantly +Z (B > 128).
			normImg := txswTestDecodePNG(t, doc.Normal)
			var sumB float64
			for y := 0; y < 64; y++ {
				for x := 0; x < 64; x++ {
					_, _, b, _ := normImg.At(x, y).RGBA()
					sumB += float64(b >> 8)
				}
			}
			meanB := sumB / (64 * 64)
			if meanB < 180 {
				t.Fatalf("preset=%s normal map mean B=%.2f, want >= 180 (+Z facing)", preset, meanB)
			}
		})
	}

	if lumaByPreset["basalt"] >= lumaByPreset["sandstone"] {
		t.Fatalf("expected basalt (%.4f) to be darker than sandstone (%.4f)", lumaByPreset["basalt"], lumaByPreset["sandstone"])
	}
	if lumaByPreset["dungeon"] >= lumaByPreset["castle"] {
		t.Fatalf("expected dungeon (%.4f) to be darker than castle (%.4f)", lumaByPreset["dungeon"], lumaByPreset["castle"])
	}
}

func TestTexStoneWallCLIFilePrefixAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPNG := filepath.Join(dir, "wall.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "stonewall",
		"-out", outPNG,
		"-preset", "ruin",
		"-size", "48",
		"-rows", "4",
		"-moss", "0.65",
		"-weathering", "0.85",
		"-seed", "7",
	}, strings.NewReader(""), &stdout, &stderr)

	if code != ExitOK {
		t.Fatalf("Run exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	text := stdout.String()
	if !strings.Contains(text, "preset=ruin") || !strings.Contains(text, "moss=0.65") || !strings.Contains(text, "weathering=0.85") {
		t.Fatalf("unexpected text output: %s", text)
	}

	expected := []string{
		outPNG,
		filepath.Join(dir, "wall_normal.png"),
		filepath.Join(dir, "wall_roughness.png"),
		filepath.Join(dir, "wall_height.png"),
		filepath.Join(dir, "wall_ao.png"),
	}
	for _, p := range expected {
		img := txswTestDecodePNG(t, p)
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("%s bounds = %v, want 48x48", p, img.Bounds())
		}
	}
}

func TestTexStoneWallDeterminismAndSeedVariation(t *testing.T) {
	runOnce := func(outDir string, seed string) map[string][]byte {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "stonewall",
			"-out", outDir,
			"-preset", "dungeon",
			"-size", "48",
			"-rows", "5",
			"-mortar", "0.04",
			"-moss", "0.4",
			"-weathering", "0.5",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run(seed=%s) exit=%d; stderr=%s", seed, code, stderr.String())
		}
		files := []string{"albedo.png", "normal.png", "roughness.png", "height.png", "ao.png"}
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

func TestTexStoneWallExactPeriodicity(t *testing.T) {
	for _, preset := range txswValidPresets {
		spec, err := txswResolvePreset(preset)
		if err != nil {
			t.Fatalf("resolve %s: %v", preset, err)
		}
		opts := txswOptions{
			Preset:     preset,
			Size:       64,
			Rows:       6,
			Mortar:     0.05,
			Moss:       0.35,
			Weathering: 0.55,
			Seed:       123,
		}
		for i := 0; i < 16; i++ {
			coord := (float64(i) + 0.5) / 16.0
			c0, h0, r0, m0 := txswEvaluatePixel(0.0, coord, opts, spec)
			c1, h1, r1, m1 := txswEvaluatePixel(1.0, coord, opts, spec)
			if math.Abs(h0-h1) > 1e-9 || math.Abs(r0-r1) > 1e-9 || math.Abs(m0-m1) > 1e-9 ||
				math.Abs(c0.r-c1.r) > 1e-9 || math.Abs(c0.g-c1.g) > 1e-9 || math.Abs(c0.b-c1.b) > 1e-9 {
				t.Fatalf("preset=%s X seam mismatch at v=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", preset, coord, h0, h1, r0, r1)
			}

			cv0, hv0, rv0, mv0 := txswEvaluatePixel(coord, 0.0, opts, spec)
			cv1, hv1, rv1, mv1 := txswEvaluatePixel(coord, 1.0, opts, spec)
			if math.Abs(hv0-hv1) > 1e-9 || math.Abs(rv0-rv1) > 1e-9 || math.Abs(mv0-mv1) > 1e-9 ||
				math.Abs(cv0.r-cv1.r) > 1e-9 || math.Abs(cv0.g-cv1.g) > 1e-9 || math.Abs(cv0.b-cv1.b) > 1e-9 {
				t.Fatalf("preset=%s Y seam mismatch at u=%.4f: h=(%.6f,%.6f) r=(%.6f,%.6f)", preset, coord, hv0, hv1, rv0, rv1)
			}
		}
	}
}

func TestTexStoneWallCLIValidationErrors(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "stonewall", "-json"}},
		{"positional-arg", []string{"gen", "tex", "stonewall", "-out", outDir, "extra", "-json"}},
		{"bad-preset", []string{"gen", "tex", "stonewall", "-out", outDir, "-preset", "marble", "-json"}},
		{"size-too-small", []string{"gen", "tex", "stonewall", "-out", outDir, "-size", "8", "-json"}},
		{"size-too-large", []string{"gen", "tex", "stonewall", "-out", outDir, "-size", "4096", "-json"}},
		{"rows-too-small", []string{"gen", "tex", "stonewall", "-out", outDir, "-rows", "1", "-json"}},
		{"rows-too-large", []string{"gen", "tex", "stonewall", "-out", outDir, "-rows", "64", "-json"}},
		{"mortar-too-small", []string{"gen", "tex", "stonewall", "-out", outDir, "-mortar", "0.001", "-json"}},
		{"mortar-too-large", []string{"gen", "tex", "stonewall", "-out", outDir, "-mortar", "0.5", "-json"}},
		{"moss-negative", []string{"gen", "tex", "stonewall", "-out", outDir, "-moss", "-0.1", "-json"}},
		{"moss-over-one", []string{"gen", "tex", "stonewall", "-out", outDir, "-moss", "1.5", "-json"}},
		{"weathering-negative", []string{"gen", "tex", "stonewall", "-out", outDir, "-weathering", "-0.2", "-json"}},
		{"weathering-over-one", []string{"gen", "tex", "stonewall", "-out", outDir, "-weathering", "1.2", "-json"}},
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

func txswTestDecodePNG(t *testing.T, path string) image.Image {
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
