package texco

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCopperAllPresetsAndSeamless(t *testing.T) {
	for _, preset := range txcpPresetNames {
		t.Run(preset, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, preset+".png")

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "copper",
				"-o", out,
				"-style", preset,
				"-size", "64",
				"-scale", "1.0",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s: exit=%d want=%d stderr=%s stdout=%s", preset, code, ExitOK, stderr.String(), stdout.String())
			}

			var doc struct {
				OK               bool    `json:"ok"`
				Command          string  `json:"command"`
				Output           string  `json:"output"`
				Albedo           string  `json:"albedo"`
				Normal           string  `json:"normal"`
				RoughnessMap     string  `json:"roughnessMap"`
				MetallicMap      string  `json:"metallicMap"`
				HeightMap        string  `json:"heightMap"`
				AOMap            string  `json:"aoMap"`
				Width            int     `json:"width"`
				Height           int     `json:"height"`
				Preset           string  `json:"preset"`
				MeanMetallic     float64 `json:"meanMetallic"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("preset %s: unmarshal JSON: %v\nraw: %s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Preset != preset {
				t.Fatalf("preset %s: unexpected JSON envelope: %+v", preset, doc)
			}
			if doc.Width != 64 || doc.Height != 64 {
				t.Fatalf("preset %s: dims = %dx%d, want 64x64", preset, doc.Width, doc.Height)
			}
			if doc.Output != out || doc.Albedo != out {
				t.Fatalf("preset %s: output=%q albedo=%q want=%q", preset, doc.Output, doc.Albedo, out)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO > 1.0 {
				t.Fatalf("preset %s: meanAO=%.4f out of expected range", preset, doc.MeanAO)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("preset %s: seamlessEdgeDiff=%.4f exceeds threshold 0.08", preset, doc.SeamlessEdgeDiff)
			}

			// Verify all 6 PBR maps decode cleanly as 64x64 PNGs.
			paths := []string{doc.Albedo, doc.Normal, doc.RoughnessMap, doc.MetallicMap, doc.HeightMap, doc.AOMap}
			for _, p := range paths {
				f, err := os.Open(p)
				if err != nil {
					t.Fatalf("preset %s: open %s: %v", preset, p, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("preset %s: decode %s: %v", preset, p, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("preset %s: %s bounds=%v, want 64x64", preset, p, img.Bounds())
				}
			}

			// Verify exact mathematical periodicity of the underlying surface evaluator.
			cfg, _ := txcpLookupPreset(preset)
			opts := txcpOptions{
				preset:    preset,
				width:     64,
				height:    64,
				patina:    cfg.defaultPatina,
				roughness: cfg.defaultRoughness,
				scale:     1.5,
				seed:      42,
			}
			seed := uint64(opts.seed) ^ 0x9e3779b97f4a7c15
			for i := 0; i < 8; i++ {
				tCoord := float64(i) / 8.0
				a := txcpEvalSurface(0.0, tCoord, opts, cfg, seed)
				b := txcpEvalSurface(1.0, tCoord, opts, cfg, seed)
				if math.Abs(a.height-b.height) > 1e-9 || math.Abs(a.patina-b.patina) > 1e-9 {
					t.Fatalf("preset %s: X periodicity broken at v=%.3f: %+v vs %+v", preset, tCoord, a, b)
				}
				c := txcpEvalSurface(tCoord, 0.0, opts, cfg, seed)
				d := txcpEvalSurface(tCoord, 1.0, opts, cfg, seed)
				if math.Abs(c.height-d.height) > 1e-9 || math.Abs(c.patina-d.patina) > 1e-9 {
					t.Fatalf("preset %s: Y periodicity broken at u=%.3f: %+v vs %+v", preset, tCoord, c, d)
				}
			}
		})
	}
}

func TestTexCopperPatinaPhysicalContrast(t *testing.T) {
	clean := txcpSynthesize(txcpOptions{
		preset:    "verdigris",
		width:     64,
		height:    64,
		patina:    0.0,
		roughness: 0.22,
		scale:     1.0,
		seed:      99,
	})
	oxidized := txcpSynthesize(txcpOptions{
		preset:    "verdigris",
		width:     64,
		height:    64,
		patina:    1.0,
		roughness: 0.22,
		scale:     1.0,
		seed:      99,
	})

	if clean.meanPatina != 0 {
		t.Fatalf("clean meanPatina=%.4f, want 0", clean.meanPatina)
	}
	if clean.meanMetallic < 0.85 {
		t.Fatalf("clean copper meanMetallic=%.4f, want >= 0.85", clean.meanMetallic)
	}
	if clean.meanRoughness > 0.40 {
		t.Fatalf("clean copper meanRoughness=%.4f, want <= 0.40", clean.meanRoughness)
	}

	if oxidized.meanPatina < 0.99 {
		t.Fatalf("oxidized meanPatina=%.4f, want >= 0.99", oxidized.meanPatina)
	}
	if oxidized.meanMetallic > 0.15 {
		t.Fatalf("oxidized patina meanMetallic=%.4f, want <= 0.15", oxidized.meanMetallic)
	}
	if oxidized.meanRoughness < 0.78 {
		t.Fatalf("oxidized patina meanRoughness=%.4f, want >= 0.78", oxidized.meanRoughness)
	}
}

func TestTexCopperDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "run1")
	out2 := filepath.Join(dir, "run2")
	out3 := filepath.Join(dir, "run3")

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "copper",
			"-o", out,
			"-style", "hammered",
			"-size", "48",
			"-patina", "0.35",
			"-roughness", "0.25",
			"-scale", "1.2",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s failed: exit=%d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "preset=hammered") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}

	run(out1, "1234")
	run(out2, "1234")
	run(out3, "5678")

	suffixes := []string{"albedo.png", "normal.png", "roughness.png", "metallic.png", "height.png", "ao.png"}
	for _, sfx := range suffixes {
		b1, err := os.ReadFile(filepath.Join(out1, sfx))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(out1, sfx), err)
		}
		b2, err := os.ReadFile(filepath.Join(out2, sfx))
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Join(out2, sfx), err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic output for %s", sfx)
		}
	}

	a1, _ := os.ReadFile(filepath.Join(out1, "albedo.png"))
	a3, _ := os.ReadFile(filepath.Join(out3, "albedo.png"))
	if bytes.Equal(a1, a3) {
		t.Fatalf("different seeds produced identical albedo output")
	}
}

func TestTexCopperCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "copper.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "copper", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "copper", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "copper", "-o", out, "-style", "gold", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "copper", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "copper", "-o", out, "-size", "4096", "-json"}, ExitUsage},
		{"bad-patina-low", []string{"gen", "tex", "copper", "-o", out, "-patina", "-0.1", "-json"}, ExitUsage},
		{"bad-patina-high", []string{"gen", "tex", "copper", "-o", out, "-patina", "1.2", "-json"}, ExitUsage},
		{"bad-roughness", []string{"gen", "tex", "copper", "-o", out, "-roughness", "1.5", "-json"}, ExitUsage},
		{"bad-scale-low", []string{"gen", "tex", "copper", "-o", out, "-scale", "0.1", "-json"}, ExitUsage},
		{"bad-scale-high", []string{"gen", "tex", "copper", "-o", out, "-scale", "32", "-json"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit=%d want=%d stderr=%s stdout=%s", tc.name, code, tc.wantCode, stderr.String(), stdout.String())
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
