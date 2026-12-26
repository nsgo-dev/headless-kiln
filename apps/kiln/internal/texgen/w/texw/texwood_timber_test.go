package texw

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWoodTimberCLIAllPresetsAndPBRMaps(t *testing.T) {
	meanLuma := make(map[string]float64)
	meanRough := make(map[string]float64)

	for _, preset := range txwgPresetOrder {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, preset+".png")

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "wood", "-pattern", "timber",
				"-o", out,
				"-finish", preset,
				"-size", "64",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s: exit=%d want %d; stderr=%s stdout=%s", preset, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				OutNormal        string  `json:"outNormal"`
				OutRoughness     string  `json:"outRoughness"`
				OutHeight        string  `json:"outHeight"`
				OutAO            string  `json:"outAO"`
				Size             int     `json:"size"`
				Preset           string  `json:"preset"`
				Rings            float64 `json:"rings"`
				Knots            int     `json:"knots"`
				Varnish          float64 `json:"varnish"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanRoughness    float64 `json:"meanRoughness"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal JSON: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Size != 64 || doc.Preset != preset || doc.Seed != 42 {
				t.Fatalf("unexpected metadata: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.09 {
				t.Fatalf("preset %s: seamlessEdgeDiff=%.4f exceeds 0.09", preset, doc.SeamlessEdgeDiff)
			}

			meanLuma[preset] = doc.MeanLuminance
			meanRough[preset] = doc.MeanRoughness

			for _, p := range []string{doc.Output, doc.OutNormal, doc.OutRoughness, doc.OutHeight, doc.OutAO} {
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
					t.Fatalf("%s bounds=%v, want 64x64", p, img.Bounds())
				}
			}
		})
	}

	if meanLuma["pine"] <= meanLuma["charred"] {
		t.Fatalf("expected pine luminance (%.4f) > charred luminance (%.4f)", meanLuma["pine"], meanLuma["charred"])
	}
	if meanRough["mahogany"] >= meanRough["driftwood"] {
		t.Fatalf("expected mahogany roughness (%.4f) < driftwood roughness (%.4f)", meanRough["mahogany"], meanRough["driftwood"])
	}
}

func TestTexWoodTimberDeterminismAndSeedVariation(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	dir3 := t.TempDir()

	runOne := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "wood", "-pattern", "timber",
			"-o", out,
			"-finish", "walnut",
			"-size", "64",
			"-rings", "14",
			"-knots", "3",
			"-varnish", "0.4",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("Run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=walnut") || !strings.Contains(stdout.String(), "knots=3") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}

	p1 := filepath.Join(dir1, "walnut.png")
	p2 := filepath.Join(dir2, "walnut.png")
	p3 := filepath.Join(dir3, "walnut.png")

	runOne(p1, "123")
	runOne(p2, "123")
	runOne(p3, "999")

	for _, suffix := range []string{".png", "_normal.png", "_roughness.png", "_height.png", "_ao.png"} {
		a, err := os.ReadFile(strings.TrimSuffix(p1, ".png") + suffix)
		if err != nil {
			t.Fatalf("read %s: %v", suffix, err)
		}
		b, err := os.ReadFile(strings.TrimSuffix(p2, ".png") + suffix)
		if err != nil {
			t.Fatalf("read %s: %v", suffix, err)
		}
		if !bytes.Equal(a, b) {
			t.Fatalf("non-deterministic output for %s", suffix)
		}
	}

	b1, _ := os.ReadFile(p1)
	b3, _ := os.ReadFile(p3)
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seeds to produce different albedo PNG bytes")
	}
}

