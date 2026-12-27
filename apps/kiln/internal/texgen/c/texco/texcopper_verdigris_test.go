package texco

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

func TestTexPatinaAllStylesAndSeamless(t *testing.T) {
	for _, style := range tptnaStyleNames {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, style+".png")

			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "copper",
				"-o", out,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-seed", "42",
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s: exit=%d want=%d stderr=%s stdout=%s", style, code, ExitOK, stderr.String(), stdout.String())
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
				Size             int     `json:"size"`
				Style            string  `json:"style"`
				Repeat           int     `json:"repeat"`
				Wear             float64 `json:"wear"`
				Seed             int64   `json:"seed"`
				MeanLuminance    float64 `json:"meanLuminance"`
				MeanPatina       float64 `json:"meanPatina"`
				MeanRoughness    float64 `json:"meanRoughness"`
				MeanAO           float64 `json:"meanAO"`
				SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s: unmarshal JSON: %v\nraw: %s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style {
				t.Fatalf("style %s: unexpected JSON envelope: %+v", style, doc)
			}
			if doc.Size != 64 || doc.Repeat != 2 || doc.Seed != 42 {
				t.Fatalf("style %s: unexpected params: %+v", style, doc)
			}
			if doc.Output != out || doc.Albedo != out {
				t.Fatalf("style %s: output=%q albedo=%q want=%q", style, doc.Output, doc.Albedo, out)
			}
			if doc.MeanAO <= 0.3 || doc.MeanAO > 1.0 {
				t.Fatalf("style %s: meanAO=%.4f out of expected range", style, doc.MeanAO)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.95 {
				t.Fatalf("style %s: meanLuminance=%.4f out of expected range", style, doc.MeanLuminance)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds threshold 0.08", style, doc.SeamlessEdgeDiff)
			}

			// Verify all 5 PBR maps decode cleanly as 64x64 non-trivial PNGs.
			mapPaths := []struct {
				label string
				path  string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, mp := range mapPaths {
				img := tptnaDecodePNG(t, mp.path)
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("style %s: %s bounds=%v, want 64x64", style, mp.label, img.Bounds())
				}
				if !tptnaImageHasVariance(img) {
					t.Fatalf("style %s: %s map is flat/trivial", style, mp.label)
				}
			}

			// Verify exact mathematical periodicity of the surface evaluator in both U and V.
			cfg, _ := tptnaLookupStyle(style)
			opts := tptnaOptions{
				style:  style,
				width:  64,
				height: 64,
				repeat: 3,
				wear:   cfg.defaultWear,
				seed:   42,
			}
			seed := uint64(opts.seed) ^ 0x9e3779b97f4a7c15
			for i := 0; i < 8; i++ {
				tCoord := float64(i) / 8.0
				a := tptnaEvalSurface(0.0, tCoord, opts, cfg, seed)
				b := tptnaEvalSurface(1.0, tCoord, opts, cfg, seed)
				if math.Abs(a.height-b.height) > 1e-9 || math.Abs(a.patina-b.patina) > 1e-9 || math.Abs(a.roughness-b.roughness) > 1e-9 {
					t.Fatalf("style %s: U periodicity broken at v=%.3f: %+v vs %+v", style, tCoord, a, b)
				}
				c := tptnaEvalSurface(tCoord, 0.0, opts, cfg, seed)
				d := tptnaEvalSurface(tCoord, 1.0, opts, cfg, seed)
				if math.Abs(c.height-d.height) > 1e-9 || math.Abs(c.patina-d.patina) > 1e-9 || math.Abs(c.roughness-d.roughness) > 1e-9 {
					t.Fatalf("style %s: V periodicity broken at u=%.3f: %+v vs %+v", style, tCoord, c, d)
				}
			}
		})
	}
}

func TestTexPatinaWearAndTintContrast(t *testing.T) {
	clean := tptnaSynthesize(tptnaOptions{
		style:  "patina-bronze",
		width:  48,
		height: 48,
		repeat: 2,
		wear:   0.0,
		seed:   77,
	})
	oxidized := tptnaSynthesize(tptnaOptions{
		style:  "patina-bronze",
		width:  48,
		height: 48,
		repeat: 2,
		wear:   1.0,
		seed:   77,
	})

	if clean.meanPatina != 0 {
		t.Fatalf("wear=0 meanPatina=%.4f, want 0", clean.meanPatina)
	}
	if clean.meanRoughness > 0.45 {
		t.Fatalf("wear=0 meanRoughness=%.4f, want <= 0.45", clean.meanRoughness)
	}
	if oxidized.meanPatina < 0.99 {
		t.Fatalf("wear=1 meanPatina=%.4f, want >= 0.99", oxidized.meanPatina)
	}
	if oxidized.meanRoughness < 0.78 {
		t.Fatalf("wear=1 meanRoughness=%.4f, want >= 0.78", oxidized.meanRoughness)
	}

	tintRGB, _, err := tptnaParseHexColor("#20D0C8")
	if err != nil {
		t.Fatalf("parse tint: %v", err)
	}
	tinted := tptnaSynthesize(tptnaOptions{
		style:   "patina-roof",
		width:   48,
		height:  48,
		repeat:  2,
		wear:    0.75,
		hasTint: true,
		tintRGB: tintRGB,
		tint:    "#20D0C8",
		seed:    77,
	})
	untinted := tptnaSynthesize(tptnaOptions{
		style:  "patina-roof",
		width:  48,
		height: 48,
		repeat: 2,
		wear:   0.75,
		seed:   77,
	})
	if bytes.Equal(tinted.albedo.Pix, untinted.albedo.Pix) {
		t.Fatalf("expected -tint to modify albedo output")
	}
}

func TestTexPatinaDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "run1")
	out2 := filepath.Join(dir, "run2")
	out3 := filepath.Join(dir, "run3")

	run := func(out string, seed string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "tex", "copper",
			"-o", out,
			"-style", "patina-hull",
			"-size", "48",
			"-repeat", "2",
			"-wear", "0.60",
			"-tint", "#35B8A6",
			"-seed", seed,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s failed: exit=%d stderr=%s", out, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=patina-hull") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}

	run(out1, "1234")
	run(out2, "1234")
	run(out3, "5678")

	suffixes := []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"}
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

func TestTexPatinaCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "patina.png")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "copper", "-style", "patina-roof", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "copper", "-o", out, "-style", "marble", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-size", "4096", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-repeat", "32", "-json"}, ExitUsage},
		{"bad-wear-low", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"bad-wear-high", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-wear", "1.2", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "copper", "-style", "patina-roof", "-o", out, "-tint", "not-a-color", "-json"}, ExitUsage},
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

func tptnaDecodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func tptnaImageHasVariance(img image.Image) bool {
	b := img.Bounds()
	first := img.At(b.Min.X, b.Min.Y)
	fr, fg, fb, _ := first.RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != fr || g != fg || bl != fb {
				return true
			}
		}
	}
	return false
}
