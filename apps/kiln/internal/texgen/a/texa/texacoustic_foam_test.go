package texa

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

func TestTexAcousticFoamCLIJSONAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	meanRoughByStyle := make(map[string]float64, len(tacfmStyles))
	meanLumaByStyle := make(map[string]float64, len(tacfmStyles))

	for _, style := range tacfmStyleNames {
		t.Run(style, func(t *testing.T) {
			prefix := filepath.Join(dir, "foam_"+style)
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "tex", "acoustic", "-style", "foam-wedge",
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
			if doc.Size != 64 || doc.Style != tacfmStyleValues[style] || doc.Repeat != 2 || doc.Tint != "charcoal" || doc.Seed != 101 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if doc.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("style %s: seamlessEdgeDiff=%.4f exceeds 0.08", style, doc.SeamlessEdgeDiff)
			}
			if doc.MeanLuminance <= 0.06 || doc.MeanLuminance >= 0.45 {
				t.Fatalf("style %s: meanLuminance=%.4f out of plausible charcoal range", style, doc.MeanLuminance)
			}
			if doc.MeanRoughness <= 0.70 || doc.MeanRoughness >= 0.99 {
				t.Fatalf("style %s: meanRoughness=%.4f out of plausible matte foam range", style, doc.MeanRoughness)
			}

			meanRoughByStyle[tacfmStyleValues[style]] = doc.MeanRoughness
			meanLumaByStyle[tacfmStyleValues[style]] = doc.MeanLuminance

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
				if !tacfmHasVariation(img) {
					t.Fatalf("style %s: %s map is flat/constant", style, p.name)
				}
			}
		})
	}

	if meanRoughByStyle["wedge"] <= 0 || meanRoughByStyle["pyramid"] <= 0 || meanRoughByStyle["eggcrate"] <= 0 {
		t.Fatalf("unexpected zero roughness across styles: %+v", meanRoughByStyle)
	}
	if meanLumaByStyle["eggcrate"] <= meanLumaByStyle["pyramid"] {
		t.Fatalf("expected smooth eggcrate meanLuminance (%.4f) > deeply trenched pyramid (%.4f)",
			meanLumaByStyle["eggcrate"], meanLumaByStyle["pyramid"])
	}
}

