package texr

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexRibbedRubberCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(trbrrStyles))
	meanLumaByStyle := make(map[string]float64, len(trbrrStyles))

	for _, style := range trbrrStyles {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "rubber_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "rubbermat",
				"-o", prefix,
				"-style", style,
				"-size", "64",
				"-repeat", "2",
				"-tint", "charcoal",
				"-wear", "0.25",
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
				Size             int     `json:"size"`
				Style            string  `json:"style"`
				Repeat           int     `json:"repeat"`
				Tint             string  `json:"tint"`
				Wear             float64 `json:"wear"`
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
			if doc.Size != 64 || doc.Style != style || doc.Repeat != 2 || doc.Tint != "charcoal" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.05 || doc.MeanLuminance >= 0.85 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.40 || doc.MeanRoughness >= 0.96 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible range", style, doc.MeanRoughness)
			}

			meanRoughByStyle[style] = doc.MeanRoughness
			meanLumaByStyle[style] = doc.MeanLuminance

			paths := []struct {
				name string
				path string
			}{
				{"albedo", doc.Albedo},
				{"normal", doc.Normal},
				{"roughness", doc.Roughness},
				{"ao", doc.AO},
				{"height", doc.Height},
			}
			for _, p := range paths {
				f, err := os.Open(p.path)
				if err != nil {
					t.Fatalf("open %s (%s): %v", p.name, p.path, err)
				}
				img, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					t.Fatalf("decode %s (%s): %v", p.name, p.path, err)
				}
				if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
					t.Fatalf("%s bounds = %v, want 64x64", p.name, img.Bounds())
				}
				if !trbrrHasVariation(img) {
					t.Fatalf("style %s: %s map is flat/constant", style, p.name)
				}
			}
		})
	}

	// Granular crumb-rubber gym mats are rougher than extruded corrugated runners.
	if meanRoughByStyle["cable-mat"] <= meanRoughByStyle["corrugated"] {
		t.Fatalf("expected gym meanRoughness (%.4f) > corrugated meanRoughness (%.4f)",
			meanRoughByStyle["cable-mat"], meanRoughByStyle["corrugated"])
	}
	// EPDM speckles lift gym mat mean luminance above darker corrugated rubber.
	if meanLumaByStyle["cable-mat"] <= meanLumaByStyle["corrugated"] {
		t.Fatalf("expected gym meanLuminance (%.4f) > corrugated meanLuminance (%.4f)",
			meanLumaByStyle["cable-mat"], meanLumaByStyle["corrugated"])
	}
}

func TestTexRibbedRubberSeamlessTileability(t *testing.T) {
	for _, style := range trbrrStyles {
		t.Run(style, func(t *testing.T) {
			m := trbrrSynthesize(trbrrOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 4,
				Tint:   "slate",
				Wear:   0.3,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if hSeam := trbrrSeamlessEdgeDiff(m.Height); hSeam > 0.06 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, hSeam)
			}
			if nSeam := trbrrSeamlessEdgeDiff(m.Normal); nSeam > 0.12 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.12", style, nSeam)
			}
			if rSeam := trbrrSeamlessEdgeDiff(m.Roughness); rSeam > 0.06 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, rSeam)
			}
			if aoSeam := trbrrSeamlessEdgeDiff(m.AO); aoSeam > 0.06 {
				t.Fatalf("style %s: ao seamlessEdgeDiff=%.4f > 0.06", style, aoSeam)
			}
			// Tangent-space normals must point outward (B >= 128).
			for i := 0; i < len(m.Normal.Pix); i += 4 {
				if m.Normal.Pix[i+2] < 128 {
					t.Fatalf("style %s: inverted normal Z=%d at pixel %d", style, m.Normal.Pix[i+2], i/4)
				}
			}
		})
	}
}

func TestTexRibbedRubberDeterminismAndSeedVariation(t *testing.T) {
	opts := trbrrOptions{
		Width:  64,
		Height: 64,
		Style:  "truckbed",
		Repeat: 2,
		Tint:   "charcoal",
		Wear:   0.35,
		Seed:   777,
	}
	m1 := trbrrSynthesize(opts)
	m2 := trbrrSynthesize(opts)

	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) {
		t.Fatal("albedo is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) {
		t.Fatal("normal map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) {
		t.Fatal("roughness map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatal("ao map is not deterministic for identical options")
	}
	if !bytes.Equal(m1.Height.Pix, m2.Height.Pix) {
		t.Fatal("height map is not deterministic for identical options")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 778
	m3 := trbrrSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different ribbed rubber albedo")
	}
}

func TestTexRibbedRubberTintsAndWear(t *testing.T) {
	black := trbrrSynthesize(trbrrOptions{Width: 64, Height: 64, Style: "corrugated", Repeat: 2, Tint: "black", Wear: 0.1, Seed: 42})
	safety := trbrrSynthesize(trbrrOptions{Width: 64, Height: 64, Style: "corrugated", Repeat: 2, Tint: "safety", Wear: 0.1, Seed: 42})
	if black.MeanLuminance >= safety.MeanLuminance-0.2 {
		t.Fatalf("expected black rubber luminance (%.4f) to be clearly darker than safety (%.4f)",
			black.MeanLuminance, safety.MeanLuminance)
	}

	fresh := trbrrSynthesize(trbrrOptions{Width: 64, Height: 64, Style: "corrugated", Repeat: 2, Tint: "charcoal", Wear: 0.0, Seed: 42})
	worn := trbrrSynthesize(trbrrOptions{Width: 64, Height: 64, Style: "corrugated", Repeat: 2, Tint: "charcoal", Wear: 0.9, Seed: 42})
	if worn.MeanLuminance <= fresh.MeanLuminance {
		t.Fatalf("expected high wear luminance (%.4f) > fresh luminance (%.4f) due to pale scuffs and groove dust",
			worn.MeanLuminance, fresh.MeanLuminance)
	}
	if worn.MeanRoughness <= fresh.MeanRoughness {
		t.Fatalf("expected high wear roughness (%.4f) > fresh roughness (%.4f)",
			worn.MeanRoughness, fresh.MeanRoughness)
	}
}

func TestTexRibbedRubberOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "rubbermat",
		"-o", outDir,
		"-style", "cable-mat",
		"-size", "32",
		"-repeat", "2",
		"-tint", "terracotta",
		"-wear", "0.4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=cable-mat") || !strings.Contains(stdout.String(), "tint=terracotta") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// The .png path of the albedo.
	pngPath := filepath.Join(dir, "runner.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "rubbermat", "-style", "corrugated",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "runner.png")); err != nil {
		t.Fatalf("expected runner.png: %v", err)
	}
}

func TestTexRibbedRubberCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "rubber")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "rubbermat", "-o", out, "-style", "diamond", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "rubbermat", "-style", "corrugated", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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

func trbrrHasVariation(img image.Image) bool {
	b := img.Bounds()
	first := img.At(b.Min.X, b.Min.Y)
	r0, g0, b0, a0 := first.RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			if r != r0 || g != g0 || bl != b0 || a != a0 {
				return true
			}
		}
	}
	return false
}
