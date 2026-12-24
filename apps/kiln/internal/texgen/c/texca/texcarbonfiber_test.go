package texca

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCarbonFiberCLIJSONAndAllPresets(t *testing.T) {
	dir := t.TempDir()
	meanRoughByPreset := make(map[string]float64, len(txcfPresets))
	meanLumaByPreset := make(map[string]float64, len(txcfPresets))

	for _, preset := range txcfPresets {
		t.Run(preset, func(t *testing.T) {
			prefix := filepath.Join(dir, "cf_"+preset)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "carbonfiber",
				"-o", prefix,
				"-preset", preset,
				"-size", "64",
				"-cells", "2",
				"-seed", "101",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)

			if code != ExitOK {
				t.Fatalf("preset %s: exit=%d, want %d; stderr=%s stdout=%s", preset, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				OutPrefix        string  `json:"outPrefix"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				Roughness        string  `json:"roughness"`
				Metallic         string  `json:"metallic"`
				Height           string  `json:"height"`
				AO               string  `json:"ao"`
				Size             int     `json:"size"`
				Preset           string  `json:"preset"`
				Cells            int     `json:"cells"`
				Gloss            float64 `json:"gloss"`
				Tint             string  `json:"tint"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected JSON envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Preset != preset || doc.Cells != 2 || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if preset == "tinted" && doc.Tint != "red" {
				t.Fatalf("tinted preset should default tint to red, got %q", doc.Tint)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("preset %s: seamlessEdgeDiff=%.4f exceeds 0.08", preset, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.01 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("preset %s: meanLuminance=%.4f out of plausible range", preset, doc.MeanLuminance)
			}

			meanRoughByPreset[preset] = doc.MeanRoughness
			meanLumaByPreset[preset] = doc.MeanLuminance

			paths := []string{doc.Albedo, doc.Normal, doc.Roughness, doc.Metallic, doc.Height, doc.AO}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("open %s: %v", p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s: %v", p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
				}
			}
		})
	}

	if meanRoughByPreset["dry"] <= meanRoughByPreset["twill"]+0.2 {
		t.Fatalf("expected dry carbon roughness (%.4f) to be clearly higher than glossy twill (%.4f)",
			meanRoughByPreset["dry"], meanRoughByPreset["twill"])
	}
	if meanLumaByPreset["kevlar"] <= meanLumaByPreset["twill"]+0.08 {
		t.Fatalf("expected kevlar hybrid luminance (%.4f) to be brighter than charcoal twill (%.4f)",
			meanLumaByPreset["kevlar"], meanLumaByPreset["twill"])
	}
}

func TestTexCarbonFiberDeterminismAndSeedVariation(t *testing.T) {
	opts := txcfOptions{
		Width:  64,
		Height: 64,
		Preset: "forged",
		Cells:  4,
		Gloss:  0.88,
		Tint:   "charcoal",
		Seed:   777,
	}
	m1 := txcfSynthesize(opts)
	m2 := txcfSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 778
	m3 := txcfSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different forged carbon albedo")
	}
}

func TestTexCarbonFiberTintsAndGloss(t *testing.T) {
	for _, tint := range txcfTints {
		m := txcfSynthesize(txcfOptions{
			Width:  32,
			Height: 32,
			Preset: "tinted",
			Cells:  2,
			Gloss:  0.9,
			Tint:   tint,
			Seed:   42,
		})
		var sumR, sumG, sumB float64
		for i := 0; i < len(m.Albedo.Pix); i += 4 {
			sumR += float64(m.Albedo.Pix[i])
			sumG += float64(m.Albedo.Pix[i+1])
			sumB += float64(m.Albedo.Pix[i+2])
		}
		switch tint {
		case "red":
			if sumR <= sumG*1.4 || sumR <= sumB*1.4 {
				t.Fatalf("red tint did not dominate R channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "blue":
			if sumB <= sumR*1.4 || sumB <= sumG*1.2 {
				t.Fatalf("blue tint did not dominate B channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "green":
			if sumG <= sumR*1.4 || sumG <= sumB*1.2 {
				t.Fatalf("green tint did not dominate G channel: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		case "gold":
			if sumR <= sumB*1.5 || sumG <= sumB*1.3 {
				t.Fatalf("gold tint did not dominate R/G over B: R=%.0f G=%.0f B=%.0f", sumR, sumG, sumB)
			}
		}
	}

	lowGloss := txcfSynthesize(txcfOptions{Width: 32, Height: 32, Preset: "twill", Cells: 2, Gloss: 0.1, Tint: "charcoal", Seed: 42})
	highGloss := txcfSynthesize(txcfOptions{Width: 32, Height: 32, Preset: "twill", Cells: 2, Gloss: 0.95, Tint: "charcoal", Seed: 42})
	if lowGloss.MeanRoughness <= highGloss.MeanRoughness+0.3 {
		t.Fatalf("expected low gloss roughness (%.4f) > high gloss roughness (%.4f)", lowGloss.MeanRoughness, highGloss.MeanRoughness)
	}
}

func TestTexCarbonFiberSeamlessTileability(t *testing.T) {
	for _, preset := range txcfPresets {
		m := txcfSynthesize(txcfOptions{
			Width:  128,
			Height: 128,
			Preset: preset,
			Cells:  4,
			Gloss:  txcfPresetDefaultGloss(preset),
			Tint:   "charcoal",
			Seed:   42,
		})
		if m.SeamlessEdgeDiff > 0.06 {
			t.Fatalf("preset %s: albedo seamlessEdgeDiff=%.4f > 0.06", preset, m.SeamlessEdgeDiff)
		}
		normalSeam := txcfSeamlessEdgeDiff(m.Normal)
		if normalSeam > 0.12 {
			t.Fatalf("preset %s: normal seamlessEdgeDiff=%.4f > 0.12", preset, normalSeam)
		}
		// Verify tangent-space normals always point outward (B > 127).
		for i := 0; i < len(m.Normal.Pix); i += 4 {
			if m.Normal.Pix[i+2] < 128 {
				t.Fatalf("preset %s: found inverted normal Z=%d at pixel %d", preset, m.Normal.Pix[i+2], i/4)
			}
		}
	}
}

func TestTexCarbonFiberOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "carbonfiber",
		"-o", outDir,
		"-preset", "plain",
		"-size", "32",
		"-cells", "2",
		"-gloss", "0.75",
		"-tint", "blue",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "preset=plain") || !strings.Contains(stdout.String(), "tint=blue") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "metallic.png", "height.png", "ao.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "panel.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "carbonfiber",
		"-o", pngPath,
		"-size", "32",
		"-cells", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "panel_albedo.png")); err != nil {
		t.Fatalf("expected panel_albedo.png: %v", err)
	}
}

func TestTexCarbonFiberCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cf")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "carbonfiber", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "carbonfiber", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-preset", []string{"gen", "tex", "carbonfiber", "-o", out, "-preset", "wood", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "carbonfiber", "-o", out, "-tint", "purple", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "carbonfiber", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "carbonfiber", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-cells", []string{"gen", "tex", "carbonfiber", "-o", out, "-cells", "1", "-json"}, ExitUsage},
		{"large-cells", []string{"gen", "tex", "carbonfiber", "-o", out, "-cells", "128", "-json"}, ExitUsage},
		{"negative-gloss", []string{"gen", "tex", "carbonfiber", "-o", out, "-gloss", "-0.1", "-json"}, ExitUsage},
		{"high-gloss", []string{"gen", "tex", "carbonfiber", "-o", out, "-gloss", "1.5", "-json"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s stdout=%s)", tc.name, code, tc.wantCode, stderr.String(), stdout.String())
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