func TestTexWoodTimberFlagsAffectOutput(t *testing.T) {
	spec := txwgPresets["oak"]

	lowVarnish := txwgSynthesize(txwgOptions{
		Width: 64, Height: 64, Preset: "oak", Rings: 12, Knots: 2, Varnish: 0.0, Seed: 7,
	}, spec)
	highVarnish := txwgSynthesize(txwgOptions{
		Width: 64, Height: 64, Preset: "oak", Rings: 12, Knots: 2, Varnish: 0.95, Seed: 7,
	}, spec)
	if highVarnish.MeanRoughness >= lowVarnish.MeanRoughness {
		t.Fatalf("expected high varnish roughness (%.4f) < low varnish roughness (%.4f)", highVarnish.MeanRoughness, lowVarnish.MeanRoughness)
	}

	noKnots := txwgSynthesize(txwgOptions{
		Width: 64, Height: 64, Preset: "pine", Rings: 8, Knots: 0, Varnish: 0.2, Seed: 11,
	}, txwgPresets["pine"])
	manyKnots := txwgSynthesize(txwgOptions{
		Width: 64, Height: 64, Preset: "pine", Rings: 8, Knots: 6, Varnish: 0.2, Seed: 11,
	}, txwgPresets["pine"])
	if bytes.Equal(noKnots.Albedo.Pix, manyKnots.Albedo.Pix) {
		t.Fatalf("expected knots=6 to differ from knots=0")
	}
	if manyKnots.MeanLuminance >= noKnots.MeanLuminance {
		t.Fatalf("expected dark knots to lower mean luminance (knots=6: %.4f, knots=0: %.4f)", manyKnots.MeanLuminance, noKnots.MeanLuminance)
	}
}

func TestTexWoodTimberOutputPathPrefixAndAlbedoSuffix(t *testing.T) {
	dir := t.TempDir()

	// Prefix without .png extension.
	prefix := filepath.Join(dir, "beam")
	a, n, r, h, ao := txwgResolvePaths(prefix)
	if a != filepath.Join(prefix, "albedo.png") || n != filepath.Join(prefix, "normal.png") || r != filepath.Join(prefix, "roughness.png") || h != filepath.Join(prefix, "height.png") || ao != filepath.Join(prefix, "ao.png") {
		t.Fatalf("unexpected prefix paths: %s %s %s %s %s", a, n, r, h, ao)
	}

	// Explicit _albedo.png avoids double suffix.
	albedoIn := filepath.Join(dir, "plank_albedo.png")
	a2, n2, r2, h2, ao2 := txwgResolvePaths(albedoIn)
	if a2 != albedoIn || n2 != filepath.Join(dir, "plank_normal.png") || r2 != filepath.Join(dir, "plank_roughness.png") || h2 != filepath.Join(dir, "plank_height.png") || ao2 != filepath.Join(dir, "plank_ao.png") {
		t.Fatalf("unexpected _albedo.png paths: %s %s %s %s %s", a2, n2, r2, h2, ao2)
	}
}

func TestTexWoodTimberCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.png")

	cases := []struct {
		name string
		args []string
	}{
		{"missing-out", []string{"gen", "tex", "wood", "-pattern", "timber", "-json"}},
		{"positional-arg", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "extra", "-json"}},
		{"bad-finish", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-finish", "bamboo", "-json"}},
		{"small-size", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-size", "8", "-json"}},
		{"large-size", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-size", "8192", "-json"}},
		{"low-rings", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-rings", "0.5", "-json"}},
		{"high-rings", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-rings", "99", "-json"}},
		{"neg-knots", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-knots", "-1", "-json"}},
		{"too-many-knots", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-knots", "7", "-json"}},
		{"low-varnish", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-varnish", "-0.1", "-json"}},
		{"high-varnish", []string{"gen", "tex", "wood", "-pattern", "timber", "-o", out, "-varnish", "1.5", "-json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d want %d (stderr=%s stdout=%s)", tc.name, code, ExitUsage, stderr.String(), stdout.String())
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

func TestTexWoodTimberWxH(t *testing.T) {
	prefix := filepath.Join(t.TempDir(), "beam")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "tex", "wood", "-pattern", "timber", "-size", "64x32", "-o", prefix}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit=%d, stderr=%s", code, stderr.String())
	}
	for _, suffix := range []string{"albedo.png", "normal.png", "roughness.png", "height.png", "ao.png"} {
		f, err := os.Open(filepath.Join(prefix, suffix))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != 64 || cfg.Height != 32 {
			t.Errorf("%s is %dx%d, want 64x32", suffix, cfg.Width, cfg.Height)
		}
	}
}