func TestTexAcousticFoamSeamlessTileability(t *testing.T) {
	for _, style := range tacfmStyles {
		t.Run(style, func(t *testing.T) {
			m := tacfmSynthesize(tacfmOptions{
				Width:  128,
				Height: 128,
				Style:  style,
				Repeat: 3, // odd repeat also verifies strict periodic tileability
				Tint:   "slate",
				Wear:   0.3,
				Seed:   42,
			})
			if m.SeamlessEdgeDiff > 0.06 {
				t.Fatalf("style %s: albedo seamlessEdgeDiff=%.4f > 0.06", style, m.SeamlessEdgeDiff)
			}
			if hSeam := tacfmSeamlessEdgeDiff(m.Height); hSeam > 0.06 {
				t.Fatalf("style %s: height seamlessEdgeDiff=%.4f > 0.06", style, hSeam)
			}
			if nSeam := tacfmSeamlessEdgeDiff(m.Normal); nSeam > 0.14 {
				t.Fatalf("style %s: normal seamlessEdgeDiff=%.4f > 0.14", style, nSeam)
			}
			if rSeam := tacfmSeamlessEdgeDiff(m.Roughness); rSeam > 0.06 {
				t.Fatalf("style %s: roughness seamlessEdgeDiff=%.4f > 0.06", style, rSeam)
			}
			if aoSeam := tacfmSeamlessEdgeDiff(m.AO); aoSeam > 0.06 {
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

func TestTexAcousticFoamDeterminismAndSeedVariation(t *testing.T) {
	opts := tacfmOptions{
		Width:  64,
		Height: 64,
		Style:  "pyramid",
		Repeat: 2,
		Tint:   "cobalt",
		Wear:   0.35,
		Seed:   777,
	}
	m1 := tacfmSynthesize(opts)
	m2 := tacfmSynthesize(opts)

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
	m3 := tacfmSynthesize(optsDiffSeed)
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatal("expected different seed to produce different acoustic foam albedo")
	}
}

func TestTexAcousticFoamTintsAndWear(t *testing.T) {
	charcoal := tacfmSynthesize(tacfmOptions{Width: 64, Height: 64, Style: "wedge", Repeat: 2, Tint: "charcoal", Wear: 0.1, Seed: 42})
	ochre := tacfmSynthesize(tacfmOptions{Width: 64, Height: 64, Style: "wedge", Repeat: 2, Tint: "ochre", Wear: 0.1, Seed: 42})
	if charcoal.MeanLuminance >= ochre.MeanLuminance-0.2 {
		t.Fatalf("expected charcoal luminance (%.4f) to be clearly darker than ochre (%.4f)",
			charcoal.MeanLuminance, ochre.MeanLuminance)
	}

	fresh := tacfmSynthesize(tacfmOptions{Width: 64, Height: 64, Style: "eggcrate", Repeat: 2, Tint: "charcoal", Wear: 0.0, Seed: 42})
	worn := tacfmSynthesize(tacfmOptions{Width: 64, Height: 64, Style: "eggcrate", Repeat: 2, Tint: "charcoal", Wear: 0.9, Seed: 42})
	if worn.MeanRoughness <= fresh.MeanRoughness {
		t.Fatalf("expected high wear roughness (%.4f) > fresh roughness (%.4f)",
			worn.MeanRoughness, fresh.MeanRoughness)
	}
	if bytes.Equal(fresh.Albedo.Pix, worn.Albedo.Pix) {
		t.Fatal("expected high wear to visibly change foam albedo")
	}
}

func TestTexAcousticFoamOutputPathModesAndTextOutput(t *testing.T) {
	dir := t.TempDir()

	// Directory output mode.
	outDir := filepath.Join(dir, "maps")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "acoustic", "-style", "foam-wedge",
		"-o", outDir,
		"-style", "foam-pyramid",
		"-size", "32",
		"-repeat", "2",
		"-tint", "crimson",
		"-wear", "0.4",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("dir mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=foam-pyramid") || !strings.Contains(stdout.String(), "tint=crimson") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}
	for _, name := range []string{"albedo.png", "normal.png", "roughness.png", "ao.png", "height.png"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("expected %s in directory output: %v", name, err)
		}
	}

	// .png suffix stripping mode.
	pngPath := filepath.Join(dir, "studio.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "acoustic", "-style", "foam-wedge",
		"-o", pngPath,
		"-size", "32",
		"-repeat", "2",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("png suffix mode exit=%d, want %d; stderr=%s", code, ExitOK, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "studio_albedo.png")); err != nil {
		t.Fatalf("expected studio_albedo.png: %v", err)
	}
}

func TestTexAcousticFoamCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "foam")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-out", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-json"}, ExitUsage},
		{"positional-arg", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "extra", "-json"}, ExitUsage},
		{"bad-style", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-style", "baffle", "-json"}, ExitUsage},
		{"bad-tint", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-tint", "neon", "-json"}, ExitUsage},
		{"small-size", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-size", "8", "-json"}, ExitUsage},
		{"large-size", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-size", "8192", "-json"}, ExitUsage},
		{"small-repeat", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-repeat", "0", "-json"}, ExitUsage},
		{"large-repeat", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-repeat", "64", "-json"}, ExitUsage},
		{"negative-wear", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-wear", "-0.1", "-json"}, ExitUsage},
		{"high-wear", []string{"gen", "tex", "acoustic", "-style", "foam-wedge", "-o", out, "-wear", "1.5", "-json"}, ExitUsage},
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

func tacfmHasVariation(img image.Image) bool {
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
